# AppSec Incident Lab — Elevator Pitch (2 Minutes)

## The Problem
Application security teams are flooded with scanner findings — Snyk, SonarQube, custom tools — but they lack a unified pipeline to ingest, prioritize, enrich, and track remediation. Duplicate reports, lost messages, and no observability make incident response slow and error-prone.

## The Solution
I built **AppSec Incident Lab**, a production-oriented platform that ingests security findings via a Go API, enriches them asynchronously with a Python worker, and surfaces everything in a real-time Next.js dashboard.

## Key Technical Depth

**Idempotency & Reliability**
- Three-layer deduplication: Redis cache, MongoDB unique index, and optimistic locking (`processing_version`)
- Transactional outbox pattern: finding + event are written atomically to MongoDB; a background publisher drains to RabbitMQ
- Even if RabbitMQ is down, the API keeps accepting requests — messages are never lost

**Observability**
- OpenTelemetry traces propagated across HTTP → AMQP → worker → MongoDB
- Prometheus metrics for every stage: ingestion rate, processing latency p95/p99, dead letters, dependency health
- Grafana dashboard auto-provisioned; Tempo stores traces

**Incident Scenarios**
- Duplicate requests → 200 replay, 409 on payload mismatch
- Poison messages → classified as permanent failure, routed to DLQ without wasted retries
- Slow worker → inject delay, verify finding stays `processing`, eventually `processed`
- Broker outage → outbox guarantees delivery after recovery

## Stack
- **Go 1.26** (chi, mongo-driver/v2, go-redis/v9, OTel, JWT)
- **Python 3.13** (FastAPI, motor, aio-pika, structlog, OTel)
- **Next.js 15** (Tailwind, Recharts, server-side proxy)
- **Infrastructure**: MongoDB, Redis, RabbitMQ, Prometheus, Grafana, Tempo, OTel Collector, Nginx
- **Deployment**: Docker Compose, multi-stage distroless images, non-root containers

## Outcome
A fully tested, reproducible lab that demonstrates senior backend engineering, SRE practices, and security-aware design — ready to whiteboard in any interview.
