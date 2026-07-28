# AppSec Incident Lab — Demo Script (5 Minutes)

## Setup (pre-demo)
```bash
cd appsec-incident-lab
docker compose up -d
./scripts/wait-for-services.sh
```

---

## 1. Dashboard (30s)
Open http://localhost:3000

> "This is the real-time findings dashboard. It shows 14 findings, 4 critical, 8 processed, 6 queued. The severity donut chart and processing pipeline bars update live from the API."

---

## 2. Create a Finding (30s)
```bash
./scripts/create-finding.sh
```

> "I POST a finding with JWT auth. The API returns 202 Accepted — processing is async."

Show the response:
```json
{ "id": "...", "processing_status": "queued", "priority_score": 74 }
```

---

## 3. Idempotency Demo (45s)
```bash
./scripts/duplicate-request.sh
```

> "Watch this: first request returns 202, four replays return 200, and a payload mismatch returns 409 Conflict. Only one document exists in MongoDB."

Key talking points:
- Redis cache for sub-millisecond replay detection
- MongoDB unique index as the source of truth
- `Idempotency-Key` header is the contract

---

## 4. Worker Enrichment (30s)
```bash
# In another terminal, watch worker logs
docker compose logs -f enrichment-worker
```

> "The worker consumes from RabbitMQ, computes a deterministic priority score, generates remediation guidance, and updates MongoDB. Notice the `processing_version` increments from 1 to 2."

---

## 5. Poison Message → DLQ (45s)
```bash
./scripts/poison-message.sh
```

> "I publish a malformed message directly to RabbitMQ. The worker classifies it as a permanent failure — no retries wasted. After bounded retries, it lands in the DLQ."

Show RabbitMQ Management: http://localhost:15673
- Queue `findings.enrichment.dlq.v1` depth increased

---

## 6. Observability (45s)

**Prometheus**: http://localhost:9091/targets
> "All 5 targets are UP: API, worker, OTel collector, RabbitMQ exporter, Prometheus itself."

**Grafana**: http://localhost:3001
> "The platform overview dashboard shows dependency health, findings rate, worker failures, and processing latency p95/p99."

**Tempo trace**:
```bash
# Find a trace ID from worker logs, then:
curl "http://localhost:3200/api/traces/TRACE_ID"
```

> "This trace spans the API POST → outbox publish → RabbitMQ → worker consume → MongoDB update. Four services, one trace."

---

## 7. Incident Scenario: RabbitMQ Outage (45s)
```bash
./scripts/rabbitmq-outage.sh
```

> "I stop RabbitMQ, create a finding — the API still accepts it because of the transactional outbox. I restart RabbitMQ, and the outbox publisher drains the backlog. The finding is eventually processed."

---

## 8. Clean Up (15s)
```bash
./scripts/restore-environment.sh
```

> "One command resets everything: drops MongoDB findings, purges RabbitMQ queues, flushes Redis, restarts services."

---

## Closing (15s)
> "This lab demonstrates the patterns I use in production: idempotency, transactional outbox, optimistic locking, structured logging, distributed tracing, and metric-driven observability. Every component is tested, containerized, and reproducible."
