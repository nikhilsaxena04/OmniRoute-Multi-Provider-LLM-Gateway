package router

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/provider"
	"github.com/nikhilsaxena04/omni-router/resilience"
)

type stubProvider struct {
	name      string
	model     string
	cfg       *config.ProviderConfig
	failErr   error
	respText  string
	callCount int
}

func (s *stubProvider) Name() string                   { return s.name }
func (s *stubProvider) Model() string                  { return s.model }
func (s *stubProvider) Config() *config.ProviderConfig { return s.cfg }

func (s *stubProvider) Complete(_ context.Context, _ provider.ChatRequest) (*provider.Response, error) {
	s.callCount++
	if s.failErr != nil {
		return nil, s.failErr
	}
	return &provider.Response{
		Text:         s.respText,
		InputTokens:  10,
		OutputTokens: 20,
		Provider:     s.name,
		Model:        s.model,
	}, nil
}

func (s *stubProvider) Stream(_ context.Context, _ provider.ChatRequest, out chan<- provider.Chunk) error {
	s.callCount++
	if s.failErr != nil {
		return s.failErr
	}
	out <- provider.Chunk{Text: s.respText, InputTokens: 10, OutputTokens: 20, FinishReason: "stop"}
	return nil
}

func TestRouter_AutomaticInRequestFailover(t *testing.T) {
	p1 := &stubProvider{
		name:    "primary_flaky",
		model:   "flaky-1",
		cfg:     &config.ProviderConfig{Type: "openai"},
		failErr: &provider.UpstreamError{Provider: "primary_flaky", StatusCode: http.StatusTooManyRequests, Body: "rate limit"},
	}
	p2 := &stubProvider{
		name:     "backup_healthy",
		model:    "backup-2",
		cfg:      &config.ProviderConfig{Type: "openai"},
		respText: "rescued by backup",
	}

	rtr := NewRouter(
		&config.RoutingConfig{Strategy: "priority", Priorities: []string{"primary_flaky", "backup_healthy"}},
		&config.PricingConfig{},
		[]provider.Provider{p1, p2},
	)

	// Complete failover
	resp, err := rtr.ExecuteComplete(context.Background(), provider.ChatRequest{Prompt: "hello"}, "")
	if err != nil {
		t.Fatalf("expected automatic failover to succeed, got error: %v", err)
	}
	if resp.Provider != "backup_healthy" || resp.FailoverCount != 1 {
		t.Fatalf("expected backup_healthy with FailoverCount=1, got provider=%s failovers=%d", resp.Provider, resp.FailoverCount)
	}

	// Stream pre-first-chunk failover (verifies channel close ownership never deadlocks or panics)
	ch := make(chan provider.Chunk, 8)
	streamRes, err := rtr.ExecuteStream(context.Background(), provider.ChatRequest{Prompt: "stream hello"}, "", ch)
	if err != nil {
		t.Fatalf("expected stream failover to succeed, got error: %v", err)
	}
	var got string
	for c := range ch {
		got += c.Text
	}
	if got != "rescued by backup" || streamRes.Provider != "backup_healthy" || streamRes.FailoverCount != 1 {
		t.Fatalf("unexpected stream failover result: text=%q res=%+v", got, streamRes)
	}
}

func TestRouter_NoHalfOpenLeakWhenSkippedByCostThreshold(t *testing.T) {
	expensive := &stubProvider{name: "expensive_p1", model: "exp-1", cfg: &config.ProviderConfig{Type: "openai"}, respText: "exp"}
	cheap := &stubProvider{name: "cheap_p2", model: "chp-2", cfg: &config.ProviderConfig{Type: "openai"}, respText: "cheap"}

	rtr := NewRouter(
		&config.RoutingConfig{
			Strategy:      "priority",
			Priorities:    []string{"expensive_p1", "cheap_p2"},
			CostThreshold: 0.10,
		},
		&config.PricingConfig{
			Pricing: map[string]config.ProviderPricing{
				"expensive_p1": {InputPer1M: 0.50, OutputPer1M: 1.00},
				"cheap_p2":     {InputPer1M: 0.05, OutputPer1M: 0.10},
			},
		},
		[]provider.Provider{expensive, cheap},
	)

	// Force expensive_p1 Open and rewind its timer so it WOULD be eligible for HalfOpen
	entry := rtr.providers["expensive_p1"]
	entry.Circuit.ForceOpen()
	time.Sleep(2 * time.Millisecond)

	// Route normal request: should pick cheap_p2 due to cost_threshold WITHOUT burning expensive_p1's probe slot
	resp, err := rtr.ExecuteComplete(context.Background(), provider.ChatRequest{Prompt: "hi"}, "")
	if err != nil || resp.Provider != "cheap_p2" {
		t.Fatalf("expected cheap_p2, got resp=%+v err=%v", resp, err)
	}

	// Verify expensive_p1 was NEVER leaked into HALF_OPEN
	if st := entry.Circuit.State().String(); st == "HALF_OPEN" {
		t.Fatalf("regression: expensive_p1 leaked into HALF_OPEN when skipped by cost filter!")
	}
}

