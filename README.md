# AppSec Incident Lab

A production-style incident-response and observability playground that simulates a cloud-native **Application Security Posture Management (ASPM)** platform. The lab is designed to demonstrate senior-level backend engineering, distributed-systems operations, customer-support triage, and application-security incident investigation on a single local machine.

## What you get

| Component | Technology | Purpose |
|-----------|-----------|---------|
| **findings-api** | Go 1.26 + chi/v5 + mongo-driver/v2 | Authoritative ingestion service with idempotency, rate limiting, circuit breaker |
| **enrichment-worker** | Python 3.13 + FastAPI + motor + aio-pika | Async enrichment, priority scoring, retry/DLQ |
| **dashboard** | Next.js 15 + Tailwind + Recharts | Operational UI with real-time SSE, analytics, audit logs |
| **infrastructure** | Docker Compose | 14 services: MongoDB, Redis, RabbitMQ, Prometheus, Grafana, Tempo, Loki, Alertmanager, Promtail, OTel Collector, Nginx |
| **observability** | OpenTelemetry + Prometheus + Grafana + Tempo + Loki + Alertmanager | Distributed tracing, metrics, logs, alerting |
| **incident scripts** | Bash | Reproducible failure scenarios |
| **chaos engineering** | Bash + Docker | Resilience validation experiments |
| **CI/CD** | GitHub Actions | Lint, test, build, security scan, deploy |
| **Kubernetes** | kubectl manifests | K8s-native deployment |
| **Terraform** | AWS provider ~> 5.0 | ECS Fargate, ALB, VPC, ECR, CloudWatch |

## Fast start

```bash
make help            # list every available target
make bootstrap       # copy .env.example -> .env and prepare local config
make up              # build + start the entire stack
make ps              # show running services
make logs            # tail logs from all services
make seed            # populate MongoDB with realistic findings
make smoke           # run the end-to-end smoke test
make integration-test # run comprehensive integration test
make demo            # full 7-10 minute demo
make chaos           # run chaos engineering experiments
```

After `make up`, open:

| Purpose | URL | Credentials |
| --- | --- | --- |
| Dashboard (entry point) | http://localhost:8088 | — |
| API health | http://localhost:8088/api/health/ready | — |
| RabbitMQ Management | http://localhost:15673 | `appsec` / `appsec_dev_only` |
| Prometheus | http://localhost:9091 | — |
| Grafana | http://localhost:3001 | `admin` / `admin` |
| Tempo | http://localhost:3200 | — |
| Loki | http://localhost:3100 | — |
| Alertmanager | http://localhost:9093 | — |

## Architecture

```mermaid
flowchart TB
    subgraph Client["Client"]
        U[User Browser]
    end

    subgraph Edge["Edge Layer"]
        N[Nginx :8088]
    end

    subgraph App["Application Layer"]
        D[Dashboard<br/>Next.js :3000]
        A[findings-api<br/>Go :8081]
        W[enrichment-worker<br/>Python :8082]
    end

    subgraph Data["Data Layer"]
        M[(MongoDB :27018)]
        R[(Redis :6380)]
        Q[(RabbitMQ :5673)]
    end

    subgraph Observability["Observability Stack"]
        P[Prometheus :9091]
        G[Grafana :3001]
        T[Tempo :3200]
        L[Loki :3100]
        AL[Alertmanager :9093]
        OT[OTel Collector :4318]
        PR[Promtail]
    end

    U -->|HTTP| N
    N -->|/| D
    N -->|/api/*| A
    A -->|Read/Write| M
    A -->|Idempotency / Cache| R
    A -->|Publish| Q
    Q -->|Consume| W
    W -->|Write| M
    A -->|Traces / Metrics| OT
    W -->|Traces / Metrics| OT
    OT -->|Traces| T
    OT -->|Metrics| P
    PR -->|Logs| L
    P -->|Alerts| AL
    P -->|Visualize| G
    T -->|Visualize| G
    L -->|Visualize| G
```

