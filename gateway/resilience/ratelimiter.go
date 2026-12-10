package resilience

import (
	"math"
	"sync"
	"time"
)

type TokenBucket struct {
	mu              sync.Mutex
	capacity        float64
	tokens          float64
	refillPerSecond float64
	lastRefill      time.Time
}

func NewTokenBucket(capacity float64, refillPerSecond float64) *TokenBucket {
	return &TokenBucket{
		capacity:        capacity,
		tokens:          capacity, // Start full
		refillPerSecond: refillPerSecond,
		lastRefill:      time.Now(),
	}
}

func (b *TokenBucket) refillLocked(now time.Time) {
	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens = math.Min(b.capacity, b.tokens+(elapsed*b.refillPerSecond))
		b.lastRefill = now
	}
}

func (b *TokenBucket) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.refillLocked(time.Now())

	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}

func (b *TokenBucket) Remaining() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refillLocked(time.Now())
	return int(math.Floor(b.tokens))
}

func (b *TokenBucket) Capacity() int {
	return int(math.Floor(b.capacity))
}
