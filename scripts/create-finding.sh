#!/usr/bin/env bash
# create-finding.sh — Helper to POST a single finding via the API.
# Uses JWT auth by default; falls back to X-API-Key if JWT_SECRET is unset.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
LAB_ROOT="$(dirname "$SCRIPT_DIR")"

# ---------------------------------------------------------------------------
# Config
# ---------------------------------------------------------------------------
API_URL="${API_URL:-http://localhost:8081}"
API_KEY="${API_KEY:-dev-admin-key-change-me}"
JWT_SECRET="${JWT_SECRET:-dev-only-do-not-use-in-prod-9f3c2b8a}"
JWT_ISSUER="${JWT_ISSUER:-appsec-incident-lab}"
TENANT="${TENANT:-acme-corp}"

# Optional overrides
SCANNER="${SCANNER:-manual-demo}"
EXTERNAL_ID="${EXTERNAL_ID:-$(date +%s)}"
SEVERITY="${SEVERITY:-high}"
CVSS="${CVSS:-7.5}"
TITLE="${TITLE:-Demo finding from CLI}"
DESCRIPTION="${DESCRIPTION:-Created via create-finding.sh helper script.}"

# ---------------------------------------------------------------------------
# Mint JWT
# ---------------------------------------------------------------------------
TOKEN=""
if [[ -n "${JWT_SECRET:-}" ]]; then
  TOKEN=$(cd "$LAB_ROOT/apps/findings-api" && JWT_SECRET="$JWT_SECRET" JWT_ISSUER="$JWT_ISSUER" \
    go run ./cmd/mint-jwt/main.go --tenant "$TENANT" --ttl 1h)
fi

# ---------------------------------------------------------------------------
# Build payload
# ---------------------------------------------------------------------------
PAYLOAD=$(cat <<EOF
{
  "tenant_id": "$TENANT",
  "scanner": "$SCANNER",
  "external_id": "$EXTERNAL_ID",
  "repository": "appsec-lab",
  "application": "api",
  "environment": "prod",
  "title": "$TITLE",
  "description": "$DESCRIPTION",
  "severity": "$SEVERITY",
  "cvss_score": $CVSS,
  "cwe": "CWE-89",
  "file_path": "src/main.go",
  "line_number": 42,
  "internet_exposed": true,
  "repository_critical": true
}
EOF
)

# ---------------------------------------------------------------------------
# POST
# ---------------------------------------------------------------------------
if [[ -n "$TOKEN" ]]; then
  curl -s -w "\nHTTP %{http_code}\n" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $TOKEN" \
    -d "$PAYLOAD" \
    "$API_URL/api/v1/findings" | jq .
else
  curl -s -w "\nHTTP %{http_code}\n" \
    -H "Content-Type: application/json" \
    -H "X-API-Key: $API_KEY" \
    -H "X-Tenant-Id: $TENANT" \
    -d "$PAYLOAD" \
    "$API_URL/api/v1/findings" | jq .
fi
