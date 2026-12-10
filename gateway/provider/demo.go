package provider

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
)

// DemoProvider is an always-available, zero-login benchmark twin engine.
// It simulates distinct real-world inference profiles (wafer-scale ultra-low-latency,
// balanced flash, and deep technical reasoner) with realistic latency curves, token accounting,
// and smooth SSE streaming so side-by-side comparisons, eval benchmarks, and failover demos
// work out-of-the-box with zero API keys.
type DemoProvider struct {
	cfg  *config.ProviderConfig
	name string
}

func NewDemoProvider(cfg *config.ProviderConfig, name string) *DemoProvider {
	return &DemoProvider{
		cfg:  cfg,
		name: name,
	}
}

func (p *DemoProvider) Name() string                   { return p.name }
func (p *DemoProvider) Model() string                  { return p.cfg.Model }
func (p *DemoProvider) Config() *config.ProviderConfig { return p.cfg }

func (p *DemoProvider) targetLatency(prompt string) time.Duration {
	baseMs := p.cfg.SimulatedLatencyMs
	if baseMs <= 0 {
		baseMs = 85
	}
	// Deterministic micro-jitter (+/- 18%) based on provider + prompt hash
	h := fnv.New32a()
	_, _ = h.Write([]byte(p.name + ":" + prompt))
	jitterPct := int(h.Sum32()%37) - 18
	ms := baseMs + (baseMs*jitterPct)/100
	if ms < 12 {
		ms = 12
	}
	return time.Duration(ms) * time.Millisecond
}

type knowledgeEntry struct {
	triggers []string
	concise  string
	balanced string
	detailed string
}

