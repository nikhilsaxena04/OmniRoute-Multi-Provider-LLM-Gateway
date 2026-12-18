// Run from gateway with go run ../scripts/cache_walkthrough.go.
// Each pair gets its own partition and a placeholder answer. No API calls.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/nikhilsaxena04/omni-router/cache"
	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/provider"
)

type pair struct {
	Question, Paraphrase string
}

func main() {
	data, err := os.ReadFile("../eval/eval_dataset.json")
	if err != nil {
		log.Fatal(err)
	}
	var dataset []pair
	if err := json.Unmarshal(data, &dataset); err != nil {
		log.Fatal(err)
	}

	cfg := config.DefaultCacheConfig()
	cfg.Backend = "memory"
	cfg.Embedding.Provider = "local"
	cfg.Embedding.Dimensions = 384
	cfg.SimilarityThreshold = 0.78 // Match the checked-in config/cache.yaml.
	engine := cache.NewEngine(cfg)
	embedder := cache.NewLocalSemanticEmbedder(cfg.Embedding.Dimensions)
	ctx := context.Background()
	vector := func(s string) []float32 {
		v, err := embedder.Embed(ctx, s)
		if err != nil {
			log.Fatal(err)
		}
		return v
	}

	run := func(tenant string, p pair) (bool, bool) {
		req := provider.ChatRequest{Model: "auto", Prompt: p.Question}
		first := engine.Lookup(ctx, tenant, req, "", 0)
		// Write synchronously so the very next lookup sees the entry.
		engine.Store(ctx, tenant, req, "", &provider.Response{Text: "Saved answer"})
		repeat := engine.Lookup(ctx, tenant, req, "", 0)
		req.Prompt = p.Paraphrase
		next := engine.Lookup(ctx, tenant, req, "", 0)
		// Lookup omits the score on misses. Compute it separately for teaching.
		score := cache.CosineSimilarityNormalized(vector(p.Question), vector(p.Paraphrase))
		fmt.Printf("\n%s\n%s\n%s → %s → %s   cosine %.6f\n",
			p.Question, p.Paraphrase, first.Outcome, repeat.Outcome, next.Outcome, score)
		return repeat.Outcome == cache.OutcomeExactHit, next.Outcome == cache.OutcomeSemanticHit
	}

	exact, semantic := 0, 0
	for i, p := range dataset {
		a, b := run(fmt.Sprint(i), p)
		if a {
			exact++
		}
		if b {
			semantic++
		}
	}
	fmt.Printf("\nDataset only, threshold %.2f  |  Exact %d/%d  |  Paraphrase %d/%d\n",
		cfg.SimilarityThreshold, exact, len(dataset), semantic, len(dataset))
	fmt.Println("\nExtra examples outside the dataset")
	run("ui", pair{"What HTTP status code means Too Many Requests?", "Which HTTP code is returned when rate limiting / too many requests?"})
	run("direction", pair{"Convert USD to INR", "Convert INR to USD"})
	run("fact", pair{"What is the capital of France?", "What is the population of the capital of France?"})
}
