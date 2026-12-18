package cache

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
)

func TestRedisClearUsesOnlyRequestedPartition(t *testing.T) {
	store := NewRedisStore(config.CacheRedisConfig{KeyPrefix: "test:"})
	keys := map[string]bool{"test:k:a1": true, "test:k:a2": true, "test:k:b1": true, "unrelated": true}
	exec := func(args ...string) (any, error) {
		switch args[0] {
		case "SSCAN":
			if args[1] != "test:p:a" {
				t.Fatalf("scanned wrong partition: %v", args)
			}
			if args[2] == "0" {
				return []any{"14", []any{"a1", "expired"}}, nil
			}
			return []any{"0", []any{"a2", "a1"}}, nil
		case "EVAL":
			if args[1] != redisClearMembers || args[2] != "3" || args[3] != "test:p:a" || len(args) != 8 {
				t.Fatalf("unexpected clear command: %v", args)
			}
			var deleted int64
			for i, key := range args[4:6] {
				if key != store.entryKey(args[6+i]) {
					t.Fatalf("index member mismatch for %s", key)
				}
				if keys[key] {
					deleted++
					delete(keys, key)
				}
			}
			return deleted, nil
		default:
			t.Fatalf("unexpected command: %v", args)
			return nil, nil
		}
	}
	if count, err := store.clear(context.Background(), "a", exec); err != nil || count != 2 {
		t.Fatalf("clear returned count=%d err=%v", count, err)
	}
	if count, err := store.clear(context.Background(), "a", exec); err != nil || count != 0 {
		t.Fatalf("repeat clear returned count=%d err=%v", count, err)
	}
	if !reflect.DeepEqual(keys, map[string]bool{"test:k:b1": true, "unrelated": true}) {
		t.Fatalf("remaining keys: %v", keys)
	}
}

func TestRedisClearReportsPartialProgress(t *testing.T) {
	store := NewRedisStore(config.CacheRedisConfig{})
	failure := errors.New("connection lost")
	var firstPage = true
	exec := func(args ...string) (any, error) {
		switch {
		case args[0] == "SSCAN" && firstPage:
			firstPage = false
			return []any{"1", []any{"a1"}}, nil
		case args[0] == "EVAL":
			return int64(1), nil
		default:
			return nil, failure
		}
	}
	if count, err := store.clear(context.Background(), "a", exec); count != 1 || !errors.Is(err, failure) {
		t.Fatalf("clear returned count=%d err=%v", count, err)
	}
}

func TestRedisGlobalClearCountsEntriesAndEscapesNamespace(t *testing.T) {
	store := NewRedisStore(config.CacheRedisConfig{KeyPrefix: `test\[1]*:`})
	var calls [][]string
	exec := func(args ...string) (any, error) {
		calls = append(calls, args)
		if args[0] == "SCAN" {
			return []any{"0", []any{store.entryKey("a"), store.partKey("p"), "unrelated"}}, nil
		}
		return int64(1), nil
	}
	count, err := store.clear(context.Background(), "", exec)
	want := [][]string{
		{"SCAN", "0", "MATCH", `test\\\[1\]\*:*`, "COUNT", "128"},
		{"DEL", store.entryKey("a")},
		{"DEL", store.partKey("p")},
	}
	if err != nil || count != 1 || !reflect.DeepEqual(calls, want) {
		t.Fatalf("count=%d err=%v commands=%q", count, err, calls)
	}
}

func TestRedisClearBoundsOversizedPage(t *testing.T) {
	store := NewRedisStore(config.CacheRedisConfig{})
	page := make([]any, 2*redisBatchSize+1)
	for i := range page {
		page[i] = strconv.Itoa(i)
	}
	var batches []int
	count, err := store.clear(context.Background(), "a", func(args ...string) (any, error) {
		if args[0] == "SSCAN" {
			return []any{"0", page}, nil
		}
		keys, err := strconv.Atoi(args[2])
		if err != nil || args[0] != "EVAL" || args[3] != store.partKey("a") || len(args) != 2*keys+2 {
			t.Fatalf("invalid clear batch: %v", args)
		}
		batches = append(batches, keys-1)
		return int64(keys - 1), nil
	})
	if err != nil || count != len(page) || !reflect.DeepEqual(batches, []int{redisBatchSize, redisBatchSize, 1}) {
		t.Fatalf("count=%d err=%v batches=%v", count, err, batches)
	}
}

func TestRedisPutSkipsExpiredEntry(t *testing.T) {
	store := NewRedisStore(config.CacheRedisConfig{Addr: "invalid"})
	if err := store.Put(context.Background(), &Entry{Key: "expired", ExpiresAt: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatalf("attempted to persist an expired entry: %v", err)
	}
}