## Project Structure

```
appsec-incident-lab/
├── apps/
│   ├── findings-api/          # Go API (chi, mongo, redis, rabbitmq, otel)
│   ├── enrichment-worker/     # Python worker (FastAPI, motor, aio-pika)
│   └── dashboard/             # Next.js dashboard (Tailwind, Recharts)
├── infrastructure/
│   ├── docker-compose.yml     # 14-service local stack
│   ├── prometheus.yml         # Prometheus scrape config
│   ├── alertmanager/          # Alertmanager routing config
│   ├── loki/                  # Loki log aggregation config
│   ├── promtail/              # Promtail log scraping config
│   ├── grafana/               # Dashboards + datasources provisioning
│   ├── tempo.yml              # Tempo tracing config
│   └── otel-collector.yml     # OTel Collector pipelines
├── k8s/                       # Kubernetes manifests (12 files)
├── terraform/aws/             # Terraform ECS deployment (6 files)
├── scripts/
│   ├── wait-for-services.sh   # Health check waiter
│   ├── smoke-test.sh          # End-to-end smoke test
│   ├── integration-test.sh    # Comprehensive integration test
│   ├── seed-findings.py       # Realistic security findings seeder
│   ├── demo.sh                # 7-10 minute demo script
│   ├── duplicate-request.sh   # Incident: duplicate requests
│   ├── poison-message.sh      # Incident: poison messages
│   ├── slow-worker.sh         # Incident: slow worker
│   ├── rabbitmq-outage.sh     # Incident: RabbitMQ outage
│   ├── mongodb-outage.sh      # Incident: MongoDB outage
│   ├── restore-environment.sh # Post-incident cleanup
│   ├── create-finding.sh      # Quick finding creation
│   └── chaos-engineering.sh   # Chaos experiments
├── tests/
│   └── load/                  # k6 load tests
├── docs/
│   ├── architecture.md        # System architecture
│   ├── local-development.md   # Local dev guide
│   ├── demo-script.md         # Demo narration
│   ├── system-design.md       # System design Q&A
│   ├── security-guide.md      # Security deep-dive
│   ├── runbook.md             # On-call runbook
│   ├── decisions/             # Architecture Decision Records
│   └── incidents/             # Incident RCAs
├── .github/workflows/           # CI/CD pipelines
├── Makefile                     # Developer commands
└── README.md                    # This file
```

## Completed Phases

| Phase | Description | Commit |
|-------|-------------|--------|
| 1 | Monorepo skeleton + ADRs | `a9d2b25` |
| 2 | Infrastructure stack (Docker Compose) | `e0dc341` |
| 3 | Go findings-api (chi, mongo, redis, rabbitmq, otel) | `bd89140` |
| 4 | Python enrichment-worker (FastAPI, motor, aio-pika) | `8c6f02c` |
| 5 | Idempotency hardening (Redis + MongoDB) | `cc95054` |
| 6 | Next.js dashboard (Tailwind, Recharts, proxy) | `28c9b52` |
| 7 | Grafana dashboards (Prometheus + Tempo) | `9da9fd2` |
| 8-9 | Incident scripts + smoke test | `aa6970f` |
| 10 | System design docs | `11f2db1` |
| 11 | GitHub Actions CI/CD | `4f0b41d` |
| 12 | Kubernetes manifests | `38813ed` |
| 13-15 | OpenAPI, k6 load tests, security guide | `d9f92f0` |
| 16 | Terraform AWS ECS deployment | `426172a` |
| 17 | Chaos engineering + on-call runbook | `000f01c` |
| 18 | Makefile enhancements | `72f51cf` |
| 19 | README overhaul | `2a8ea71` |
| 20 | Alertmanager + Loki observability stack | `63e1b3a` |
| 21 | Database seeding with realistic findings | `32cf17d` |
| 22 | API rate limiting + circuit breaker | `fa83fc1` |
| 23 | Bulk operations + audit logging | `d8f1cfd` |
| 24 | OpenAPI spec update for bulk + audit | `13f2908` |
| 25 | Dashboard audit logs page | `de2136e` |
| 26 | Real-time SSE streaming | `6991dd2` |
| 27 | Advanced search + aggregation + CSV export | `14faf1f` |
| 28 | Dashboard analytics page with charts | `c751f42` |
| 29 | Webhook delivery with HMAC + retry | `7bd90b3` |
| 30 | Comprehensive integration test | `6cbebe0` |

