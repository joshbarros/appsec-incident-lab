#!/usr/bin/env bash
# duplicate-request.sh — Idempotency & replay validation (Phase 5)
# Posts the same finding multiple times with the same Idempotency-Key.
# Expects: first = 202 Accepted, replays = 200 OK, payload mismatch = 409 Conflict.
# Finally asserts only one Mongo document exists for the (tenant, scanner, external_id).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
LAB_ROOT="$(dirname "$SCRIPT_DIR")"

# ---------------------------------------------------------------------------
# Config (override via env)
# ---------------------------------------------------------------------------
API_URL="${API_URL:-http://localhost:8081}"
API_KEY="${API_KEY:-dev-admin-key-change-me}"
JWT_SECRET="${JWT_SECRET:-dev-only-do-not-use-in-prod-9f3c2b8a}"
JWT_ISSUER="${JWT_ISSUER:-appsec-incident-lab}"
TENANT="${TENANT:-acme-corp}"
IDEM_KEY="${IDEM_KEY:-test-idem-$(date +%s)}"

# Colors
RED='\033[0;31m'
GRN='\033[0;32m'
YEL='\033[1;33m'
NC='\033[0m'

pass() { echo -e "${GRN}[PASS]${NC} $*"; }
fail() { echo -e "${RED}[FAIL]${NC} $*"; exit 1; }
info() { echo -e "${YEL}[INFO]${NC} $*"; }

# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------
mint_jwt() {
  cd "$LAB_ROOT/apps/findings-api"
  JWT_SECRET="$JWT_SECRET" JWT_ISSUER="$JWT_ISSUER" \
    go run ./cmd/mint-jwt/main.go --tenant "$TENANT" --ttl 1h
}

TOKEN=""
get_token() {
  if [[ -z "$TOKEN" ]]; then TOKEN=$(mint_jwt); fi
  echo "$TOKEN"
}

api_post() {
  local body="$1"
  local extra_headers="${2:-}"
  curl -s -w "\n%{http_code}" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $(get_token)" \
    ${extra_headers:+-H "$extra_headers"} \
    -d "$body" \
    "$API_URL/api/v1/findings"
}

api_list() {
  curl -s -H "Authorization: Bearer $(get_token)" \
    "$API_URL/api/v1/findings?scanner=duplicate-test-scanner&limit=10"
}

# ---------------------------------------------------------------------------
# Payloads
# ---------------------------------------------------------------------------
PAYLOAD=$(cat <<EOF
{
  "tenant_id": "$TENANT",
  "scanner": "duplicate-test-scanner",
  "external_id": "DUP-001",
  "repository": "appsec-lab",
  "application": "api",
  "environment": "prod",
  "title": "Duplicate request test",
  "description": "Testing idempotency layer.",
  "severity": "high",
  "cvss_score": 7.5,
  "cwe": "CWE-89",
  "file_path": "src/main.go",
  "line_number": 42,
  "internet_exposed": true,
  "repository_critical": true
}
EOF
)

PAYLOAD_MISMATCH=$(cat <<EOF
{
  "tenant_id": "$TENANT",
  "scanner": "duplicate-test-scanner",
  "external_id": "DUP-001",
  "repository": "appsec-lab",
  "application": "api",
  "environment": "prod",
  "title": "Duplicate request test — CHANGED",
  "description": "Testing idempotency layer with different payload.",
  "severity": "critical",
  "cvss_score": 9.8,
  "cwe": "CWE-89",
  "file_path": "src/main.go",
  "line_number": 42,
  "internet_exposed": true,
  "repository_critical": true
}
EOF
)

# ---------------------------------------------------------------------------
# Test 1: First request → 202 Accepted
# ---------------------------------------------------------------------------
info "Test 1: first request with Idempotency-Key $IDEM_KEY"
RESPONSE=$(api_post "$PAYLOAD" "Idempotency-Key: $IDEM_KEY")
HTTP_CODE=$(echo "$RESPONSE" | tail -n1)
BODY=$(echo "$RESPONSE" | sed '$d')

if [[ "$HTTP_CODE" != "202" ]]; then
  fail "Expected HTTP 202, got $HTTP_CODE — body: $BODY"
fi
pass "First request returned 202 Accepted"

# Extract finding ID for later verification
FINDING_ID=$(echo "$BODY" | jq -r '.id // empty' 2>/dev/null || true)
if [[ -n "$FINDING_ID" ]]; then
  info "Created finding id=$FINDING_ID"
fi

# ---------------------------------------------------------------------------
# Test 2: Replay 4 more times → 200 OK each
# ---------------------------------------------------------------------------
info "Test 2: replay same payload 4 more times"
for i in {2..5}; do
  RESPONSE=$(api_post "$PAYLOAD" "Idempotency-Key: $IDEM_KEY")
  HTTP_CODE=$(echo "$RESPONSE" | tail -n1)
  if [[ "$HTTP_CODE" != "200" ]]; then
    fail "Replay $i expected HTTP 200, got $HTTP_CODE"
  fi
  pass "Replay $i returned 200 OK"
done

# ---------------------------------------------------------------------------
# Test 3: Same key, different payload → 409 Conflict
# ---------------------------------------------------------------------------
info "Test 3: same key with different payload → 409 Conflict"
RESPONSE=$(api_post "$PAYLOAD_MISMATCH" "Idempotency-Key: $IDEM_KEY")
HTTP_CODE=$(echo "$RESPONSE" | tail -n1)
if [[ "$HTTP_CODE" != "409" ]]; then
  fail "Expected HTTP 409, got $HTTP_CODE"
fi
pass "Payload mismatch returned 409 Conflict"

# ---------------------------------------------------------------------------
# Test 4: Verify only one document exists via API list
# ---------------------------------------------------------------------------
info "Test 4: verify only one finding exists for scanner=duplicate-test-scanner"
sleep 1
LIST_RESP=$(api_list)
COUNT=$(echo "$LIST_RESP" | jq '.count // 0')
if [[ "$COUNT" -ne 1 ]]; then
  fail "Expected 1 finding, found $COUNT"
fi
pass "Only 1 finding exists (idempotency worked end-to-end)"

# ---------------------------------------------------------------------------
# Summary
# ---------------------------------------------------------------------------
echo ""
echo "========================================"
echo -e "${GRN}Duplicate-request lab PASSED${NC}"
echo "========================================"
echo "Idempotency-Key: $IDEM_KEY"
echo "Finding ID:      ${FINDING_ID:-<not extracted>}"
echo "API URL:         $API_URL"
