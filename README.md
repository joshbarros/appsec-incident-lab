# AppSec Incident Lab

A production-style incident-response and observability playground that simulates a cloud-native **Application Security Posture Management (ASPM)** platform. The lab is designed to demonstrate senior-level backend engineering, distributed-systems operations, customer-support triage, and application-security incident investigation on a single local machine.

## What you get

- **Go API** (`apps/findings-api`) — authoritative ingestion service for security findings.
- **Python worker** (`apps/enrichment-worker`) — async enrichment + priority scoring + retry/DLQ.
- **Next.js dashboard** (`apps/dashboard`) — operational UI for findings, metrics, scenarios.
- **Infrastructure** (`infrastructure/`) — MongoDB, Redis, RabbitMQ, Prometheus, Grafana, Tempo, OTel Collector, Nginx.
- **Incident scripts** (`scripts/`) — reproducible failure scenarios: duplicate requests, poison messages, slow workers, RabbitMQ outage, MongoDB outage.
- **Runbooks & RCAs** (`docs/runbooks`, `docs/incidents`).

## Fast start

```bash
make help            # list every available target
make bootstrap       # copy .env.example -> .env and prepare local config
make up              # build + start the entire stack
make ps              # show running services
make logs            # tail logs from all services
make smoke           # run the end-to-end smoke test
make demo            # full 7-10 minute demo
```

After `make up`, open:

| Purpose | URL |
| --- | --- |
| Dashboard (entry point) | http://localhost:8088 |
| API | http://localhost:8088/api/health/ready |
| RabbitMQ Management | http://localhost:15673 (`appsec` / `appsec_dev_only`) |
| Prometheus | http://localhost:9091 |
| Grafana | http://localhost:3001 (`admin` / `admin`) |
| Tempo | http://localhost:3200 |

See `docs/local-development.md`, `docs/architecture.md`, and `docs/demo-script.md` once Phase 10 is complete.

## Status

Phase 1 — Monorepo skeleton complete. See `docs/decisions/` for ADRs.
