package router

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/provider"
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
