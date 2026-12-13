package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type publicStatsSnapshot struct {
	RequestsServed      int64 `json:"requests_served"`
	CachedCount         int64 `json:"cached_count"`
	CachedLatencyMicros int64 `json:"cached_latency_micros"`
	FailoversHandled    int64 `json:"failovers_handled"`
}

// PublicStatsStore persists lifetime public aggregates across process restarts.
type PublicStatsStore interface {
	Load(ctx context.Context) (publicStatsSnapshot, error)
	Add(ctx context.Context, delta publicStatsSnapshot) error
}

// NewStatsStoreFromEnv returns an Upstash Redis REST store when configured,
// otherwise a local JSON file store (STATS_FILE or temp-dir fallback).
func NewStatsStoreFromEnv() PublicStatsStore {
	if url := strings.TrimRight(strings.TrimSpace(os.Getenv("UPSTASH_REDIS_REST_URL")), "/"); url != "" {
		if token := strings.TrimSpace(os.Getenv("UPSTASH_REDIS_REST_TOKEN")); token != "" {
			return &upstashStatsStore{
				baseURL: url,
				token:   token,
				key:     "omniroute:public_stats",
				client:  &http.Client{Timeout: 3 * time.Second},
			}
		}
	}
	path := strings.TrimSpace(os.Getenv("STATS_FILE"))
	if path == "" {
		path = filepath.Join(os.TempDir(), "omniroute-public-stats.json")
	}
	return &fileStatsStore{path: path}
}

type fileStatsStore struct {
	mu   sync.Mutex
	path string
}

func (f *fileStatsStore) Load(_ context.Context) (publicStatsSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.readLocked()
}

func (f *fileStatsStore) Add(_ context.Context, delta publicStatsSnapshot) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, _ := f.readLocked()
	cur.RequestsServed += delta.RequestsServed
	cur.CachedCount += delta.CachedCount
	cur.CachedLatencyMicros += delta.CachedLatencyMicros
	cur.FailoversHandled += delta.FailoversHandled

	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(cur)
	if err != nil {
		return err
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f.path)
}

func (f *fileStatsStore) readLocked() (publicStatsSnapshot, error) {
	data, err := os.ReadFile(f.path)
	if err != nil {
		return publicStatsSnapshot{}, err
	}
	var snap publicStatsSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return publicStatsSnapshot{}, err
	}
	return snap, nil
}

type upstashStatsStore struct {
	baseURL string
	token   string
	key     string
	client  *http.Client
}

func (u *upstashStatsStore) Load(ctx context.Context) (publicStatsSnapshot, error) {
	raw, err := u.pipeline(ctx, [][]any{{"HGETALL", u.key}})
	if err != nil || len(raw) == 0 {
		return publicStatsSnapshot{}, err
	}
	var out [1]struct {
		Result []string `json:"result"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return publicStatsSnapshot{}, err
	}
	var snap publicStatsSnapshot
	pairs := out[0].Result
	for i := 0; i+1 < len(pairs); i += 2 {
		v, err := strconv.ParseInt(pairs[i+1], 10, 64)
		if err != nil {
			continue
		}
		switch pairs[i] {
		case "requests_served":
			snap.RequestsServed = v
		case "cached_count":
			snap.CachedCount = v
		case "cached_latency_micros":
			snap.CachedLatencyMicros = v
		case "failovers_handled":
			snap.FailoversHandled = v
		}
	}
	return snap, nil
}

func (u *upstashStatsStore) Add(ctx context.Context, delta publicStatsSnapshot) error {
	var cmds [][]any
	if delta.RequestsServed != 0 {
		cmds = append(cmds, []any{"HINCRBY", u.key, "requests_served", delta.RequestsServed})
	}
	if delta.CachedCount != 0 {
		cmds = append(cmds, []any{"HINCRBY", u.key, "cached_count", delta.CachedCount})
	}
	if delta.CachedLatencyMicros != 0 {
		cmds = append(cmds, []any{"HINCRBY", u.key, "cached_latency_micros", delta.CachedLatencyMicros})
	}
	if delta.FailoversHandled != 0 {
		cmds = append(cmds, []any{"HINCRBY", u.key, "failovers_handled", delta.FailoversHandled})
	}
	if len(cmds) == 0 {
		return nil
	}
	_, err := u.pipeline(ctx, cmds)
	return err
}

func (u *upstashStatsStore) pipeline(ctx context.Context, cmds [][]any) ([]byte, error) {
	body, err := json.Marshal(cmds)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.baseURL+"/pipeline", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+u.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, http.ErrHandlerTimeout
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	return buf.Bytes(), nil
}
