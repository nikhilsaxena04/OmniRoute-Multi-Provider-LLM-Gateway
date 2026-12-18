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

func (r *RedisStore) SearchSemantic(ctx context.Context, partition string, query SemanticQuery, threshold float64) (*SearchMatch, error) {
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
		if now.After(ent.ExpiresAt) || !query.accepts(&ent, partition) {
			continue
		}
		score := CosineSimilarityNormalized(query.Vector, ent.Vector)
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

// Publish the value last, with its partition membership in place. A short-lived
// entry must never shorten the lifetime of an index shared with older entries.
// Return 1 for inserts and 0 for overwrites.
const redisPut = `
local existed = redis.call("EXISTS", KEYS[1])
redis.call("SADD", KEYS[2], ARGV[1])
if redis.call("PTTL", KEYS[2]) < tonumber(ARGV[3]) then
  redis.call("PEXPIRE", KEYS[2], ARGV[3])
end
redis.call("SET", KEYS[1], ARGV[2], "PX", ARGV[3])
return 1 - existed
`

// Delete each batch together with its index members. A concurrent writer can
// publish before or after this batch without leaving an unindexed response.
const redisClearMembers = `
local removed = redis.call("DEL", unpack(KEYS, 2))
redis.call("SREM", KEYS[1], unpack(ARGV))
return removed
`

func (r *RedisStore) Put(ctx context.Context, entry *Entry) error {
	if entry == nil || entry.Key == "" || time.Until(entry.ExpiresAt) < time.Millisecond {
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
	conn, br, err := r.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ttlMs := time.Until(cp.ExpiresAt).Milliseconds()
	if ttlMs <= 0 {
		return nil
	}
	inserted, err := r.exec(conn, br, "EVAL", redisPut, "2", r.entryKey(cp.Key), r.partKey(cp.Partition),
		cp.Key, string(data), strconv.FormatInt(ttlMs, 10))
	if err != nil {
		return err
	}
	if inserted == int64(1) {
		r.count.Add(1)
	}
	return nil
}

func (r *RedisStore) Clear(ctx context.Context, partition string) (int, error) {
	conn, br, err := r.dial(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	removed, err := r.clear(ctx, partition, func(args ...string) (any, error) {
		return r.exec(conn, br, args...)
	})
	// Count is a local estimate. Other replicas can create or remove entries.
	for previous := r.count.Load(); !r.count.CompareAndSwap(previous, max(0, previous-int64(removed))); previous = r.count.Load() {
	}
	return removed, err
}

const redisBatchSize = 128

func (r *RedisStore) clear(ctx context.Context, partition string, exec func(...string) (any, error)) (int, error) {
	removed := 0
	cursor := "0"
	count := strconv.Itoa(redisBatchSize)
	var pattern string
	if partition == "" {
		// Escape Redis glob syntax in the configured literal prefix.
		prefix := strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`, "]", `\]`).Replace(r.cfg.KeyPrefix)
		pattern = prefix + "*"
	}
	for {
		if err := ctx.Err(); err != nil {
			return removed, err
		}
		var page any
		var err error
		if partition == "" {
			page, err = exec("SCAN", cursor, "MATCH", pattern, "COUNT", count)
		} else {
			page, err = exec("SSCAN", r.partKey(partition), cursor, "COUNT", count)
		}
		if err != nil {
			return removed, err
		}
		parts, ok := page.([]any)
		if !ok || len(parts) != 2 {
			return removed, fmt.Errorf("unexpected Redis scan response")
		}
		cursor, ok = parts[0].(string)
		if !ok {
			return removed, fmt.Errorf("unexpected Redis scan cursor")
		}
		members, ok := parts[1].([]any)
		if !ok {
			return removed, fmt.Errorf("unexpected Redis scan members")
		}
		// COUNT is only a hint. A compact set can arrive in a single page.
		for start := 0; start < len(members); start += redisBatchSize {
			if err := ctx.Err(); err != nil {
				return removed, err
			}
			batch := members[start:min(start+redisBatchSize, len(members))]
			n, err := r.deleteBatch(partition, batch, exec)
			removed += n
			if err != nil {
				return removed, err
			}
		}
		if cursor == "0" {
			return removed, nil
		}
	}
}

func (r *RedisStore) deleteBatch(partition string, batch []any, exec func(...string) (any, error)) (int, error) {
	entries := []string{"DEL"}
	indexes := []string{"DEL"}
	var members []string
	if partition != "" {
		entries = []string{"EVAL", redisClearMembers, strconv.Itoa(len(batch) + 1), r.partKey(partition)}
	}
	for _, value := range batch {
		key, ok := value.(string)
		if !ok {
			return 0, fmt.Errorf("unexpected Redis scan member")
		}
		switch {
		case partition != "":
			entries = append(entries, r.entryKey(key))
			members = append(members, key)
		case strings.HasPrefix(key, r.entryKey("")):
			entries = append(entries, key)
		case strings.HasPrefix(key, r.partKey("")):
			indexes = append(indexes, key)
		}
	}
	var removed int64
	if len(entries) > 1 {
		deleted, err := exec(append(entries, members...)...)
		if err != nil {
			return 0, err
		}
		var ok bool
		removed, ok = deleted.(int64)
		if !ok {
			return 0, fmt.Errorf("unexpected Redis delete response")
		}
	}
	if len(indexes) > 1 {
		if _, err := exec(indexes...); err != nil {
			return int(removed), err
		}
	}
	return int(removed), nil
}

func (r *RedisStore) Count() int {
	return int(r.count.Load())
}
