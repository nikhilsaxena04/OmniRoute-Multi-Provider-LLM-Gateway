package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

func (s *publicStatsSnapshot) add(delta publicStatsSnapshot) {
	s.RequestsServed += delta.RequestsServed
	s.CachedCount += delta.CachedCount
	s.CachedLatencyMicros += delta.CachedLatencyMicros
	s.FailoversHandled += delta.FailoversHandled
}

type publicStatsBatch struct {
	id    string
	delta publicStatsSnapshot
}

// PublicStatsStore persists lifetime public aggregates across process restarts.
type PublicStatsStore interface {
	Load(ctx context.Context) (publicStatsSnapshot, error)
	Add(ctx context.Context, batch publicStatsBatch) error
}

// NewStatsStoreFromEnv returns an Upstash Redis REST store when configured,
// otherwise a local JSON file store (STATS_FILE or temp-dir fallback).
func NewStatsStoreFromEnv(requireUpstash bool) (PublicStatsStore, error) {
	if url := strings.TrimRight(strings.TrimSpace(os.Getenv("UPSTASH_REDIS_REST_URL")), "/"); url != "" {
		if token := strings.TrimSpace(os.Getenv("UPSTASH_REDIS_REST_TOKEN")); token != "" {
			return &upstashStatsStore{
				baseURL: url,
				token:   token,
				key:     "omniroute:public_stats",
				client:  &http.Client{Timeout: 3 * time.Second},
			}, nil
		}
	}
	if requireUpstash {
		return nil, errors.New("public stats require UPSTASH_REDIS_REST_URL and UPSTASH_REDIS_REST_TOKEN")
	}
	path := strings.TrimSpace(os.Getenv("STATS_FILE"))
	if path == "" {
		path = filepath.Join(os.TempDir(), "omniroute-public-stats.json")
	}
	return &fileStatsStore{path: path}, nil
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

func (f *fileStatsStore) Add(_ context.Context, batch publicStatsBatch) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, err := f.readLocked()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	cur.add(batch.delta)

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
	if err != nil {
		return publicStatsSnapshot{}, err
	}
	var out []struct {
		Result []string `json:"result"`
		Error  string   `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return publicStatsSnapshot{}, err
	}
	if len(out) != 1 || out[0].Error != "" || out[0].Result == nil || len(out[0].Result)%2 != 0 {
		return publicStatsSnapshot{}, errors.New("invalid Redis response while loading public stats")
	}
	var snap publicStatsSnapshot
	pairs := out[0].Result
	for i := 0; i+1 < len(pairs); i += 2 {
		v, err := strconv.ParseInt(pairs[i+1], 10, 64)
		if err != nil {
			return publicStatsSnapshot{}, fmt.Errorf("invalid Redis public stats counter %q", pairs[i])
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

// One script commits the four legacy fields. A marker makes retries safe when
// a write succeeded but the gateway did not receive its acknowledgement.
const persistStatsBatch = `
if redis.call("GET", KEYS[2]) then return 0 end

local fields = {"requests_served", "cached_count", "cached_latency_micros", "failovers_handled"}
local current = redis.call("HMGET", KEYS[1], unpack(fields))
local changes = {}
for i, field in ipairs(fields) do
  local before = current[i] and tonumber(current[i]) or 0
  if current[i] and not tonumber(current[i]) then
    return redis.error_reply("invalid public stats counter: " .. field)
  end
  local increment = tonumber(ARGV[i])
  local after = before + increment
  if before < 0 or before ~= math.floor(before) or after >= 9007199254740992 then
    return redis.error_reply("public stats counter out of range: " .. field)
  end
  changes[#changes + 1] = field
  changes[#changes + 1] = string.format("%.0f", after)
end

redis.call("SET", KEYS[2], "1", "EX", 86400)
local wrote = redis.pcall("HSET", KEYS[1], unpack(changes))
if type(wrote) == "table" and wrote.err then
  redis.call("DEL", KEYS[2])
  return wrote
end
return 1
`

func (u *upstashStatsStore) Add(ctx context.Context, batch publicStatsBatch) error {
	d := batch.delta
	marker := "{" + u.key + "}:batch:" + batch.id
	raw, err := u.pipeline(ctx, [][]any{{"EVAL", persistStatsBatch, 2, u.key, marker,
		d.RequestsServed, d.CachedCount, d.CachedLatencyMicros, d.FailoversHandled}})
	if err != nil {
		return err
	}
	var replies []struct {
		Result *int   `json:"result"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(raw, &replies); err != nil {
		return err
	}
	if len(replies) != 1 {
		return errors.New("invalid Redis acknowledgement for public stats")
	}
	if replies[0].Error != "" {
		return fmt.Errorf("Redis public stats write: %s", replies[0].Error)
	}
	if result := replies[0].Result; result == nil || (*result != 0 && *result != 1) {
		return errors.New("invalid Redis acknowledgement for public stats")
	}
	return nil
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
	return io.ReadAll(resp.Body)
}
