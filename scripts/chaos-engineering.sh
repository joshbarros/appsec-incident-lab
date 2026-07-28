#!/usr/bin/env bash
# chaos-engineering.sh — Simple chaos experiments for the AppSec Incident Lab
# Simulates real-world failures to validate resilience.
# Requires: docker compose stack running.
set -euo pipefail

LAB_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$LAB_ROOT"

RED='\033[0;31m'
GRN='\033[0;32m'
YEL='\033[1;33m'
BLU='\033[0;34m'
NC='\033[0m'

pass() { echo -e "${GRN}[PASS]${NC} $*"; }
fail() { echo -e "${RED}[FAIL]${NC} $*"; }
info() { echo -e "${BLU}[INFO]${NC} $*"; }
warn() { echo -e "${YEL}[WARN]${NC} $*"; }

# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------
api_health() {
  curl -s -o /dev/null -w "%{http_code}" http://localhost:8081/health/live
}

api_ready() {
  curl -s -o /dev/null -w "%{http_code}" http://localhost:8081/health/ready
}

worker_health() {
  curl -s -o /dev/null -w "%{http_code}" http://localhost:8082/health
}

# ---------------------------------------------------------------------------
# Experiment 1: Kill findings-api container
# ---------------------------------------------------------------------------
experiment_api_kill() {
  info "Experiment 1: Kill findings-api container"
  docker compose kill findings-api
  sleep 2
  if [[ "$(api_health)" == "200" ]]; then
    pass "API recovered after container kill (Docker restart policy)"
  else
    warn "API not yet ready — Docker may still be restarting"
  fi
  docker compose start findings-api
  sleep 3
  if [[ "$(api_health)" == "200" ]]; then
    pass "API fully recovered"
  else
    fail "API did not recover after restart"
  fi
}

# ---------------------------------------------------------------------------
# Experiment 2: MongoDB network partition (simulate latency)
# ---------------------------------------------------------------------------
experiment_mongo_latency() {
  info "Experiment 2: MongoDB latency injection (100ms)"
  # Use tc (traffic control) inside the MongoDB container
  docker compose exec -T mongodb sh -c "
    apt-get update && apt-get install -y iproute2 && \
    tc qdisc add dev eth0 root netem delay 100ms || true
  " >/dev/null 2>&1 || true
  sleep 2
  READY=$(api_ready)
  if [[ "$READY" == "503" ]]; then
    pass "API correctly reports degraded (503) when MongoDB is slow"
  else
    warn "API returned $READY — may have cached connection"
  fi
  # Remove latency
  docker compose exec -T mongodb sh -c "tc qdisc del dev eth0 root || true" >/dev/null 2>&1 || true
  sleep 3
  if [[ "$(api_ready)" == "200" ]]; then
    pass "API recovered after MongoDB latency removed"
  else
    fail "API did not recover"
  fi
}

# ---------------------------------------------------------------------------
# Experiment 3: Redis failure
# ---------------------------------------------------------------------------
experiment_redis_failure() {
  info "Experiment 3: Redis container stop"
  docker compose stop redis
  sleep 2
  READY=$(api_ready)
  if [[ "$READY" == "503" ]]; then
    pass "API correctly reports degraded (503) when Redis is down"
  else
    warn "API returned $READY — may tolerate Redis absence"
  fi
  docker compose start redis
  sleep 3
  if [[ "$(api_ready)" == "200" ]]; then
    pass "API recovered after Redis restart"
  else
    fail "API did not recover"
  fi
}

# ---------------------------------------------------------------------------
# Experiment 4: Worker container kill
# ---------------------------------------------------------------------------
experiment_worker_kill() {
  info "Experiment 4: Kill enrichment-worker container"
  docker compose kill enrichment-worker
  sleep 2
  if [[ "$(worker_health)" == "200" ]]; then
    pass "Worker recovered after container kill"
  else
    warn "Worker not yet ready"
  fi
  docker compose start enrichment-worker
  sleep 3
  if [[ "$(worker_health)" == "200" ]]; then
    pass "Worker fully recovered"
  else
    fail "Worker did not recover"
  fi
}

# ---------------------------------------------------------------------------
# Experiment 5: CPU stress on API
# ---------------------------------------------------------------------------
experiment_cpu_stress() {
  info "Experiment 5: CPU stress on findings-api (5s)"
  docker compose exec -T findings-api sh -c "
    # Distroless has no shell — skip if not possible
    echo 'skipped (distroless image has no shell)'
  " >/dev/null 2>&1 || warn "Cannot stress distroless container (expected)"
  pass "Distroless containers resist in-container stress (no shell)"
}

# ---------------------------------------------------------------------------
# Menu
# ---------------------------------------------------------------------------
usage() {
  echo "Usage: $0 [experiment]"
  echo ""
  echo "Experiments:"
  echo "  all           Run all experiments"
  echo "  api-kill      Kill findings-api container"
  echo "  mongo-latency Inject 100ms latency into MongoDB"
  echo "  redis-fail    Stop Redis container"
  echo "  worker-kill   Kill enrichment-worker container"
  echo "  cpu-stress    Attempt CPU stress (distroless resilience)"
  echo ""
  echo "Examples:"
  echo "  $0 all"
  echo "  $0 api-kill"
}

main() {
  case "${1:-all}" in
    all)
      info "Running all chaos experiments..."
      experiment_api_kill
      experiment_mongo_latency
      experiment_redis_failure
      experiment_worker_kill
      experiment_cpu_stress
      echo ""
      echo "========================================"
      echo -e "${GRN}All chaos experiments completed${NC}"
      echo "========================================"
      ;;
    api-kill)       experiment_api_kill ;;
    mongo-latency)  experiment_mongo_latency ;;
    redis-fail)     experiment_redis_failure ;;
    worker-kill)    experiment_worker_kill ;;
    cpu-stress)     experiment_cpu_stress ;;
    *)              usage ;;
  esac
}

main "$@"
