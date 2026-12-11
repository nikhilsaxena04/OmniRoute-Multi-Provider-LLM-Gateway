package demo

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestManager_RateLimitAndSessionIsolation(t *testing.T) {
	m := NewManager(true)

	recA := httptest.NewRecorder()
	reqA := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	sidA := m.EnsureSession(recA, reqA)

	recB := httptest.NewRecorder()
	reqB := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	sidB := m.EnsureSession(recB, reqB)

	if sidA == "" || sidB == "" || sidA == sidB {
		t.Fatalf("expected distinct valid session IDs, got %q and %q", sidA, sidB)
	}

	// Trip provider in session A only
	m.SetSessionCircuit(sidA, "velocity_wafer_8b", "trip")
	if !m.TrippedMap(sidA)["velocity_wafer_8b"] {
		t.Fatalf("expected velocity_wafer_8b tripped in session A")
	}
	if m.TrippedMap(sidB)["velocity_wafer_8b"] {
		t.Fatalf("session B should not see session A's circuit trip")
	}

	// Record chat in session A -> verify session B stats remain zero/nil
	m.RecordChat(sidA, RequestEvent{
		Route:     "/v1/chat/completions",
		Method:    "POST",
		Provider:  "flash_lite_v2",
		Model:     "omni-demo-balanced",
		Cache:     "MISS",
		Prompt:    "hello",
		LatencyMs: 92.5,
		CostUSD:   0.0001,
		Status:    200,
	})

	base := []SessionProviderSnapshot{
		{Name: "velocity_wafer_8b", ModelID: "omni-demo-fast", State: "CLOSED"},
		{Name: "flash_lite_v2", ModelID: "omni-demo-balanced", State: "CLOSED"},
	}

	snapA := m.Snapshot(sidA, base, 1)
	snapB := m.Snapshot(sidB, base, 0)

	if snapA.Requests != 1 || snapA.Misses != 1 || snapA.AvgUpstreamMs == nil {
		t.Fatalf("unexpected snapA: %+v", snapA)
	}
	if snapA.Providers[0].State != "OPEN" {
		t.Fatalf("expected session A provider 0 state OPEN, got %s", snapA.Providers[0].State)
	}
	if snapA.Providers[1].P50Ms == nil || *snapA.Providers[1].P50Ms != 92.5 {
		t.Fatalf("expected session A provider 1 p50=92.5, got %v", snapA.Providers[1].P50Ms)
	}

	if snapB.Requests != 0 || snapB.HitRate != nil || snapB.AvgCachedMs != nil || snapB.Providers[0].State != "CLOSED" {
		t.Fatalf("session B leaked session A state: %+v", snapB)
	}
	if snapB.Providers[1].P50Ms != nil || snapB.Providers[1].Calls != 0 {
		t.Fatalf("expected nil p50 and 0 calls for session B, got %+v", snapB.Providers[1])
	}

	// Public IP limiter: burst of 10 allowed, then 429
	ipReq := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ipReq.RemoteAddr = "203.0.113.9:43210"
	allowedCount := 0
	for i := 0; i < 15; i++ {
		ok, _, _ := m.CheckDemoRateLimit(ipReq)
		if ok {
			allowedCount++
		}
	}
	if allowedCount != int(burstPerIP) {
		t.Fatalf("expected initial burst %d allowed, got %d", int(burstPerIP), allowedCount)
	}
}
