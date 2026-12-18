package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFileStatsStore_PersistsAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "public_stats.json")
	store := &fileStatsStore{path: path}

	m1 := NewManager(true)
	m1.AttachStatsStore(store)
	m1.RecordChat("aabbccddeeff00112233445566778899", RequestEvent{Cache: "EXACT_HIT", LatencyMs: 4.5, FailoverCount: 1})
	m1.RecordCompare("aabbccddeeff00112233445566778899", 10, "hi", nil)
	if err := m1.FlushStats(context.Background()); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	m2 := NewManager(true)
	m2.AttachStatsStore(&fileStatsStore{path: path})
	got := m2.PublicStats()
	if got.RequestsServed != 2 || got.FailoversHandled != 1 || got.AvgCachedMs == nil || *got.AvgCachedMs != 4.5 {
		t.Fatalf("unexpected persisted stats after restart: %+v", got)
	}
}

func TestUpstashStatsStore_LoadAndIncrement(t *testing.T) {
	var mu sync.Mutex
	var seen [][]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var cmds [][]any
		if err := json.NewDecoder(r.Body).Decode(&cmds); err != nil {
			t.Fatalf("decode pipeline: %v", err)
		}
		mu.Lock()
		seen = append(seen, cmds...)
		mu.Unlock()
		if cmds[0][0] == "HGETALL" {
			_, _ = w.Write([]byte(`[{"result":["requests_served","100","cached_count","20","cached_latency_micros","60000","failovers_handled","3"]}]`))
			return
		}
		_, _ = w.Write([]byte(`[{"result":1}]`))
	}))
	defer srv.Close()

	store := &upstashStatsStore{baseURL: srv.URL, token: "test-tok", key: "omniroute:public_stats", client: srv.Client()}
	m := NewManager(true)
	m.AttachStatsStore(store)
	m.RecordChat("aabbccddeeff00112233445566778899", RequestEvent{Cache: "SEMANTIC_HIT", LatencyMs: 3.0})
	if err := m.FlushStats(context.Background()); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	got := m.PublicStats()
	if got.RequestsServed != 101 || got.FailoversHandled != 3 || got.AvgCachedMs == nil || *got.AvgCachedMs != 3.0 {
		t.Fatalf("unexpected upstash stats: %+v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0][0] != "HGETALL" || seen[1][0] != "EVAL" {
		t.Fatalf("unexpected pipeline commands: %+v", seen)
	}
}

func TestRequireUpstashForExistingPublicStats(t *testing.T) {
	t.Setenv("UPSTASH_REDIS_REST_URL", "https://stats.example.test")
	t.Setenv("UPSTASH_REDIS_REST_TOKEN", "")
	if _, err := NewStatsStoreFromEnv(true); err == nil {
		t.Fatal("protected startup must reject missing Upstash credentials")
	}
	t.Setenv("UPSTASH_REDIS_REST_TOKEN", "fixture")
	store, err := NewStatsStoreFromEnv(true)
	redis, ok := store.(*upstashStatsStore)
	if err != nil || !ok || redis.key != "omniroute:public_stats" {
		t.Fatalf("protected startup must use the existing stats key: %T, %v", store, err)
	}
}

type statsTransport func(*http.Request) (*http.Response, error)

func (fn statsTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestUpstashStatsStoreRestoresCountersOnNewInstance(t *testing.T) {
	const key = "omniroute:public_stats"
	counters := map[string]int64{
		"requests_served": 100, "cached_count": 20, "cached_latency_micros": 60000, "failovers_handled": 3,
	}
	applied := make(map[string]bool)
	dropAcknowledgement := true
	var mu sync.Mutex
	client := &http.Client{Transport: statsTransport(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		decoder := json.NewDecoder(req.Body)
		decoder.UseNumber()
		var cmds [][]any
		if err := decoder.Decode(&cmds); err != nil {
			return nil, err
		}
		response := make([]map[string]any, 0, len(cmds))
		for _, cmd := range cmds {
			switch cmd[0] {
			case "HGETALL":
				if cmd[1] != key {
					return nil, fmt.Errorf("unexpected stats key %v", cmd[1])
				}
				var pairs []string
				for name, value := range counters {
					pairs = append(pairs, name, strconv.FormatInt(value, 10))
				}
				response = append(response, map[string]any{"result": pairs})
			case "EVAL":
				if cmd[3] != key {
					return nil, fmt.Errorf("unexpected update key %v", cmd[3])
				}
				marker := cmd[4].(string)
				if applied[marker] {
					response = append(response, map[string]any{"result": 0})
					continue
				}
				for i, field := range []string{"requests_served", "cached_count", "cached_latency_micros", "failovers_handled"} {
					amount, err := cmd[i+5].(json.Number).Int64()
					if err != nil {
						return nil, err
					}
					counters[field] += amount
				}
				applied[marker] = true
				if dropAcknowledgement {
					dropAcknowledgement = false
					return nil, io.ErrUnexpectedEOF
				}
				response = append(response, map[string]any{"result": 1})
			default:
				return nil, fmt.Errorf("unexpected command %v", cmd[0])
			}
		}
		body, err := json.Marshal(response)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	start := func() *Manager {
		manager := NewManager(true)
		err := manager.AttachStatsStore(&upstashStatsStore{baseURL: "https://stats.example.test", key: key, client: client})
		if err != nil {
			t.Fatal(err)
		}
		return manager
	}
	first := start()
	second := start()
	first.RecordChat("", RequestEvent{Cache: "SEMANTIC_HIT", LatencyMs: 3, FailoverCount: 1})
	if err := first.FlushStats(t.Context()); err == nil {
		t.Fatal("expected a lost write acknowledgement")
	}
	if err := first.FlushStats(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertTotals := func(got PublicStats) {
		t.Helper()
		if got.RequestsServed != 101 || got.FailoversHandled != 4 || got.AvgCachedMs == nil || *got.AvgCachedMs != 3 {
			t.Fatalf("unexpected shared stats: %+v", got)
		}
	}
	assertTotals(start().PublicStats())

	// The new process started before the old process's last write. Read the
	// shared totals again so the displayed numbers include that final batch.
	second.RefreshPublicStats()
	deadline := time.After(time.Second)
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for second.PublicStats().RequestsServed != 101 {
		select {
		case <-deadline:
			t.Fatalf("final batch was not visible after refresh: %+v", second.PublicStats())
		case <-tick.C:
		}
	}
	assertTotals(second.PublicStats())
}

func TestUpstashStatsStoreRejectsCommandError(t *testing.T) {
	client := &http.Client{Transport: statsTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
			`[{"error":"ERR unexpected key type"}]`,
		))}, nil
	})}
	store := &upstashStatsStore{baseURL: "https://stats.example.test", key: "omniroute:public_stats", client: client}
	if _, err := store.Load(t.Context()); err == nil {
		t.Fatal("Redis errors must be distinguished from an empty store")
	}
	if err := store.Add(t.Context(), publicStatsBatch{id: "fixture", delta: publicStatsSnapshot{RequestsServed: 1}}); err == nil {
		t.Fatal("Redis command errors must leave the batch unacknowledged")
	}
}