var benchmarkKnowledge = []knowledgeEntry{
	{
		triggers: []string{"binary search", "time complexity"},
		concise:  "Binary search runs in O(log n) logarithmic time by halving the sorted search interval on every comparison, with O(1) iterative space.",
		balanced: "The time complexity of binary search is O(log n) (logarithmic time) in the average and worst cases, and O(1) in the best case when the midpoint matches immediately.",
		detailed: "Binary search achieves O(log n) logarithmic time complexity because each step eliminates half of the remaining sorted elements (`n -> n/2 -> n/4 -> 1` in `log2(n)` comparisons), using O(1) auxiliary memory iteratively.",
	},
	{
		triggers: []string{"too many requests", "rate limit", "429", "http status"},
		concise:  "HTTP 429 Too Many Requests indicates the client exceeded the allowed rate limit; pair it with a `Retry-After` header and token-bucket throttling.",
		balanced: "HTTP status code 429 means 'Too Many Requests'. Gateways return 429 when a client or upstream crosses its rate-limit threshold.",
		detailed: "HTTP 429 (Too Many Requests, RFC 6585) signals rate-limit exhaustion. Production LLM gateways mitigate upstream 429s by tracking token-bucket budgets and failing over across providers automatically.",
	},
	{
		triggers: []string{"first president", "united states"},
		concise:  "George Washington served as the first President of the United States from 1789 to 1797.",
		balanced: "George Washington was the first President of the United States, unanimously elected by the Electoral College and inaugurated on April 30, 1789.",
		detailed: "George Washington was the first President of the United States (1789-1797), setting foundational precedents including the two-term tradition and civilian cabinet governance.",
	},
	{
		triggers: []string{"capital of france"},
		concise:  "Paris is the capital of France.",
		balanced: "The capital of France is Paris, situated along the Seine River in the Ile-de-France region.",
		detailed: "Paris is the capital and most populous city of France, serving as its political, economic, and cultural center since the 10th century.",
	},
	{
		triggers: []string{"sql stand for", "what is sql"},
		concise:  "SQL stands for Structured Query Language, the standard declarative language for relational databases.",
		balanced: "SQL stands for Structured Query Language, used to define schemas, query tables, and enforce ACID transactions in relational database systems.",
		detailed: "SQL stands for Structured Query Language (standardized by ANSI/ISO), designed for relational algebra queries, indexing, and transactional data management.",
	},
	{
		triggers: []string{"circuit breaker", "failover", "sliding window"},
		concise:  "A sliding-window circuit breaker tracks failures within a rolling time window, tripping from CLOSED to OPEN on breach and probing recovery via a single HALF_OPEN request.",
		balanced: "A sliding-window circuit breaker transitions CLOSED -> OPEN when failures inside the active window cross a threshold, rerouting traffic instantly until a HALF_OPEN probe succeeds.",
		detailed: "Sliding-window circuit breakers evict stale failure timestamps using a two-pointer cutoff (`now - window`). When failures reach threshold, the circuit opens to shed dead upstreams, then admits exactly one HALF_OPEN probe after cooldown to verify recovery.",
	},
	{
		triggers: []string{"semantic cach", "cosine similarity", "vector cach"},
		concise:  "Semantic caching embeds normalized prompts into unit vectors and serves cached completions when cosine similarity exceeds a strict partition-scoped threshold.",
		balanced: "Two-tier LLM caching pairs an L1 SHA-256 exact match (<1ms, $0) with an L2 semantic vector lookup that matches paraphrased prompts via cosine similarity while isolating tenants and system prompts.",
		detailed: "Semantic caching embeds incoming queries into L2-normalized vectors so cosine similarity reduces to a fast dot product (`u . v >= tau`). Scoping lookups by `sha256(tenant | model | system_prompt)` prevents cross-tenant leakage while cutting repetitive LLM spend by 30-70%.",
	},
	{
		triggers: []string{"token bucket"},
		concise:  "A token bucket refills at `r` tokens/sec up to burst capacity `B`, allowing controlled bursts while enforcing steady-state rate `r`.",
		balanced: "The token bucket algorithm computes `tokens = min(capacity, tokens + elapsed * refillRate)` under a mutex, consuming 1 token per allowed request and rejecting bursts past capacity.",
		detailed: "Token bucket rate limiting decouples burst capacity from sustained throughput (`refill_per_second`). Lazy O(1) timestamp token refill avoids background ticker goroutines per client key.",
	},
	{
		triggers: []string{"cap theorem", "distributed"},
		concise:  "The CAP theorem states that during a network Partition (P), a distributed data store must trade off between linearizable Consistency (C) and full Availability (A).",
		balanced: "Brewer's CAP theorem proves that in the presence of a network partition, a distributed system can guarantee either Consistency (every read sees the latest write) or Availability (every non-failing node responds), not both.",
		detailed: "Under the CAP theorem, network partitions are inevitable, forcing distributed systems to trade off linearizable Consistency against continuous Availability (choosing CP like Raft/etcd or AP like Dynamo-style stores).",
	},
	{
		triggers: []string{"quantum computing", "qubit"},
		concise:  "Quantum computers manipulate qubits in superposition and entanglement to evaluate interfering probability amplitudes faster than classical bits on specific algebraic and simulation problems.",
		balanced: "Quantum computing uses qubits that exist in linear superpositions of 0 and 1 and leverage entanglement + interference to accelerate tasks like factoring (Shor), search (Grover), and molecular simulation.",
		detailed: "Unlike classical bits restricted to {0, 1}, quantum computers evolve unitary gates across entangled N-qubit state vectors in a 2^N Hilbert space, collapsing constructive interference onto high-probability solutions upon measurement.",
	},
	{
		triggers: []string{"acid", "database transaction"},
		concise:  "ACID stands for Atomicity, Consistency, Isolation, and Durability — the four guarantees of reliable database transactions.",
		balanced: "ACID properties guarantee safe database transactions: Atomicity (all-or-nothing), Consistency (invariants preserved), Isolation (concurrent transactions don't corrupt state), and Durability (committed writes survive crashes via WAL).",
		detailed: "Relational engines enforce Atomicity and Durability via Write-Ahead Logging (WAL), Consistency via constraints, and Isolation via MVCC snapshots or serializable lock protocols.",
	},
	{
		triggers: []string{"hello", "hi ", "say hello", "ping", "pong"},
		concise:  "Online and routing cleanly — OmniRoute switchboard ready.",
		balanced: "Hello from OmniRoute! Your multi-provider gateway, circuit breakers, and two-tier semantic cache are live.",
		detailed: "Hello! OmniRoute is online with active failover circuits, OpenAI-compatible wire translation, and L1/L2 semantic caching.",
	},
	{
		triggers: []string{"joke", "funny"},
		concise:  "There are only two hard things in computer science: cache invalidation, naming things, and off-by-one errors.",
		balanced: "A distributed systems engineer walks into a bar... at least once, possibly out of order, and occasionally twice after a retry storm.",
		detailed: "Why did the LLM gateway break up with the single-cloud deployment? Too much regional co-dependency — one East-US sneeze and nobody was talking.",
	},
}

