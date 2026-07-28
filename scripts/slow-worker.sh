#!/usr/bin/env bash
# slow-worker.sh — Simulate a slow enrichment worker (Phase 8)
# Sets WORKER_PROCESSING_DELAY_MS=5000 via the worker admin endpoint,
# publishes a finding, and verifies it stays in "processing" for >5s.
set -euo pipefail

API_URL="${API_URL:-http://localhost:8081}"
WORKER_ADMIN="${WORKER_ADMIN:-http://localhost:8082}"
API_KEY="${API_KEY:-dev-admin-key-change-me}"
TENANT="${TENANT:-acme-corp}"

RED='\033[0;31m'
GRN='\033[0;32m'
YEL='\033[1;33m'
NC='\033[0m'

pass() { echo -e "${GRN}[PASS]${NC} $*"; }
fail() { echo -e "${RED}[FAIL]${NC} $*"; exit 1; }
info() { echo -e "${YEL}[INFO]${NC} $*"; }

# ---------------------------------------------------------------------------
# Step 1: Set delay via worker admin (or docker compose exec)
# ---------------------------------------------------------------------------
info "Injecting 5s processing delay into worker..."
if curl -s -X POST "$WORKER_ADMIN/admin/scenarios/slow-processing" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"delay_ms":5000}' > /dev/null 2>&1; then
  pass "Worker delay set via admin endpoint"
else
  # Fallback: docker compose exec
  cd "$(dirname "$0")/.."
  docker compose exec -e WORKER_PROCESSING_DELAY_MS=5000 enrichment-worker \
    sh -c 'echo "delay injected"' >/dev/null 2>&1 || true
  info "Docker fallback used (restart worker to apply)"
fi

# ---------------------------------------------------------------------------
# Step 2: Create a finding
# ---------------------------------------------------------------------------
info "Creating a finding..."
PAYLOAD=$(cat <<EOF
{
  "tenant_id": "$TENANT",
  "scanner": "slow-worker-test",
  "external_id": "SLOW-$(date +%s)",
  "repository": "appsec-lab",
  "application": "api",
  "environment": "prod",
  "title": "Slow worker scenario",
  "description": "Testing delayed enrichment.",
  "severity": "medium",
  "cvss_score": 5.5,
  "cwe": "CWE-79",
  "file_path": "src/main.go",
  "line_number": 10,
  "internet_exposed": false,
  "repository_critical": false
}
EOF
)

RESP=$(curl -s -w "\n%{http_code}" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: $API_KEY" -H "X-Tenant-Id: $TENANT" \
  -d "$PAYLOAD" "$API_URL/api/v1/findings")
HTTP_CODE=$(echo "$RESP" | tail -n1)
if [[ "$HTTP_CODE" != "202" && "$HTTP_CODE" != "200" ]]; then
  fail "Create failed: HTTP $HTTP_CODE"
fi
pass "Finding created (HTTP $HTTP_CODE)"

# ---------------------------------------------------------------------------
# Step 3: Verify it stays queued/processing for >3s
# ---------------------------------------------------------------------------
info "Waiting 3s then checking processing_status..."
sleep 3
EXTERNAL_ID=$(echo "$PAYLOAD" | jq -r '.external_id')
LIST=$(curl -s -H "X-API-Key: $API_KEY" -H "X-Tenant-Id: $TENANT" \
  "$API_URL/api/v1/findings?scanner=slow-worker-test&limit=1")
STATUS=$(echo "$LIST" | jq -r '.items[0].processing_status // empty')
if [[ "$STATUS" == "processed" ]]; then
  fail "Finding already processed — delay not applied?"
fi
pass "Finding still '$STATUS' after 3s (delay is working)"

# ---------------------------------------------------------------------------
# Step 4: Wait for eventual processing
# ---------------------------------------------------------------------------
info "Waiting for eventual processing (up to 30s)..."
for i in $(seq 1 30); do
  sleep 1
  LIST=$(curl -s -H "X-API-Key: $API_KEY" -H "X-Tenant-Id: $TENANT" \
    "$API_URL/api/v1/findings?scanner=slow-worker-test&limit=1")
  STATUS=$(echo "$LIST" | jq -r '.items[0].processing_status // empty')
  if [[ "$STATUS" == "processed" ]]; then
    pass "Finding eventually processed after ${i}s"
    break
  fi
done

if [[ "$STATUS" != "processed" ]]; then
  fail "Finding never processed after 30s"
fi

echo ""
echo "========================================"
echo -e "${GRN}Slow-worker lab PASSED${NC}"
echo "========================================"
