#!/usr/bin/env bash
# poison-message.sh — Publish a malformed message and verify it lands in DLQ
# after the configured retry exhaustion. Uses RabbitMQ Management HTTP API.
set -euo pipefail

# ---------------------------------------------------------------------------
# Config
# ---------------------------------------------------------------------------
RABBIT_MGMT_URL="${RABBIT_MGMT_URL:-http://localhost:15673}"
RABBIT_USER="${RABBIT_USER:-appsec}"
RABBIT_PASS="${RABBIT_PASS:-appsec_dev_only}"
EXCHANGE="${EXCHANGE:-appsec.findings}"
QUEUE_MAIN="${QUEUE_MAIN:-findings.enrichment.v1}"
QUEUE_DLQ="${QUEUE_DLQ:-findings.enrichment.dlq.v1}"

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
rabbit_api() {
  local path="$1"
  shift
  curl -s -u "$RABBIT_USER:$RABBIT_PASS" \
    -H "Content-Type: application/json" \
    "$RABBIT_MGMT_URL/api$path" "$@"
}

queue_messages() {
  local q="$1"
  rabbit_api "/queues/%2f/$q" | jq -r '.messages // 0'
}

# ---------------------------------------------------------------------------
# Step 1: Record baseline DLQ depth
# ---------------------------------------------------------------------------
info "Checking RabbitMQ management API..."
if ! rabbit_api "/overview" > /dev/null 2>&1; then
  fail "Cannot reach RabbitMQ management API at $RABBIT_MGMT_URL"
fi
pass "RabbitMQ management API is reachable"

BASELINE_DLQ=$(queue_messages "$QUEUE_DLQ")
info "Baseline DLQ messages: $BASELINE_DLQ"

# ---------------------------------------------------------------------------
# Step 2: Publish a poison (malformed) message
# ---------------------------------------------------------------------------
info "Publishing poison message to exchange=$EXCHANGE routing_key=$QUEUE_MAIN"
POISON_PAYLOAD='{"event": "finding.created.v1", "schemaVersion": 1, "finding": "this is not a valid finding object"}'

rabbit_api "/exchanges/%2f/$EXCHANGE/publish" -X POST -d "$(cat <<EOF
{
  "routing_key": "$QUEUE_MAIN",
  "payload": $(echo "$POISON_PAYLOAD" | jq -R -s .),
  "payload_encoding": "string",
  "properties": {
    "content_type": "application/json",
    "headers": {"x-correlation-id": "poison-$(date +%s)"}
  }
}
EOF
)" > /dev/null

pass "Poison message published"

# ---------------------------------------------------------------------------
# Step 3: Wait for retry exhaustion (3 retries with TTL 5s, 25s, 125s)
# We poll the DLQ for up to 180 seconds.
# ---------------------------------------------------------------------------
info "Waiting for poison message to reach DLQ (max 180s)..."
FOUND=0
for i in $(seq 1 36); do
  CURRENT_DLQ=$(queue_messages "$QUEUE_DLQ")
  if [[ "$CURRENT_DLQ" -gt "$BASELINE_DLQ" ]]; then
    FOUND=1
    break
  fi
  sleep 5
done

if [[ "$FOUND" -eq 0 ]]; then
  fail "DLQ message count did not increase after 180s"
fi

pass "Poison message reached DLQ (count went from $BASELINE_DLQ to $CURRENT_DLQ)"

# ---------------------------------------------------------------------------
# Step 4: Verify main queue is not clogged
# ---------------------------------------------------------------------------
MAIN_MESSAGES=$(queue_messages "$QUEUE_MAIN")
info "Main queue messages after exhaustion: $MAIN_MESSAGES"
if [[ "$MAIN_MESSAGES" -gt 10 ]]; then
  fail "Main queue has $MAIN_MESSAGES messages — possible clog"
fi
pass "Main queue is not clogged"

# ---------------------------------------------------------------------------
# Summary
# ---------------------------------------------------------------------------
echo ""
echo "========================================"
echo -e "${GRN}Poison-message lab PASSED${NC}"
echo "========================================"
echo "Exchange:        $EXCHANGE"
echo "Main queue:      $QUEUE_MAIN"
echo "DLQ:             $QUEUE_DLQ"
echo "DLQ baseline:    $BASELINE_DLQ"
echo "DLQ final:       $CURRENT_DLQ"
