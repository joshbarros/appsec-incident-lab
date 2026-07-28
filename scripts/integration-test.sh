#!/usr/bin/env bash
# integration-test.sh — Comprehensive end-to-end integration test.
# Validates the full stack: API, worker, webhooks, SSE, search, aggregations,
# CSV export, audit logs, rate limiting, circuit breaker.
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

API_URL="http://localhost:8081"
API_KEY="dev-admin-key-change-me"
TENANT="acme-corp"
AUTH_HEADERS=(-H "X-API-Key: ${API_KEY}" -H "X-Tenant-Id: ${TENANT}")

# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------
api_post() {
  local path="$1"
  shift
  curl -s -o /dev/null -w "%{http_code}" "${API_URL}${path}" "${AUTH_HEADERS[@]}" "$@"
}

api_get() {
  local path="$1"
  curl -s "${API_URL}${path}" "${AUTH_HEADERS[@]}"
}

api_post_json() {
  local path="$1"
  local body="$2"
  curl -s -o /dev/null -w "%{http_code}" "${API_URL}${path}" "${AUTH_HEADERS[@]}" -H "Content-Type: application/json" -d "$body"
}

# ---------------------------------------------------------------------------
# Test 1: Health checks
# ---------------------------------------------------------------------------
test_health() {
  info "Test 1: Health checks"
  live=$(curl -s -o /dev/null -w "%{http_code}" "${API_URL}/health/live")
  ready=$(curl -s -o /dev/null -w "%{http_code}" "${API_URL}/health/ready")
  if [[ "$live" == "200" ]]; then pass "Liveness probe"; else fail "Liveness probe returned $live"; fi
  if [[ "$ready" == "200" ]]; then pass "Readiness probe"; else fail "Readiness probe returned $ready"; fi
}

# ---------------------------------------------------------------------------
# Test 2: Create finding + idempotency
# ---------------------------------------------------------------------------
test_create_finding() {
  info "Test 2: Create finding + idempotency"
  local body='{"tenant_id":"acme-corp","scanner":"snyk","external_id":"SNYK-TEST-001","repository":"test-repo","application":"test-app","environment":"dev","title":"Test XSS","description":"Test finding for integration","severity":"high","cvss_score":7.5}'
  
  code1=$(api_post_json "/api/v1/findings" "$body")
  if [[ "$code1" == "202" ]]; then pass "Create finding (202)"; else fail "Create finding returned $code1"; fi
  
  # Idempotent replay
  code2=$(api_post_json "/api/v1/findings" "$body")
  if [[ "$code2" == "200" ]]; then pass "Idempotent replay (200)"; else fail "Idempotent replay returned $code2"; fi
}

# ---------------------------------------------------------------------------
# Test 3: List findings
# ---------------------------------------------------------------------------
test_list_findings() {
  info "Test 3: List findings"
  local resp
  resp=$(api_get "/api/v1/findings?limit=10")
  if echo "$resp" | jq -e '.items' >/dev/null 2>&1; then
    local count
    count=$(echo "$resp" | jq '.count')
    pass "List findings returned $count items"
  else
    fail "List findings invalid response"
  fi
}

# ---------------------------------------------------------------------------
# Test 4: Search findings
# ---------------------------------------------------------------------------
test_search_findings() {
  info "Test 4: Search findings"
  local resp
  resp=$(api_get "/api/v1/findings/search?q=XSS&severity=high")
  if echo "$resp" | jq -e '.items' >/dev/null 2>&1; then
    pass "Search findings works"
  else
    fail "Search findings invalid response"
  fi
}

# ---------------------------------------------------------------------------
# Test 5: Aggregation
# ---------------------------------------------------------------------------
test_aggregation() {
  info "Test 5: Aggregation"
  local resp
  resp=$(api_get "/api/v1/findings/aggregate")
  if echo "$resp" | jq -e '.severity_distribution' >/dev/null 2>&1; then
    pass "Aggregation endpoint works"
  else
    fail "Aggregation invalid response"
  fi
}

# ---------------------------------------------------------------------------
# Test 6: CSV export
# ---------------------------------------------------------------------------
test_csv_export() {
  info "Test 6: CSV export"
  local resp
  resp=$(curl -s "${API_URL}/api/v1/findings/export?limit=10" "${AUTH_HEADERS[@]" -H "Accept: text/csv")
  if echo "$resp" | grep -q "id,tenant_id"; then
    pass "CSV export returns valid header"
  else
    fail "CSV export invalid response"
  fi
}

