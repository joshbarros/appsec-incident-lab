#!/usr/bin/env bash
# demo.sh — Orchestrated 5-minute demo for interviews (Phase 10)
# Runs through dashboard, idempotency, worker, DLQ, observability.
set -euo pipefail

API_URL="${API_URL:-http://localhost:8081}"
API_KEY="${API_KEY:-dev-admin-key-change-me}"
JWT_SECRET="${JWT_SECRET:-dev-only-do-not-use-in-prod-9f3c2b8a}"
JWT_ISSUER="${JWT_ISSUER:-appsec-incident-lab}"
TENANT="${TENANT:-acme-corp}"

YEL='\033[1;33m'
GRN='\033[0;32m'
BLU='\033[0;34m'
NC='\033[0m'

info()  { echo -e "${YEL}[DEMO]${NC} $*"; }
step()  { echo -e "${BLU}[STEP]${NC} $*"; }
pass()  { echo -e "${GRN}[OK]${NC} $*"; }

LAB_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

info "========================================"
info "AppSec Incident Lab — 5-Minute Demo"
info "========================================"
echo ""

# ---------------------------------------------------------------------------
# 1. Dashboard
# ---------------------------------------------------------------------------
step "1. Open the dashboard: http://localhost:3000"
step "   (Shows real-time findings, severity chart, processing pipeline)"
read -rp "   Press Enter when ready..."

# ---------------------------------------------------------------------------
# 2. Create a finding
# ---------------------------------------------------------------------------
step "2. Creating a finding via API..."
"$LAB_ROOT/scripts/create-finding.sh" > /dev/null 2>&1
pass "Finding created (202 Accepted)"

# ---------------------------------------------------------------------------
# 3. Idempotency
# ---------------------------------------------------------------------------
step "3. Running idempotency test..."
"$LAB_ROOT/scripts/duplicate-request.sh" > /dev/null 2>&1
pass "Idempotency verified (202 → 200 → 409)"

# ---------------------------------------------------------------------------
# 4. Worker enrichment
# ---------------------------------------------------------------------------
step "4. Checking worker processed the finding..."
sleep 2
LIST=$(curl -s -H "X-API-Key: $API_KEY" -H "X-Tenant-Id: $TENANT" \
  "$API_URL/api/v1/findings?scanner=duplicate-test-scanner&limit=1")
STATUS=$(echo "$LIST" | jq -r '.items[0].processing_status // empty')
if [[ "$STATUS" == "processed" ]]; then
  pass "Worker enriched finding (processing_status=processed)"
else
  echo "   (status=$STATUS — may need a few more seconds)"
fi

# ---------------------------------------------------------------------------
# 5. Poison message / DLQ
# ---------------------------------------------------------------------------
step "5. Publishing poison message and verifying DLQ..."
"$LAB_ROOT/scripts/poison-message.sh" > /dev/null 2>&1
pass "Poison message reached DLQ"

# ---------------------------------------------------------------------------
# 6. Observability URLs
# ---------------------------------------------------------------------------
step "6. Observability endpoints:"
echo "   Prometheus: http://localhost:9091"
echo "   Grafana:    http://localhost:3001"
echo "   Tempo:      http://localhost:3200"
echo "   RabbitMQ:   http://localhost:15673 (appsec / appsec_dev_only)"

# ---------------------------------------------------------------------------
# 7. Smoke test (optional finale)
# ---------------------------------------------------------------------------
step "7. Running full smoke test..."
"$LAB_ROOT/scripts/smoke-test.sh" > /dev/null 2>&1
pass "Smoke test passed"

# ---------------------------------------------------------------------------
# Closing
# ---------------------------------------------------------------------------
echo ""
info "========================================"
info "Demo complete!"
info "========================================"
info "Cheat sheet:  docs/interview/cheat-sheet.md"
info "Demo script:  docs/interview/demo-script.md"
info "Pitch:        docs/interview/pitch.md"
