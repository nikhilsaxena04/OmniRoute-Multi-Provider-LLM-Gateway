package demo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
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
	if len(seen) < 3 || seen[0][0] != "HGETALL" || seen[1][0] != "HINCRBY" {
		t.Fatalf("unexpected pipeline commands: %+v", seen)
	}
}
