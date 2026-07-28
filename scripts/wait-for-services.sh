#!/usr/bin/env bash
# wait-for-services.sh — poll service health endpoints until they pass.
# Usage: scripts/wait-for-services.sh [scope]
#   scope = full (default) | infra
set -euo pipefail

SCOPE="${1:-full}"
TIMEOUT_SECONDS="${TIMEOUT_SECONDS:-120}"
SLEEP_SECONDS=2
elapsed=0

declare -A ENDPOINTS

if [ "$SCOPE" = "infra" ]; then
  ENDPOINTS=(
    ["mongodb"]="docker compose exec -T mongodb mongosh --quiet --eval 'db.runCommand({ping:1}).ok'"
    ["redis"]="docker compose exec -T redis redis-cli ping"
    ["rabbitmq"]="curl -fsS http://localhost:15673/api/healthchecks/node -u appsec:appsec_dev_only"
    ["prometheus"]="curl -fsS http://localhost:9091/-/ready"
    ["grafana"]="curl -fsS http://localhost:3001/api/health"
    ["tempo"]="curl -fsS http://localhost:3200/ready"
    ["otel-collector"]="curl -fsS http://localhost:8889/status"
  )
else
  # Will be expanded in later phases.
  ENDPOINTS=(
    ["nginx"]="curl -fsS http://localhost:8088/health/live"
  )
fi

echo "[wait-for-services] scope=$SCOPE timeout=${TIMEOUT_SECONDS}s"

while [ "$elapsed" -lt "$TIMEOUT_SECONDS" ]; do
  all_ok=1
  for name in "${!ENDPOINTS[@]}"; do
    cmd="${ENDPOINTS[$name]}"
    if ! eval "$cmd" >/dev/null 2>&1; then
      echo "  - $name not ready yet"
      all_ok=0
    fi
  done
  if [ "$all_ok" = "1" ]; then
    echo "[wait-for-services] all services healthy in ${elapsed}s"
    exit 0
  fi
  sleep "$SLEEP_SECONDS"
  elapsed=$((elapsed + SLEEP_SECONDS))
done

echo "[wait-for-services] timeout after ${TIMEOUT_SECONDS}s" >&2
exit 1
