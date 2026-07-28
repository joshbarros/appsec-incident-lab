#!/usr/bin/env bash
# wait-for-services.sh — poll service health endpoints until they pass.
# Usage: scripts/wait-for-services.sh [scope]
#   scope = full (default) | infra | nginx
set -eo pipefail

SCOPE="${1:-full}"
TIMEOUT_SECONDS="${TIMEOUT_SECONDS:-180}"
SLEEP_SECONDS=2
elapsed=0

# Source .env for secret interpolation (used by `infra` checks).
# Done up front so variable expansion in the ENDPOINTS arrays can succeed.
if [ -f .env ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env
  set +a
fi

declare -A ENDPOINTS

case "$SCOPE" in
  infra)
    ENDPOINTS=(
      ["mongodb"]="docker compose exec -T mongodb mongosh --quiet --eval 'db.adminCommand({ping:1}).ok'"
      ["redis"]="docker compose exec -T redis redis-cli -a '${REDIS_PASSWORD}' ping"
      ["rabbitmq"]="curl -fsS http://localhost:15673/api/healthchecks/node -u ${RABBITMQ_DEFAULT_USER}:${RABBITMQ_DEFAULT_PASS}"
      ["prometheus"]="curl -fsS http://localhost:9091/-/ready"
      ["grafana"]="curl -fsS http://localhost:3001/api/health"
      ["tempo"]="curl -fsS http://localhost:3200/ready"
      ["otel-collector"]="curl -fsS http://localhost:8889/metrics"
    )
    ;;
  nginx)
    ENDPOINTS=(
      ["nginx"]="curl -fsS http://localhost:8088/healthz"
    )
    ;;
  full|*)
    ENDPOINTS=(
      ["nginx"]="curl -fsS http://localhost:8088/healthz"
      ["api"]="curl -fsS http://localhost:8088/api/health/live"
      ["dashboard"]="curl -fsS http://localhost:8088/"
    )
    ;;
esac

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
