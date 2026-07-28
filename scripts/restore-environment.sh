#!/usr/bin/env bash
# restore-environment.sh — Reset the lab to a clean state (Phase 8)
# Drops Mongo findings (keeps topology), purges RabbitMQ queues, flushes Redis.
set -euo pipefail

RED='\033[0;31m'
GRN='\033[0;32m'
YEL='\033[1;33m'
NC='\033[0m'

pass() { echo -e "${GRN}[PASS]${NC} $*"; }
fail() { echo -e "${RED}[FAIL]${NC} $*"; exit 1; }
info() { echo -e "${YEL}[INFO]${NC} $*"; }

LAB_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$LAB_ROOT"

info "Restoring environment to clean state..."

# ---------------------------------------------------------------------------
# 1. Drop findings collection (keep outbox for audit if desired)
# ---------------------------------------------------------------------------
info "Dropping MongoDB findings collection..."
if docker compose exec -T mongodb mongosh --quiet --eval "
  db = db.getSiblingDB('appsec');
  db.findings.drop();
  print('dropped findings');
" > /dev/null 2>&1; then
  pass "MongoDB findings dropped"
else
  fail "Failed to drop MongoDB findings"
fi

# ---------------------------------------------------------------------------
# 2. Purge RabbitMQ queues
# ---------------------------------------------------------------------------
info "Purging RabbitMQ queues..."
RABBIT_API="http://localhost:15673/api"
AUTH="appsec:appsec_dev_only"

for queue in findings.enrichment.v1 findings.enrichment.retry.5s.v1 findings.enrichment.retry.30s.v1 findings.enrichment.retry.2m.v1 findings.enrichment.dlq.v1 findings.processed.v1; do
  curl -s -u "$AUTH" -X DELETE "$RABBIT_API/queues/%2f/$queue/contents" > /dev/null 2>&1 || true
done
pass "RabbitMQ queues purged"

# ---------------------------------------------------------------------------
# 3. Flush Redis
# ---------------------------------------------------------------------------
info "Flushing Redis..."
if docker compose exec -T redis redis-cli -a redis_dev_only FLUSHDB > /dev/null 2>&1; then
  pass "Redis flushed"
else
  fail "Failed to flush Redis"
fi

# ---------------------------------------------------------------------------
# 4. Restart services to clear in-memory state
# ---------------------------------------------------------------------------
info "Restarting application services..."
docker compose restart findings-api enrichment-worker > /dev/null 2>&1
pass "Services restarted"

# ---------------------------------------------------------------------------
# 5. Verify health
# ---------------------------------------------------------------------------
info "Verifying health endpoints..."
sleep 3
for endpoint in "http://localhost:8081/health/live" "http://localhost:8082/health"; do
  if curl -s -o /dev/null -w "%{http_code}" "$endpoint" | grep -q "200"; then
    pass "$endpoint healthy"
  else
    fail "$endpoint not healthy"
  fi
done

echo ""
echo "========================================"
echo -e "${GRN}Environment restored${NC}"
echo "========================================"