func (p *DemoProvider) synthesizeAnswer(req ChatRequest) string {
	prompt := strings.TrimSpace(req.LastUserPrompt())
	lower := strings.ToLower(prompt)

	style := "balanced"
	nameLower := strings.ToLower(p.name + " " + p.cfg.Model)
	if strings.Contains(nameLower, "wafer") || strings.Contains(nameLower, "fast") || strings.Contains(nameLower, "8b") {
		style = "concise"
	} else if strings.Contains(nameLower, "reason") || strings.Contains(nameLower, "pro") || strings.Contains(nameLower, "sonnet") {
		style = "detailed"
	}

	if strings.Contains(lower, "exactly the word pong") || strings.TrimSpace(lower) == "ping" {
		return "PONG"
	}

	for _, entry := range benchmarkKnowledge {
		for _, trig := range entry.triggers {
			if strings.Contains(lower, trig) {
				switch style {
				case "concise":
					return entry.concise
				case "detailed":
					return entry.detailed
				default:
					return entry.balanced
				}
			}
		}
	}

	// Dynamic contextual synthesis for arbitrary user prompts
	preview := prompt
	if len(preview) > 96 {
		preview = preview[:96] + "..."
	}
	switch style {
	case "concise":
		return fmt.Sprintf("[%s · %s] Fast-path response for %q: route critical paths behind a circuit-broken gateway, keep hot embeddings L2-normalized in memory, and verify p95 latency under concurrent load.", p.name, p.cfg.Model, preview)
	case "detailed":
		return fmt.Sprintf("[%s · %s] Structured analysis for %q:\n1. Primary execution: normalize the OpenAI messages[] payload so SDK callers need zero client code changes.\n2. Cost & latency shield: check L1 SHA-256 exact cache (<1ms) followed by partition-isolated L2 cosine similarity before dialing external tokens.\n3. Failure containment: enforce sliding-window circuit breakers so upstream 429/5xx bursts reroute automatically.", p.name, p.cfg.Model, preview)
	default:
		return fmt.Sprintf("[%s · %s] Processed %q through OmniRoute's zero-login benchmark engine. In production or hybrid mode, add any provider API key in .env (or pair with keyless online models) to compare live upstream outputs side by side.", p.name, p.cfg.Model, preview)
	}
}

func (p *DemoProvider) Complete(ctx context.Context, req ChatRequest) (*Response, error) {
	delay := p.targetLatency(req.LastUserPrompt())
	select {
	case <-time.After(delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	answer := p.synthesizeAnswer(req)
	inTok := EstimateTokens(req.SystemPrompt() + " " + req.LastUserPrompt())
	outTok := EstimateTokens(answer)

	return &Response{
		Text:         answer,
		InputTokens:  inTok,
		OutputTokens: outTok,
		Provider:     p.name,
		Model:        p.cfg.Model,
		FinishReason: "stop",
	}, nil
}

func (p *DemoProvider) Stream(ctx context.Context, req ChatRequest, out chan<- Chunk) error {
	answer := p.synthesizeAnswer(req)
	words := strings.Fields(answer)
	if len(words) == 0 {
		return nil
	}

	totalDelay := p.targetLatency(req.LastUserPrompt())
	stepDelay := totalDelay / time.Duration(len(words)+1)
	if stepDelay < 4*time.Millisecond {
		stepDelay = 4 * time.Millisecond
	}
	if stepDelay > 28*time.Millisecond {
		stepDelay = 28 * time.Millisecond
	}

	for i, w := range words {
		select {
		case <-time.After(stepDelay):
		case <-ctx.Done():
			return ctx.Err()
		}
		piece := w
		if i < len(words)-1 {
			piece += " "
		}
		select {
		case out <- Chunk{Text: piece}:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	select {
	case out <- Chunk{
		InputTokens:  EstimateTokens(req.SystemPrompt() + " " + req.LastUserPrompt()),
		OutputTokens: EstimateTokens(answer),
		FinishReason: "stop",
	}:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}
