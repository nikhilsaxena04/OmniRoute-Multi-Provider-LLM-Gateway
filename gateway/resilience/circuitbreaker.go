package resilience

import (
	"sync"
	"time"
)

type State int

const (
	Closed State = iota
	Open
	HalfOpen
)

func (s State) String() string {
	switch s {
	case Closed:
		return "CLOSED"
	case Open:
		return "OPEN"
	case HalfOpen:
		return "HALF_OPEN"
	default:
		return "UNKNOWN"
	}
}

type CircuitBreaker struct {
	mu                sync.Mutex
	state             State
	failureThreshold  int
	windowDuration    time.Duration
	openDuration      time.Duration
	failureTimestamps []time.Time
	openedAt          time.Time
}

func NewCircuitBreaker(failureThreshold int, windowDuration time.Duration, openDuration time.Duration) *CircuitBreaker {
	return &CircuitBreaker{
		state:            Closed,
		failureThreshold: failureThreshold,
		windowDuration:   windowDuration,
		openDuration:     openDuration,
	}
}

// CanAttempt performs a read-only eligibility check WITHOUT mutating Open -> HalfOpen.
// Use this when filtering candidates by cost/rate-limit before committing to a provider.
func (cb *CircuitBreaker) CanAttempt() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case Closed:
		return true
	case Open:
		return time.Since(cb.openedAt) > cb.openDuration
	case HalfOpen:
		return false
	default:
		return true
	}
}

func (cb *CircuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == Open {
		if time.Since(cb.openedAt) > cb.openDuration {
			cb.state = HalfOpen
			return true // exactly one probe request
		}
		return false
	}

	if cb.state == HalfOpen {
		return false // Deny further requests until probe completes (success or failure)
	}

	return true
}

func (cb *CircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	now := time.Now()
	cb.failureTimestamps = append(cb.failureTimestamps, now)

	// slide the window: drop failures older than windowDuration
	cutoff := now.Add(-cb.windowDuration)
	i := 0
	for i < len(cb.failureTimestamps) && !cb.failureTimestamps[i].After(cutoff) {
		i++
	}
	cb.failureTimestamps = cb.failureTimestamps[i:]

	if cb.state == HalfOpen || len(cb.failureTimestamps) >= cb.failureThreshold {
		cb.state = Open
		cb.openedAt = now
	}
}

func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.state = Closed
	cb.failureTimestamps = nil
}

// ReleaseProbe safely reverts an aborted HalfOpen probe (e.g., client canceled context)
// back to an expired Open state so the next healthy request can probe instead of deadlocking HalfOpen.
func (cb *CircuitBreaker) ReleaseProbe() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if cb.state == HalfOpen {
		cb.state = Open
		cb.openedAt = time.Now().Add(-cb.openDuration - time.Millisecond)
	}
}

// ForceOpen manually trips the circuit breaker (used for chaos testing & emergency provider quarantine).
func (cb *CircuitBreaker) ForceOpen() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.state = Open
	cb.openedAt = time.Now()
}

// Reset manually closes the circuit breaker and clears failure history.
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.state = Closed
	cb.failureTimestamps = nil
}

func (cb *CircuitBreaker) State() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

func (cb *CircuitBreaker) RecentFailures() int {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cutoff := time.Now().Add(-cb.windowDuration)
	count := 0
	for _, ts := range cb.failureTimestamps {
		if ts.After(cutoff) {
			count++
		}
	}
	return count
}
