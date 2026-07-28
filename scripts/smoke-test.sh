#!/usr/bin/env bash
# smoke-test.sh — Full-stack smoke test (Phase 9)
# Validates: API health, JWT auth, idempotency, outbox → worker → Mongo,
# Prometheus targets, Grafana, RabbitMQ management.
set -euo pipefail

API_URL="${API_URL:-http://localhost:8081}"
WORKER_ADMIN="${WORKER_ADMIN:-http://localhost:8082}"
API_KEY="${API_KEY:-dev-admin-key-change-me}"
JWT_SECRET="${JWT_SECRET:-dev-only-do-not-use-in-prod-9f3c2b8a}"
JWT_ISSUER="${JWT_ISSUER:-appsec-incident-lab}"
TENANT="${TENANT:-acme-corp}"

RED='\033[0;31m'
GRN='\033[0;32m'
YEL='\033[1;33m'
NC='\033[0m'

pass() { echo -e "${GRN}[PASS]${NC} $*"; }
fail() { echo -e "${RED}[FAIL]${NC} $*"; exit 1; }
info() { echo -e "${YEL}[INFO]${NC} $*"; }

ERRORS=0

# ---------------------------------------------------------------------------
# 1. API health
# ---------------------------------------------------------------------------
info "Test 1: API health endpoints"
for ep in live ready; do
  CODE=$(curl -s -o /dev/null -w "%{http_code}" "$API_URL/health/$ep")
  if [[ "$CODE" == "200" || "$CODE" == "503" ]]; then
    pass "health/$ep returned $CODE"
  else
    fail "health/$ep returned $CODE"
  fi
done

# ---------------------------------------------------------------------------
# 2. JWT auth
# ---------------------------------------------------------------------------
info "Test 2: JWT authentication"
TOKEN=$(cd "$(dirname "$0")/../apps/findings-api" && \
  JWT_SECRET="$JWT_SECRET" JWT_ISSUER="$JWT_ISSUER" \
  go run ./cmd/mint-jwt/main.go --tenant "$TENANT" --ttl 1h)

RESP=$(curl -s -o /dev/null -w "%{http_code}" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"tenant_id":"acme-corp","scanner":"smoke","external_id":"1","repository":"r","application":"a","environment":"prod","title":"t","description":"d","severity":"high","cvss_score":7.5}' \
  "$API_URL/api/v1/findings")
if [[ "$RESP" == "202" ]]; then
  pass "JWT auth works (202)"
else
  fail "JWT auth failed: HTTP $RESP"
fi

# ---------------------------------------------------------------------------
# 3. Idempotency
# ---------------------------------------------------------------------------
info "Test 3: Idempotency"
IDEM_KEY="smoke-idem-$(date +%s)"
RESP1=$(curl -s -w "\n%{http_code}" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: $IDEM_KEY" \
  -d '{"tenant_id":"acme-corp","scanner":"smoke-idem","external_id":"IDEM-1","repository":"r","application":"a","environment":"prod","title":"idem","description":"d","severity":"medium","cvss_score":5.0}' \
  "$API_URL/api/v1/findings")
C1=$(echo "$RESP1" | tail -n1)

RESP2=$(curl -s -w "\n%{http_code}" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: $IDEM_KEY" \
  -d '{"tenant_id":"acme-corp","scanner":"smoke-idem","external_id":"IDEM-1","repository":"r","application":"a","environment":"prod","title":"idem","description":"d","severity":"medium","cvss_score":5.0}' \
  "$API_URL/api/v1/findings")
C2=$(echo "$RESP2" | tail -n1)

if [[ "$C1" == "202" && "$C2" == "200" ]]; then
  pass "Idempotency: first=202, replay=200"
else
  fail "Idempotency failed: first=$C1 replay=$C2"
fi

# ---------------------------------------------------------------------------
# 4. Worker processing
# ---------------------------------------------------------------------------
info "Test 4: Worker eventually processes finding"
sleep 2
for i in $(seq 1 30); do
  LIST=$(curl -s -H "Authorization: Bearer $TOKEN" \
    "$API_URL/api/v1/findings?scanner=smoke-idem&limit=1")
  STATUS=$(echo "$LIST" | jq -r '.items[0].processing_status // empty')
  if [[ "$STATUS" == "processed" ]]; then
    pass "Worker processed finding (${i}s)"
    break
  fi
  sleep 1
done
if [[ "$STATUS" != "processed" ]]; then
  fail "Worker did not process finding within 30s"
fi

# ---------------------------------------------------------------------------
# 5. Prometheus targets
# ---------------------------------------------------------------------------
info "Test 5: Prometheus targets UP"
TARGETS=$(curl -s "http://localhost:9091/api/v1/targets" | jq -r '.data.activeTargets[] | select(.health=="up") | .labels.job' | sort -u | tr '\n' ' ')
if echo "$TARGETS" | grep -q "findings-api" && echo "$TARGETS" | grep -q "enrichment-worker"; then
  pass "Prometheus scraping findings-api and enrichment-worker"
else
  fail "Prometheus missing targets: $TARGETS"
fi

# ---------------------------------------------------------------------------
# 6. Grafana
# ---------------------------------------------------------------------------
info "Test 6: Grafana health"
GF_CODE=$(curl -s -o /dev/null -w "%{http_code}" "http://localhost:3001/api/health")
if [[ "$GF_CODE" == "200" ]]; then
  pass "Grafana healthy"
else
  fail "Grafana unhealthy: $GF_CODE"
fi

# ---------------------------------------------------------------------------
# 7. RabbitMQ management
# ---------------------------------------------------------------------------
info "Test 7: RabbitMQ management API"
RMQ_CODE=$(curl -s -o /dev/null -w "%{http_code}" -u appsec:appsec_dev_only "http://localhost:15673/api/overview")
if [[ "$RMQ_CODE" == "200" ]]; then
  pass "RabbitMQ management API reachable"
else
  fail "RabbitMQ management API: $RMQ_CODE"
fi

# ---------------------------------------------------------------------------
# Summary
# ---------------------------------------------------------------------------
echo ""
echo "========================================"
echo -e "${GRN}Smoke test PASSED${NC}"
echo "========================================"
echo "API:        $API_URL"
echo "Prometheus: http://localhost:9091"
echo "Grafana:    http://localhost:3001"
echo "RabbitMQ:   http://localhost:15673"