## Key Features

- **Idempotency**: Redis-backed idempotency keys with 24h TTL + MongoDB conflict detection
- **Retry + DLQ**: RabbitMQ TTL-based retry (3 attempts) + dead-letter queue
- **Rate Limiting**: Per-IP token-bucket rate limiter (10 rps, burst 20)
- **Circuit Breaker**: Count-based breaker with Closed/Open/Half-Open states
- **Bulk Operations**: Batch create up to 100 findings, batch status updates
- **Audit Logging**: Immutable compliance trail with before/after snapshots
- **Advanced Search**: Full-text search across title/description with date range filters
- **Aggregations**: Severity distribution, scanner breakdown, status trends, top CWEs
- **CSV Export**: Export up to 10,000 findings with proper Content-Disposition
- **Real-time SSE**: Live dashboard updates via Server-Sent Events
- **Webhooks**: HMAC-SHA256 signed callbacks with exponential backoff retry
- **Observability**: OpenTelemetry traces → Tempo, Prometheus metrics, Grafana dashboards, Loki logs, Alertmanager alerts
- **Health Checks**: Liveness (`/health/live`) + readiness (`/health/ready`) with dependency checks
- **Security**: JWT authentication, RBAC (admin/viewer), input validation, rate limiting
- **Chaos Engineering**: 5 experiments validating Docker restart policies and degradation behavior
- **Load Testing**: k6 scripts for API ingestion and worker throughput
- **Multi-Platform**: Docker Compose (local), Kubernetes (on-prem), Terraform ECS (AWS)

## Documentation

| Document | Purpose |
|----------|---------|
| `docs/architecture.md` | System architecture, data flow, component interactions |
| `docs/local-development.md` | Local setup, environment variables, common commands |
| `docs/demo-script.md` | 7-10 minute demo narration with talking points |
| `docs/system-design.md` | System design questions, security deep-dive |
| `docs/security-guide.md` | Security architecture, threat model, hardening checklist |
| `docs/runbook.md` | On-call runbook with PagerDuty-style alerts and diagnosis playbooks |
| `docs/decisions/` | Architecture Decision Records (ADRs) |
| `docs/incidents/` | Incident RCAs |

## Make Targets

```bash
make help              # Show all targets
make bootstrap         # Copy .env.example -> .env
make up                # Start full stack
make down              # Stop stack
make ps                # Show running services
make logs              # Tail logs from all services
make seed              # Populate MongoDB with realistic findings
make test              # Run all tests
make test-go           # Go unit tests + race
make test-python       # Python tests + linters
make test-web          # Frontend lint + typecheck + build
make smoke             # End-to-end smoke test
make integration-test  # Comprehensive integration test
make demo              # Full demo
make chaos             # Chaos engineering
make incident-duplicate   # Trigger duplicate request incident
make incident-poison      # Trigger poison message incident
make incident-slow        # Trigger slow worker incident
make incident-rabbitmq    # Trigger RabbitMQ outage
make tf-init            # Terraform init
make tf-plan            # Terraform plan
make tf-apply           # Terraform apply
make k8s-apply          # Apply K8s manifests
make load-test          # Run k6 load test
make security-scan      # Trivy image scan
make system-design      # Open system design docs
```

## License

MIT — for educational purposes.
