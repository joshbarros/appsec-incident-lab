# =============================================================================
# AppSec Incident Lab — root Makefile
# All commands are safe to run on macOS / Linux.
# =============================================================================

SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

# ---------- Configuration ----------
PROJECT_NAME  := appsec-incident-lab
COMPOSE       := docker compose
ENV_FILE      := .env

ifeq ($(CI),)
	DOCKER_RUN  := $(COMPOSE) run --rm
else
	DOCKER_RUN  := $(COMPOSE) --progress=plain run --rm
endif

# ---------- Help (auto-generated header) ----------
.PHONY: help
help: ## Show this help
	@printf "\n\033[1m$(PROJECT_NAME)\033[0m — common targets:\n\n"
	@grep -hE '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'
	@printf "\nRun \`make <target>\` to execute a command.\n\n"

# ---------- Environment ----------
.PHONY: bootstrap
bootstrap: ## Copy .env.example to .env and ensure executable bits on scripts
	@if [ ! -f $(ENV_FILE) ]; then cp .env.example $(ENV_FILE) && echo "Created .env"; else echo ".env already exists, leaving untouched"; fi
	@chmod +x scripts/*.sh 2>/dev/null || true
	@$(COMPOSE) config -q && echo "docker-compose.yml is valid"

.PHONY: env-check
env-check: ## Validate that .env exists and is sourced
	@test -f $(ENV_FILE) || (echo "Missing .env — run \`make bootstrap\`"; exit 1)
	@echo ".env present"

# ---------- Lifecycle ----------
.PHONY: up
up: env-check ## Build images and start the full stack
	$(COMPOSE) up -d --build
	@echo "Waiting for services to become healthy..."
	@bash scripts/wait-for-services.sh

.PHONY: up-infra
up-infra: env-check ## Start only the infrastructure layer (Phase 2 — no nginx)
	$(COMPOSE) up -d --build mongodb redis rabbitmq prometheus grafana tempo otel-collector
	@bash scripts/wait-for-services.sh infra

.PHONY: up-nginx
up-nginx: env-check ## Start nginx (requires findings-api + dashboard upstreams)
	$(COMPOSE) up -d --build nginx
	@bash scripts/wait-for-services.sh nginx

.PHONY: down
down: ## Stop and remove containers (preserve volumes)
	$(COMPOSE) down

.PHONY: restart
restart: down up ## Full restart

.PHONY: clean
clean: ## Stop stack AND delete volumes (destructive)
	$(COMPOSE) down -v --remove-orphans
	@echo "All volumes removed."

.PHONY: ps
ps: ## List running services
	$(COMPOSE) ps

.PHONY: logs
logs: ## Tail logs from all services
	$(COMPOSE) logs -f --tail=100

.PHONY: build
build: env-check ## Build all images
	$(COMPOSE) build

# ---------- Tests ----------
.PHONY: test
test: test-go test-python test-web ## Run the entire test suite

.PHONY: test-go
test-go: ## Go unit tests + race
	cd apps/findings-api && go vet ./... && gofmt -l . && go test ./... -count=1 && go test ./... -count=1 -race

.PHONY: test-python
test-python: ## Python unit tests + linters
	cd apps/enrichment-worker && ruff check . && ruff format --check . && mypy app && pytest -q

.PHONY: test-web
test-web: ## Frontend lint, typecheck, tests, build
	cd apps/dashboard && npm run lint && npm run typecheck && npm test -- --run && npm run build

.PHONY: lint
lint: ## Quick lint pass
	cd apps/findings-api && go vet ./... && gofmt -l .
	cd apps/enrichment-worker && ruff check .
	cd apps/dashboard && npm run lint

.PHONY: smoke
smoke: env-check ## Run end-to-end smoke test
	@bash scripts/smoke-test.sh

.PHONY: integration-test
integration-test: env-check ## Run comprehensive integration test
	@bash scripts/integration-test.sh

# ---------- Demo & incident scenarios ----------
.PHONY: demo
demo: ## Run the 7-10 minute scripted demo
	@bash scripts/demo.sh

.PHONY: incident-duplicate
incident-duplicate: ## Trigger duplicate-request scenario
	@bash scripts/duplicate-request.sh

.PHONY: incident-poison
incident-poison: ## Trigger poison-message scenario
	@bash scripts/poison-message.sh

.PHONY: incident-slow
incident-slow: ## Trigger slow-worker scenario
	@bash scripts/slow-worker.sh

.PHONY: incident-rabbitmq
incident-rabbitmq: ## Trigger RabbitMQ outage scenario
	@bash scripts/rabbitmq-outage.sh

.PHONY: restore
restore: ## Restore environment after an incident
	@bash scripts/restore-environment.sh

# ---------- Misc ----------
.PHONY: create-finding
create-finding: ## Send a sample finding via curl
	@bash scripts/create-finding.sh

.PHONY: compose-config
compose-config: ## Validate docker-compose.yml syntax
	$(COMPOSE) config -q && echo "OK"

.PHONY: tree
tree: ## Show the directory tree (depth 3)
	@find . -maxdepth 3 -type d -not -path './.git*' | sort

# ---------- Chaos engineering ----------
.PHONY: chaos
chaos: ## Run chaos engineering experiments
	@bash scripts/chaos-engineering.sh all

# ---------- Terraform / AWS ----------
.PHONY: tf-init tf-plan tf-apply tf-destroy
tf-init: ## Initialize Terraform
	cd terraform/aws && terraform init

tf-plan: ## Terraform plan (staging)
	cd terraform/aws && terraform plan -var="environment=staging"

tf-apply: ## Terraform apply (staging)
	cd terraform/aws && terraform apply -var="environment=staging"

tf-destroy: ## Terraform destroy (staging)
	cd terraform/aws && terraform destroy -var="environment=staging"

# ---------- Kubernetes ----------
.PHONY: k8s-apply k8s-delete k8s-logs
k8s-apply: ## Apply all Kubernetes manifests
	kubectl apply -f k8s/namespace.yaml
	kubectl apply -f k8s/configmap.yaml
	kubectl apply -f k8s/secret.yaml
	kubectl apply -f k8s/mongodb.yaml
	kubectl apply -f k8s/redis.yaml
	kubectl apply -f k8s/rabbitmq.yaml
	kubectl apply -f k8s/findings-api.yaml
	kubectl apply -f k8s/enrichment-worker.yaml
	kubectl apply -f k8s/dashboard.yaml
	kubectl apply -f k8s/ingress.yaml
	kubectl apply -f k8s/prometheus.yaml
	kubectl apply -f k8s/grafana.yaml

k8s-delete: ## Delete all Kubernetes resources
	kubectl delete -f k8s/ --ignore-not-found=true

k8s-logs: ## Show Kubernetes pod logs for findings-api
	kubectl logs -l app=findings-api --tail=100

# ---------- Load testing ----------
.PHONY: load-test
load-test: ## Run k6 load test
	cd tests/load && k6 run findings-api-load.js

# ---------- Security ----------
.PHONY: security-scan
security-scan: ## Run Trivy security scan on Docker images
	trivy image appsec-incident-lab-findings-api:latest
	trivy image appsec-incident-lab-enrichment-worker:latest
	trivy image appsec-incident-lab-dashboard:latest

# ---------- System design ----------
.PHONY: system-design
system-design: ## Open system design docs
	@echo "See docs/system-design.md for system design questions"
	@echo "See docs/security-guide.md for security deep-dive"
	@echo "See docs/runbook.md for on-call scenarios"