func TestRouter_OpenOrSessionTrippedPrimaryCountsAsFailover(t *testing.T) {
	p1 := &stubProvider{name: "p1_primary", model: "m1", cfg: &config.ProviderConfig{Type: "openai"}, respText: "from p1"}
	p2 := &stubProvider{name: "p2_secondary", model: "m2", cfg: &config.ProviderConfig{Type: "openai"}, respText: "from p2"}
	p3 := &stubProvider{name: "p3_backup", model: "m3", cfg: &config.ProviderConfig{Type: "openai"}, respText: "from p3"}

	rtr := NewRouter(
		&config.RoutingConfig{Strategy: "priority", Priorities: []string{"p1_primary", "p2_secondary", "p3_backup"}},
		&config.PricingConfig{},
		[]provider.Provider{p1, p2, p3},
	)

	// 1. Session-tripped primary + open backup after winner -> only primary counts (FailoverCount=1).
	ctx := WithSessionTrips(context.Background(), map[string]bool{
		"p1_primary": true,
		"p3_backup":  true,
	})
	resp, err := rtr.ExecuteComplete(ctx, provider.ChatRequest{Prompt: "hello"}, "")
	if err != nil {
		t.Fatalf("expected failover to p2_secondary, got err: %v", err)
	}
	if resp.Provider != "p2_secondary" || resp.FailoverCount != 1 {
		t.Fatalf("expected p2_secondary with FailoverCount=1, got provider=%s failovers=%d", resp.Provider, resp.FailoverCount)
	}

	// 2. Streaming with session-tripped primary also reports FailoverCount=1.
	ch := make(chan provider.Chunk, 4)
	streamRes, err := rtr.ExecuteStream(ctx, provider.ChatRequest{Prompt: "hello"}, "", ch)
	if err != nil {
		t.Fatalf("expected stream failover to p2_secondary, got err: %v", err)
	}
	for range ch {
	}
	if streamRes.Provider != "p2_secondary" || streamRes.FailoverCount != 1 {
		t.Fatalf("expected stream p2_secondary with FailoverCount=1, got %+v", streamRes)
	}

	// 3. Explicit healthy target pinned while higher priority is tripped -> FailoverCount=0.
	explicitResp, err := rtr.ExecuteComplete(ctx, provider.ChatRequest{Model: "p2_secondary", Prompt: "hello"}, "")
	if err != nil {
		t.Fatalf("expected explicit p2_secondary to succeed, got err: %v", err)
	}
	if explicitResp.Provider != "p2_secondary" || explicitResp.FailoverCount != 0 {
		t.Fatalf("expected explicit healthy target FailoverCount=0, got provider=%s failovers=%d", explicitResp.Provider, explicitResp.FailoverCount)
	}

	// 4. Global ForceOpen on primary -> FailoverCount=1.
	rtr.providers["p1_primary"].Circuit.ForceOpen()
	globalResp, err := rtr.ExecuteComplete(context.Background(), provider.ChatRequest{Prompt: "hello"}, "")
	if err != nil {
		t.Fatalf("expected failover after ForceOpen, got err: %v", err)
	}
	if globalResp.Provider != "p2_secondary" || globalResp.FailoverCount != 1 {
		t.Fatalf("expected p2_secondary with FailoverCount=1 on ForceOpen, got provider=%s failovers=%d", globalResp.Provider, globalResp.FailoverCount)
	}
}

type scriptedStream struct {
	*stubProvider
	chunks []provider.Chunk
}

