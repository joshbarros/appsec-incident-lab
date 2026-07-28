#!/usr/bin/env bash
# rabbitmq-outage.sh — Simulate RabbitMQ outage and verify API resilience (Phase 8)
# Stops the RabbitMQ container, creates a finding (outbox should still work),
# then restarts RabbitMQ and verifies the message is eventually delivered.
set -euo pipefail

API_URL="${API_URL:-http://localhost:8081}"
API_KEY="${API_KEY:-dev-admin-key-change-me}"
TENANT="${TENANT:-acme-corp}"

RED='\033[0;31m'
GRN='\033[0;32m'
YEL='\033[1;33m'
NC='\033[0m'

pass() { echo -e "${GRN}[PASS]${NC} $*"; }
fail() { echo -e "${RED}[FAIL]${NC} $*"; exit 1; }
info() { echo -e "${YEL}[INFO]${NC} $*"; }

LAB_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# ---------------------------------------------------------------------------
# Step 1: Stop RabbitMQ
# ---------------------------------------------------------------------------
info "Stopping RabbitMQ container..."
cd "$LAB_ROOT"
docker compose stop rabbitmq
pass "RabbitMQ stopped"

# ---------------------------------------------------------------------------
# Step 2: Create a finding — API should still accept (outbox pattern)
# ---------------------------------------------------------------------------
info "Creating a finding while RabbitMQ is down..."
EXTERNAL_ID="OUTAGE-$(date +%s)"
PAYLOAD=$(cat <<EOF
{
  "tenant_id": "$TENANT",
  "scanner": "outage-test",
  "external_id": "$EXTERNAL_ID",
  "repository": "appsec-lab",
  "application": "api",
  "environment": "prod",
  "title": "RabbitMQ outage test",
  "description": "Testing outbox resilience during broker outage.",
  "severity": "high",
  "cvss_score": 7.5,
  "cwe": "CWE-89",
  "file_path": "src/main.go",
  "line_number": 20,
  "internet_exposed": true,
  "repository_critical": true
}
EOF
)

RESP=$(curl -s -w "\n%{http_code}" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: $API_KEY" -H "X-Tenant-Id: $TENANT" \
  -d "$PAYLOAD" "$API_URL/api/v1/findings")
HTTP_CODE=$(echo "$RESP" | tail -n1)
if [[ "$HTTP_CODE" != "202" && "$HTTP_CODE" != "200" ]]; then
  fail "Create failed during outage: HTTP $HTTP_CODE"
fi
pass "Finding accepted during outage (HTTP $HTTP_CODE) — outbox working"

# ---------------------------------------------------------------------------
# Step 3: Verify finding exists in MongoDB
# ---------------------------------------------------------------------------
info "Verifying finding persisted to MongoDB..."
sleep 1
LIST=$(curl -s -H "X-API-Key: $API_KEY" -H "X-Tenant-Id: $TENANT" \
  "$API_URL/api/v1/findings?scanner=outage-test&limit=1")
COUNT=$(echo "$LIST" | jq '.count // 0')
if [[ "$COUNT" -lt 1 ]]; then
  fail "Finding not found in MongoDB"
fi
pass "Finding persisted to MongoDB"

# ---------------------------------------------------------------------------
# Step 4: Restart RabbitMQ
# ---------------------------------------------------------------------------
info "Restarting RabbitMQ..."
cd "$LAB_ROOT"
docker compose start rabbitmq

# Wait for RabbitMQ to be healthy
for i in $(seq 1 30); do
  if curl -s -u appsec:appsec_dev_only http://localhost:15673/api/overview > /dev/null 2>&1; then
    pass "RabbitMQ is back online"
    break
  fi
  sleep 2
done

# ---------------------------------------------------------------------------
# Step 5: Wait for outbox publisher to drain and worker to process
# ---------------------------------------------------------------------------
info "Waiting for outbox publisher to drain and worker to process..."
for i in $(seq 1 60); do
  sleep 2
  LIST=$(curl -s -H "X-API-Key: $API_KEY" -H "X-Tenant-Id: $TENANT" \
    "$API_URL/api/v1/findings?scanner=outage-test&limit=1")
  STATUS=$(echo "$LIST" | jq -r '.items[0].processing_status // empty')
  if [[ "$STATUS" == "processed" ]]; then
    pass "Finding eventually processed after broker recovery (${i*2}s)"
    break
  fi
done

if [[ "$STATUS" != "processed" ]]; then
  fail "Finding never processed after broker recovery"
fi

echo ""
echo "========================================"
echo -e "${GRN}RabbitMQ-outage lab PASSED${NC}"
echo "========================================"
