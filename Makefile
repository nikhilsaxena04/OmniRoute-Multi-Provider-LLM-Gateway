.PHONY: build run doctor test eval docker-up docker-obs docker-full docker-down clean

# Build the single-binary Go gateway (includes embedded Web UI + Semantic Cache)
build:
	cd gateway && go build -o omni-router main.go

# Build and run the gateway locally on :8787
run: build
	cd gateway && ./omni-router

# Build and run locally in public DEMO_MODE
demo: build
	cd gateway && DEMO_MODE=true ./omni-router

# Validate config, active providers, and cache readiness
doctor: build
	cd gateway && ./omni-router --doctor

# Run all unit & concurrency-race tests
test:
	cd gateway && go test -race -v ./...

# Run model benchmark + semantic cache ROI evaluation against a running gateway
eval:
	python3 eval/evaluate_models.py

# Spin up minimal single-container gateway
docker-up:
	docker compose up -d --builds

# Spin up Gateway + Prometheus + Grafana
docker-obs:
	docker compose --profile observability up -d --build

# Spin up Gateway + Redis + Prometheus + Grafana
docker-full:
	CACHE_BACKEND=redis REDIS_ADDR=redis:6379 docker compose --profile full up -d --build

# Tear down all stack profiles
docker-down:
	docker compose --profile full down

# Clean compiled binaries
clean:
	rm -f gateway/omni-router
