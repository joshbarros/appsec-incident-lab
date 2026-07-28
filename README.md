# AppSec Incident Lab

A production-style incident-response and observability playground that simulates a cloud-native **Application Security Posture Management (ASPM)** platform. The lab is designed to demonstrate senior-level backend engineering, distributed-systems operations, customer-support triage, and application-security incident investigation on a single local machine.

## What you get

| Component | Technology | Purpose |
|-----------|-----------|---------|
| **findings-api** | Go 1.26 + chi/v5 + mongo-driver/v2 | Authoritative ingestion service for security findings |
| **enrichment-worker** | Python 3.13 + FastAPI + motor + aio-pika | Async enrichment, priority scoring, retry/DLQ |
| **dashboard** | Next.js 15 + Tailwind + Recharts | Operational UI for findings, metrics, incident scenarios |
| **infrastructure** | Docker Compose | MongoDB, Redis, RabbitMQ, Prometheus, Grafana, Tempo, OTel Collector, Nginx |
| **observability** | OpenTelemetry + Prometheus + Grafana + Tempo | Distributed tracing, metrics, dashboards |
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
make smoke           # run the end-to-end smoke test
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

## Architecture

```
┌─────────────┐     ┌─────────────┐     ┌─────────────────┐
│   Nginx     │────▶│  Dashboard  │────▶│  findings-api   │
│   :8088     │     │   :3000     │     │    :8081        │
└─────────────┘     └─────────────┘     └────────┬────────┘
                                                  │
                       ┌──────────────────────────┼──────────┐
                       │                          │          │
                  ┌────▼────┐              ┌─────▼─────┐ ┌──▼────┐
                  │ MongoDB │              │   Redis   │ │Rabbit │
                  │ :27018  │              │  :6380    │ │:5673  │
                  └─────────┘              └───────────┘ └──┬────┘
                                                            │
                                                  ┌─────────▼─────────┐
                                                  │ enrichment-worker │
                                                  │     :8082         │
                                                  └───────────────────┘
```

## Project Structure

```
appsec-incident-lab/
├── apps/
│   ├── findings-api/          # Go API (chi, mongo, redis, rabbitmq, otel)
│   ├── enrichment-worker/     # Python worker (FastAPI, motor, aio-pika)
│   └── dashboard/             # Next.js dashboard (Tailwind, Recharts)
├── infrastructure/
│   ├── docker-compose.yml     # 10-service local stack
│   ├── prometheus.yml         # Prometheus scrape config
│   ├── grafana/               # Dashboards + datasources provisioning
│   ├── tempo.yml              # Tempo tracing config
│   └── otel-collector.yml     # OTel Collector pipelines
├── k8s/                       # Kubernetes manifests (12 files)
├── terraform/aws/             # Terraform ECS deployment (6 files)
├── scripts/
│   ├── wait-for-services.sh   # Health check waiter
│   ├── smoke-test.sh          # End-to-end smoke test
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
│   ├── interview-prep.md      # System design Q&A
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
| 10 | Interview prep docs | `11f2db1` |
| 11 | GitHub Actions CI/CD | `4f0b41d` |
| 12 | Kubernetes manifests | `38813ed` |
| 13-15 | OpenAPI, k6 load tests, security guide | `d9f92f0` |
| 16 | Terraform AWS ECS deployment | `426172a` |
| 17 | Chaos engineering + on-call runbook | `000f01c` |
| 18 | Makefile enhancements | `72f51cf` |

## Key Features

- **Idempotency**: Redis-backed idempotency keys with 24h TTL + MongoDB conflict detection
- **Retry + DLQ**: RabbitMQ TTL-based retry (3 attempts) + dead-letter queue
- **Observability**: OpenTelemetry traces → Tempo, Prometheus metrics, Grafana dashboards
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
| `docs/interview-prep.md` | System design questions, security deep-dive, behavioral answers |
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
make test              # Run all tests
make test-go           # Go unit tests + race
make test-python       # Python tests + linters
make test-web          # Frontend lint + typecheck + build
make smoke             # End-to-end smoke test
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
make interview          # Open interview prep docs
```

## License

MIT — for educational and interview-prep purposes.
