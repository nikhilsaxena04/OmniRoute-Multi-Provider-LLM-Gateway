package cache

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
)

// RedisStore is a zero-third-party-dependency RESP2 Redis store for multi-replica shared semantic caching.
// It stores JSON-serialized cache entries with native Redis PEXPIRE TTLs and partition-indexed sets.
type RedisStore struct {
	cfg   config.CacheRedisConfig
	count atomic.Int64
}

func NewRedisStore(cfg config.CacheRedisConfig) *RedisStore {
	if cfg.Addr == "" {
		cfg.Addr = "localhost:6379"
	}
	if cfg.KeyPrefix == "" {
		cfg.KeyPrefix = "omniroute:cache:"
	}
	return &RedisStore{cfg: cfg}
}

func (r *RedisStore) Name() string { return "redis" }

func (r *RedisStore) dial(ctx context.Context) (net.Conn, *bufio.Reader, error) {
	var d net.Dialer
	d.Timeout = 250 * time.Millisecond
	conn, err := d.DialContext(ctx, "tcp", r.cfg.Addr)
	if err != nil {
		return nil, nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	}
	br := bufio.NewReader(conn)

	if r.cfg.Password != "" {
		if _, err := r.exec(conn, br, "AUTH", r.cfg.Password); err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
	}
	if r.cfg.DB > 0 {
		if _, err := r.exec(conn, br, "SELECT", strconv.Itoa(r.cfg.DB)); err != nil {
			_ = conn.Close()
			return nil, nil, err
		}
	}
	return conn, br, nil
}

func (r *RedisStore) exec(w io.Writer, br *bufio.Reader, args ...string) (any, error) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("*%d\r\n", len(args)))
	for _, a := range args {
		sb.WriteString(fmt.Sprintf("$%d\r\n%s\r\n", len(a), a))
	}
	if _, err := io.WriteString(w, sb.String()); err != nil {
		return nil, err
	}
	return readRESP(br)
}

func readRESP(br *bufio.Reader) (any, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if len(line) == 0 {
		return nil, fmt.Errorf("empty RESP response")
	}
	prefix, payload := line[0], line[1:]
	switch prefix {
	case '+':
		return payload, nil
	case '-':
		return nil, fmt.Errorf("redis error: %s", payload)
	case ':':
		return strconv.ParseInt(payload, 10, 64)
	case '$':
		n, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		arr := make([]any, 0, n)
		for i := 0; i < n; i++ {
			v, err := readRESP(br)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		return arr, nil
	default:
		return nil, fmt.Errorf("unexpected RESP byte %q", prefix)
	}
}

func (r *RedisStore) entryKey(key string) string { return r.cfg.KeyPrefix + "k:" + key }
func (r *RedisStore) partKey(part string) string { return r.cfg.KeyPrefix + "p:" + part }

func (r *RedisStore) GetExact(ctx context.Context, key string) (*Entry, bool, error) {
	conn, br, err := r.dial(ctx)
	if err != nil {
		return nil, false, err
	}
	defer conn.Close()

	val, err := r.exec(conn, br, "GET", r.entryKey(key))
	if err != nil || val == nil {
		return nil, false, err
	}
	raw, ok := val.(string)
	if !ok || raw == "" {
		return nil, false, nil
	}
	var ent Entry
	if err := json.Unmarshal([]byte(raw), &ent); err != nil {
		return nil, false, nil
	}
	if time.Now().After(ent.ExpiresAt) {
		return nil, false, nil
	}
	return &ent, true, nil
}

func (r *RedisStore) SearchSemantic(ctx context.Context, partition string, queryVec []float32, threshold float64) (*SearchMatch, error) {
	conn, br, err := r.dial(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	membersRaw, err := r.exec(conn, br, "SMEMBERS", r.partKey(partition))
	if err != nil || membersRaw == nil {
		return nil, err
	}
	members, ok := membersRaw.([]any)
	if !ok || len(members) == 0 {
		return nil, nil
	}

	args := make([]string, 0, len(members)+1)
	args = append(args, "MGET")
	for _, m := range members {
		if ks, ok := m.(string); ok {
			args = append(args, r.entryKey(ks))
		}
	}
	if len(args) == 1 {
		return nil, nil
	}

	valsRaw, err := r.exec(conn, br, args...)
	if err != nil || valsRaw == nil {
		return nil, err
	}
	vals, _ := valsRaw.([]any)

	now := time.Now()
	var best *Entry
	bestScore := -1.0
	for _, item := range vals {
		raw, ok := item.(string)
		if !ok || raw == "" {
			continue
		}
		var ent Entry
		if err := json.Unmarshal([]byte(raw), &ent); err != nil {
			continue
		}
		if now.After(ent.ExpiresAt) || len(ent.Vector) != len(queryVec) {
			continue
		}
		score := CosineSimilarityNormalized(queryVec, ent.Vector)
		if score > bestScore {
			bestScore = score
			cp := ent
			best = &cp
		}
	}

	if best == nil || bestScore < threshold {
		return nil, nil
	}
	return &SearchMatch{Entry: best, Similarity: bestScore}, nil
}

func (r *RedisStore) Put(ctx context.Context, entry *Entry) error {
	if entry == nil {
		return nil
	}
	cp := *entry
	if len(entry.Vector) > 0 {
		cp.Vector = NormalizeL2(entry.Vector)
	}
	data, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	ttlMs := time.Until(cp.ExpiresAt).Milliseconds()
	if ttlMs <= 0 {
		ttlMs = 3600_000
	}

	conn, br, err := r.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := r.exec(conn, br, "SET", r.entryKey(cp.Key), string(data), "PX", strconv.FormatInt(ttlMs, 10)); err != nil {
		return err
	}
	_, _ = r.exec(conn, br, "SADD", r.partKey(cp.Partition), cp.Key)
	_, _ = r.exec(conn, br, "PEXPIRE", r.partKey(cp.Partition), strconv.FormatInt(ttlMs, 10))
	r.count.Add(1)
	return nil
}

func (r *RedisStore) Clear(ctx context.Context, _ string) (int, error) {
	conn, br, err := r.dial(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	keysRaw, err := r.exec(conn, br, "KEYS", r.cfg.KeyPrefix+"*")
	if err != nil || keysRaw == nil {
		return 0, err
	}
	keys, _ := keysRaw.([]any)
	if len(keys) == 0 {
		return 0, nil
	}
	args := []string{"DEL"}
	for _, k := range keys {
		if ks, ok := k.(string); ok {
			args = append(args, ks)
		}
	}
	delCount, err := r.exec(conn, br, args...)
	r.count.Store(0)
	if n, ok := delCount.(int64); ok {
		return int(n), err
	}
	return len(keys), err
}

func (r *RedisStore) Count() int {
	return int(r.count.Load())
}