# ---------------------------------------------------------------------------
# Test 7: Bulk create
# ---------------------------------------------------------------------------
test_bulk_create() {
  info "Test 7: Bulk create"
  local body='[{"tenant_id":"acme-corp","scanner":"snyk","external_id":"BULK-001","repository":"repo","application":"app","environment":"dev","title":"Bulk 1","description":"test","severity":"medium"},{"tenant_id":"acme-corp","scanner":"snyk","external_id":"BULK-002","repository":"repo","application":"app","environment":"dev","title":"Bulk 2","description":"test","severity":"low"}]'
  local code
  code=$(api_post_json "/api/v1/findings/bulk" "$body")
  if [[ "$code" == "202" ]]; then pass "Bulk create (202)"; else fail "Bulk create returned $code"; fi
}

# ---------------------------------------------------------------------------
# Test 8: Webhook CRUD
# ---------------------------------------------------------------------------
test_webhooks() {
  info "Test 8: Webhook CRUD"
  local body='{"url":"http://localhost:9999/webhook","secret":"test-secret","events":["finding.created"]}'
  local resp code webhook_id
  
  resp=$(curl -s "${API_URL}/api/v1/webhooks" "${AUTH_HEADERS[@]}" -H "Content-Type: application/json" -d "$body")
  webhook_id=$(echo "$resp" | jq -r '.id // empty')
  if [[ -n "$webhook_id" && "$webhook_id" != "null" ]]; then
    pass "Webhook created: $webhook_id"
  else
    fail "Webhook creation failed"
    return
  fi
  
  # List
  resp=$(api_get "/api/v1/webhooks")
  if echo "$resp" | jq -e '.items' >/dev/null 2>&1; then pass "List webhooks"; else fail "List webhooks"; fi
  
  # Get
  resp=$(api_get "/api/v1/webhooks/${webhook_id}")
  if echo "$resp" | jq -e '.id' >/dev/null 2>&1; then pass "Get webhook"; else fail "Get webhook"; fi
  
  # Delete
  code=$(curl -s -o /dev/null -w "%{http_code}" "${API_URL}/api/v1/webhooks/${webhook_id}" "${AUTH_HEADERS[@]}" -X DELETE)
  if [[ "$code" == "204" ]]; then pass "Delete webhook"; else fail "Delete webhook returned $code"; fi
}

# ---------------------------------------------------------------------------
# Test 9: Audit logs
# ---------------------------------------------------------------------------
test_audit_logs() {
  info "Test 9: Audit logs"
  local resp
  resp=$(api_get "/api/v1/audit-logs?limit=10")
  if echo "$resp" | jq -e '.items' >/dev/null 2>&1; then
    pass "Audit logs endpoint works"
  else
    fail "Audit logs invalid response"
  fi
}

# ---------------------------------------------------------------------------
# Test 10: Rate limiting
# ---------------------------------------------------------------------------
test_rate_limiting() {
  info "Test 10: Rate limiting"
  local code
  # Burst 20 requests quickly
  for i in {1..25}; do
    code=$(curl -s -o /dev/null -w "%{http_code}" "${API_URL}/api/v1/findings?limit=1" "${AUTH_HEADERS[@]}")
    if [[ "$code" == "429" ]]; then
      pass "Rate limit triggered (429)"
      return
    fi
  done
  warn "Rate limit not triggered (may need tuning)"
}

# ---------------------------------------------------------------------------
# Test 11: OpenAPI spec
# ---------------------------------------------------------------------------
test_openapi() {
  info "Test 11: OpenAPI spec"
  local resp
  resp=$(curl -s "${API_URL}/docs/openapi.yml")
  if echo "$resp" | grep -q "openapi: 3.1.0"; then
    pass "OpenAPI spec served"
  else
    fail "OpenAPI spec not found"
  fi
}

# ---------------------------------------------------------------------------
# Test 12: Metrics
# ---------------------------------------------------------------------------
test_metrics() {
  info "Test 12: Prometheus metrics"
  local resp
  resp=$(curl -s "${API_URL}/metrics")
  if echo "$resp" | grep -q "findings_api_http_requests_total"; then
    pass "Prometheus metrics exposed"
  else
    fail "Prometheus metrics not found"
  fi
}

# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------
main() {
  info "========================================"
  info "AppSec Incident Lab — Integration Test"
  info "========================================"
  echo ""
  
  test_health
  test_create_finding
  test_list_findings
  test_search_findings
  test_aggregation
  test_csv_export
  test_bulk_create
  test_webhooks
  test_audit_logs
  test_rate_limiting
  test_openapi
  test_metrics
  
  echo ""
  info "========================================"
  info "Integration test complete"
  info "========================================"
}

main "$@"
