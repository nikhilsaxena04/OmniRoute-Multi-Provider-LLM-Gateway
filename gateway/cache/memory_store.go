package cache

import (
	"container/list"
	"context"
	"math"
	"sync"
	"time"
)

// MemoryStore is a zero-dependency, concurrency-safe LRU + TTL exact and vector cache store.
// Vectors are pre-normalized on write so cosine similarity reduces to a tight float32 dot product.
type MemoryStore struct {
	mu         sync.RWMutex
	maxEntries int
	byKey      map[string]*list.Element
	lru        *list.List
}

func NewMemoryStore(maxEntries int) *MemoryStore {
	if maxEntries <= 0 {
		maxEntries = 5000
	}
	return &MemoryStore{
		maxEntries: maxEntries,
		byKey:      make(map[string]*list.Element, 256),
		lru:        list.New(),
	}
}

func (s *MemoryStore) Name() string { return "memory" }

func (s *MemoryStore) GetExact(_ context.Context, key string) (*Entry, bool, error) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	elem, ok := s.byKey[key]
	if !ok {
		return nil, false, nil
	}
	ent := elem.Value.(*Entry)
	if now.After(ent.ExpiresAt) {
		s.removeElementLocked(elem)
		return nil, false, nil
	}
	ent.HitCount++
	s.lru.MoveToFront(elem)
	cp := *ent
	return &cp, true, nil
}

func (s *MemoryStore) SearchSemantic(_ context.Context, partition string, queryVec []float32, threshold float64) (*SearchMatch, error) {
	if len(queryVec) == 0 {
		return nil, nil
	}
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()

	var bestElem *list.Element
	var bestScore float64 = -1

	var expired []*list.Element
	for elem := s.lru.Front(); elem != nil; elem = elem.Next() {
		ent := elem.Value.(*Entry)
		if now.After(ent.ExpiresAt) {
			expired = append(expired, elem)
			continue
		}
		if ent.Partition != partition || len(ent.Vector) != len(queryVec) {
			continue
		}
		score := CosineSimilarityNormalized(queryVec, ent.Vector)
		if score > bestScore {
			bestScore = score
			bestElem = elem
		}
	}

	for _, e := range expired {
		s.removeElementLocked(e)
	}

	if bestElem == nil || bestScore < threshold {
		return nil, nil
	}

	ent := bestElem.Value.(*Entry)
	ent.HitCount++
	s.lru.MoveToFront(bestElem)
	cp := *ent
	return &SearchMatch{
		Entry:      &cp,
		Similarity: bestScore,
	}, nil
}

func (s *MemoryStore) Put(_ context.Context, entry *Entry) error {
	if entry == nil || entry.Key == "" {
		return nil
	}
	cp := *entry
	if len(entry.Vector) > 0 {
		cp.Vector = NormalizeL2(entry.Vector)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.byKey[cp.Key]; ok {
		existing.Value = &cp
		s.lru.MoveToFront(existing)
		return nil
	}

	for len(s.byKey) >= s.maxEntries && s.lru.Back() != nil {
		s.removeElementLocked(s.lru.Back())
	}

	elem := s.lru.PushFront(&cp)
	s.byKey[cp.Key] = elem
	return nil
}

func (s *MemoryStore) Clear(_ context.Context, partition string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if partition == "" {
		n := len(s.byKey)
		s.byKey = make(map[string]*list.Element, 64)
		s.lru.Init()
		return n, nil
	}

	removed := 0
	var toRemove []*list.Element
	for elem := s.lru.Front(); elem != nil; elem = elem.Next() {
		if elem.Value.(*Entry).Partition == partition {
			toRemove = append(toRemove, elem)
		}
	}
	for _, elem := range toRemove {
		s.removeElementLocked(elem)
		removed++
	}
	return removed, nil
}

func (s *MemoryStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.byKey)
}

func (s *MemoryStore) CountPartitions(partitions []string) int {
	if len(partitions) == 0 {
		return 0
	}
	set := make(map[string]struct{}, len(partitions))
	for _, p := range partitions {
		set[p] = struct{}{}
	}
	now := time.Now()
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	for elem := s.lru.Front(); elem != nil; elem = elem.Next() {
		ent := elem.Value.(*Entry)
		if now.After(ent.ExpiresAt) {
			continue
		}
		if _, ok := set[ent.Partition]; ok {
			count++
		}
	}
	return count
}

func (s *MemoryStore) removeElementLocked(elem *list.Element) {
	if elem == nil {
		return
	}
	ent := elem.Value.(*Entry)
	delete(s.byKey, ent.Key)
	s.lru.Remove(elem)
}

// NormalizeL2 returns a unit-norm copy of vec so cosine similarity becomes a pure dot product.
func NormalizeL2(vec []float32) []float32 {
	out := make([]float32, len(vec))
	var sum float64
	for _, v := range vec {
		sum += float64(v) * float64(v)
	}
	if sum == 0 {
		return out
	}
	inv := float32(1.0 / math.Sqrt(sum))
	for i, v := range vec {
		out[i] = v * inv
	}
	return out
}

// CosineSimilarityNormalized computes dot product between two L2-normalized vectors.
func CosineSimilarityNormalized(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
	}
	if dot > 1.0 {
		return 1.0
	}
	if dot < -1.0 {
		return -1.0
	}
	return dot
}