func (s *scriptedStream) Stream(ctx context.Context, _ provider.ChatRequest, out chan<- provider.Chunk) error {
	s.callCount++
	for _, chunk := range s.chunks {
		select {
		case out <- chunk:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return s.failErr
}

func TestStreamAttemptMetadata(t *testing.T) {
	for _, tc := range []struct {
		name      string
		primary   []provider.Chunk
		wantError bool
	}{
		{"failure before text", []provider.Chunk{{InputTokens: 900, OutputTokens: 700, FinishReason: "length"}}, false},
		{"failure after text", []provider.Chunk{{InputTokens: 21}, {Text: "partial"}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := &scriptedStream{
				stubProvider: &stubProvider{name: "a", failErr: &provider.UpstreamError{StatusCode: 429}},
				chunks:       tc.primary,
			}
			second := &scriptedStream{
				stubProvider: &stubProvider{name: "b"},
				chunks:       []provider.Chunk{{InputTokens: 4}, {Text: "winner"}, {FinishReason: "stop"}},
			}
			r := NewRouter(&config.RoutingConfig{Priorities: []string{"a", "b"}}, nil, []provider.Provider{first, second})
			out := make(chan provider.Chunk, 10)
			result, err := r.ExecuteStream(context.Background(), provider.ChatRequest{Prompt: "test"}, "", out)
			var text, finish string
			var input, output int
			for c := range out {
				input += c.InputTokens
				output += c.OutputTokens
				text += c.Text
				finish += c.FinishReason
			}
			if tc.wantError {
				if err == nil || second.callCount != 0 || text != "partial" || input != 21 {
					t.Fatalf("unexpected fallback after text: %v, %q, %d, backup calls %d", err, text, input, second.callCount)
				}
				return
			}
			if err != nil || result.Provider != "b" || result.FailoverCount != 1 || text != "winner" || input != 4 || output != 0 || finish != "stop" {
				t.Fatalf("stream leaked metadata: %+v %v %q input=%d output=%d finish=%q", result, err, text, input, output, finish)
			}
		})
	}
}

func TestCancelledStreamSkipsProvider(t *testing.T) {
	p := &stubProvider{name: "a"}
	r := NewRouter(&config.RoutingConfig{Priorities: []string{"a"}}, nil, []provider.Provider{p})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := make(chan provider.Chunk, 2)
	_, err := r.ExecuteStream(ctx, provider.ChatRequest{Prompt: "test"}, "", out)
	if err != context.Canceled || p.callCount != 0 {
		t.Fatalf("cancelled stream: err=%v calls=%d", err, p.callCount)
	}
}

type waitingStream struct {
	*stubProvider
	ready chan struct{}
	text  bool
}

func (s *waitingStream) Stream(ctx context.Context, _ provider.ChatRequest, out chan<- provider.Chunk) error {
	out <- provider.Chunk{InputTokens: 42}
	close(s.ready)
	if s.text {
		out <- provider.Chunk{Text: "first"}
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestCancelDuringStreamReleasesProbe(t *testing.T) {
	for _, name := range []string{"before text", "after text"} {
		t.Run(name, func(t *testing.T) {
			first := &waitingStream{stubProvider: &stubProvider{name: "a"}, ready: make(chan struct{}), text: name == "after text"}
			backup := &stubProvider{name: "b", respText: "wrong provider"}
			r := NewRouter(&config.RoutingConfig{Priorities: []string{"a", "b"}}, nil, []provider.Provider{first, backup})
			cb := resilience.NewCircuitBreaker(1, time.Minute, 0)
			cb.ForceOpen()
			r.providers["a"].Circuit = cb
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			out := make(chan provider.Chunk)
			result := make(chan error, 1)
			go func() {
				_, err := r.ExecuteStream(ctx, provider.ChatRequest{Prompt: "test"}, "", out)
				result <- err
			}()
			select {
			case <-first.ready:
			case <-time.After(time.Second):
				t.Fatal("probe never started")
			}
			if first.text {
				select {
				case got := <-out:
					if got.Text != "first" || got.InputTokens != 42 {
						t.Fatalf("wrong first chunk: %+v", got)
					}
				case <-time.After(time.Second):
					t.Fatal("missing first chunk")
				}
			}
			cancel()
			select {
			case err := <-result:
				if err != context.Canceled || backup.callCount != 0 || !cb.CanAttempt() {
					t.Fatalf("err=%v backups=%d state=%s", err, backup.callCount, cb.State())
				}
				if _, ok := <-out; ok {
					t.Error("expected closed router output")
				}
			case <-time.After(time.Second):
				t.Fatal("stream did not stop after cancellation")
			}
		})
	}
}
