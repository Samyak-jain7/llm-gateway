# LLM Gateway — Cost-Optimizing API Router

A high-performance API gateway for LLM requests with semantic caching, cost tracking, model routing, and rate limiting. Built in Go.

## Features

- **Multi-Provider Support** — OpenAI + Anthropic via unified API
- **Semantic Caching** — Keyword-overlap cache for similar prompts (Redis-backed)
- **Cost Tracking** — Per-request USD cost, aggregated spend analytics
- **Model Routing** — Route requests to optimal models by config
- **Rate Limiting** — Per-API-key token bucket rate limiting
- **Analytics** — Full request history with filtering, pagination, totals
- **Observability** — Latency, cache hit rate, token usage stats

## Quick Start

```bash
# Clone
git clone https://github.com/sj221097/llm-gateway.git
cd llm-gateway

# Copy env
cp .env.example .env
# Edit .env and add your API keys

# Run with Docker Compose
docker compose up
```

Gateway runs at `http://localhost:8080`.

## API Reference

### Chat Completions

```bash
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer sk-test-key-1" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-4o-mini",
    "messages": [{"role": "user", "content": "Hello!"}]
  }'
```

### Embeddings

```bash
curl -X POST http://localhost:8080/v1/embeddings \
  -H "Authorization: Bearer sk-test-key-1" \
  -H "Content-Type: application/json" \
  -d '{"model": "text-embedding-3-small", "input": "Hello world"}'
```

### Analytics

```bash
curl "http://localhost:8080/v1/analytics?limit=50&model=gpt-4o-mini" \
  -H "Authorization: Bearer sk-test-key-1"
```

### Stats

```bash
curl http://localhost:8080/v1/stats \
  -H "Authorization: Bearer sk-test-key-1"
```

### Invalidate Cache

```bash
curl -X DELETE "http://localhost:8080/v1/cache?pattern=*" \
  -H "Authorization: Bearer sk-test-key-1"
```

### Health

```bash
curl http://localhost:8080/health
```

## Configuration

| Variable | Default | Description |
|---|---|---|
| `PORT` | 8080 | Server port |
| `LOG_LEVEL` | info | Log level (debug/info/warn/error) |
| `OPENAI_API_KEY` | — | OpenAI API key |
| `ANTHROPIC_API_KEY` | — | Anthropic API key |
| `REDIS_URL` | redis://localhost:6379/0 | Redis connection URL |
| `SEMANTIC_CACHE_ENABLED` | false | Enable semantic prompt caching |
| `SEMANTIC_CACHE_THRESHOLD` | 0.92 | Similarity threshold for cache hits |
| `RATE_LIMIT_REQUESTS` | 100 | Max requests per window |
| `RATE_LIMIT_WINDOW_SECONDS` | 60 | Rate limit window |
| `DEFAULT_ROUTING` | openai=gpt-4o-mini | Default model routing |
| `API_KEYS` | — | Comma-separated API keys |
| `CORS_ORIGINS` | * | Allowed CORS origins |
| `STORAGE_PATH` | — | JSON file for persistent analytics |

## Pricing

Built-in pricing for popular models (per 1M tokens):

| Model | Input | Output |
|---|---|---|
| GPT-4o | $2.50 | $10.00 |
| GPT-4o-mini | $0.15 | $0.60 |
| Claude 3.5 Sonnet | $3.00 | $15.00 |
| Claude 3 Haiku | $0.25 | $1.25 |

## Deploy

### Docker Compose (Recommended)

```bash
docker compose up -d
```

### Docker Only

```bash
docker build -t llm-gateway .
docker run -p 8080:8080 \
  -e OPENAI_API_KEY=sk-... \
  -e ANTHROPIC_API_KEY=sk-ant-... \
  -e API_KEYS=sk-my-key \
  llm-gateway
```

### Binary

```bash
go build -o gateway .
./gateway
```

## Architecture

```
Request → Auth → RateLimit → Handler → Cache (Redis)
                                     → Router (OpenAI/Anthropic)
                                     → Analytics (Storage)
                                     → Response
```

## License

MIT
