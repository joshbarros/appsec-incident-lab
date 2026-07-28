# AppSec Incident Lab — Interview Cheat Sheet

## 30-Second Pitch
> "I built a production-oriented security findings platform in Go + Python + Next.js that demonstrates idempotency, transactional outbox, distributed tracing, and incident investigation. It processes AppSec findings asynchronously with RabbitMQ, enriches them with deterministic priority scoring, and surfaces everything in a real-time dashboard backed by Prometheus + Grafana + Tempo."

## Architecture at a Glance

```
┌─────────────┐     POST /api/v1/findings      ┌──────────────┐
│   Next.js   │ ────────────────────────────────→│  Go API      │
│  Dashboard  │←────────────────────────────────│  (chi)       │
└─────────────┘                                  └──────┬───────┘
                                                        │
                              ┌─────────────────────────┼─────────────────────────┐
                              │                         │                         │
                              ▼                         ▼                         ▼
                        ┌─────────┐              ┌─────────┐               ┌──────────┐
                        │ MongoDB │              │ Redis   │               │ RabbitMQ │
                        │(findings│              │(idempotency cache)      │(outbox)  │
                        │+ outbox)│              └─────────┘               └────┬─────┘
                        └─────────┘                                              │
                                                                                 │
                                                                                 ▼
                                                                        ┌──────────────┐
                                                                        │ Python Worker  │
                                                                        │ (aio-pika)     │
                                                                        │ motor + structlog│
                                                                        └──────┬───────┘
                                                                               │
                                                                               ▼
                                                                        ┌──────────┐
                                                                        │ MongoDB  │
                                                                        │ (update) │
                                                                        └──────────┘
```

## Key Decisions & Why

| Decision | Rationale |
|----------|-----------|
| **Go for API** | Chi router, slog JSON, mongo-driver/v2, go-redis/v9 — fast compile, small binary, distroless image |
| **Python for worker** | FastAPI admin, motor async Mongo, aio-pika — great for async I/O, rich ecosystem |
| **Transactional Outbox** | Dual-write problem: Mongo + RabbitMQ must be atomic. Outbox guarantees at-least-once delivery |
| **Idempotency (3 layers)** | 1) Redis cache, 2) Mongo unique index (tenant, scanner, external_id), 3) Idempotency-Key header |
| **Optimistic Locking** | `processing_version` incremented on every update — prevents double-processing in worker |
| **TTL Retry Queues** | 5s → 30s → 2m → DLQ. Exponential-ish backoff without external scheduler |
| **JWT + X-API-Key** | JWT for normal auth (tenant-scoped), X-API-Key for admin/scenario scripts |
| **OTel + Tempo** | W3C trace context propagated through HTTP → AMQP headers → worker spans |
| **Prometheus metrics** | `findings_api_findings_created_total`, `worker_messages_consumed_total`, etc. |

## Metrics to Mention

- **Idempotency hit rate**: `findings_api_findings_duplicate_total`
- **Processing latency**: `worker_message_processing_duration_seconds_bucket` (p95/p99)
- **Dead letters**: `worker_messages_dead_lettered_total`
- **Dependency health**: `findings_api_dependency_health` (MongoDB, Redis, RabbitMQ)

## Incident Scenarios (Talk Through These)

1. **Duplicate Request**: Same `Idempotency-Key` → 200 on replay, 409 on payload mismatch
2. **Poison Message**: Malformed JSON → permanent failure → straight to DLQ (no retries wasted)
3. **Slow Worker**: Inject 5s delay → finding stays `processing` → eventually `processed`
4. **RabbitMQ Outage**: API still accepts (outbox), message drains after broker recovery
5. **Optimistic Conflict**: Two workers race → one wins, other retries via TTL queue

## Commands to Know

```bash
# Smoke test everything
./scripts/smoke-test.sh

# Create a finding
./scripts/create-finding.sh

# Test idempotency
./scripts/duplicate-request.sh

# Test DLQ
./scripts/poison-message.sh

# View traces
curl http://localhost:3200/api/traces

# View metrics
curl http://localhost:8081/metrics
```

## Common Interview Questions

**Q: How do you prevent duplicate processing?**
A: Three layers: Redis cache for fast replay, MongoDB unique index for structural dedup, and optimistic locking (`processing_version`) in the worker so even if two messages arrive, only one update succeeds.

**Q: What happens if RabbitMQ is down?**
A: The API still accepts requests. The outbox message is written to MongoDB in the same transaction as the finding. A background publisher goroutine polls the outbox and delivers once RabbitMQ is back.

**Q: How do you trace across services?**
A: OpenTelemetry W3C trace context. The Go API injects `traceparent` into AMQP headers. The Python worker extracts it and continues the span. All traces land in Tempo, queryable from Grafana.

**Q: Why not use a message bus like Kafka?**
A: For this scale (single-tenant lab), RabbitMQ with TTL+DLX queues is simpler and requires no additional infrastructure. Kafka would be overkill and adds operational complexity (ZooKeeper/KRaft, partition tuning).

**Q: How would you scale this?**
A: Horizontal: run multiple API instances behind Nginx (already in compose), multiple workers with shared prefetch. Vertical: shard MongoDB by tenant_id, add Redis Cluster for idempotency cache, use RabbitMQ quorum queues for HA.
