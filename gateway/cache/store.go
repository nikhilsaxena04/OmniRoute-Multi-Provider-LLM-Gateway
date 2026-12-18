package cache

import (
	"context"
	"time"
)

type Entry struct {
	Key             string    `json:"key"`
	Partition       string    `json:"partition"`
	Prompt          string    `json:"prompt"`
	ResponseText    string    `json:"response_text"`
	Provider        string    `json:"provider"`
	Model           string    `json:"model"`
	InputTokens     int       `json:"input_tokens"`
	OutputTokens    int       `json:"output_tokens"`
	OriginalCost    float64   `json:"original_cost"`
	SemanticClass   string    `json:"semantic_class,omitempty"`
	EmbedderVersion string    `json:"embedder_version,omitempty"`
	Vector          []float32 `json:"vector,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	HitCount        int64     `json:"hit_count"`
}

type SearchMatch struct {
	Entry      *Entry
	Similarity float64
}

// Store abstracts L1 exact key lookup and L2 partition-scoped semantic vector search.
type Store interface {
	Name() string
	GetExact(ctx context.Context, key string) (*Entry, bool, error)
	SearchSemantic(ctx context.Context, partition string, query SemanticQuery, threshold float64) (*SearchMatch, error)
	Put(ctx context.Context, entry *Entry) error
	Clear(ctx context.Context, partition string) (int, error)
	Count() int
}

// Embedder turns normalized prompt text into an L2-normalized float32 vector.
type Embedder interface {
	Name() string
	Dimensions() int
	Embed(ctx context.Context, text string) ([]float32, error)
}
