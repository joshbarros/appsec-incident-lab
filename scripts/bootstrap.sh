#!/usr/bin/env bash
# bootstrap.sh — prepare local environment before first `make up`.
set -euo pipefail

cd "$(dirname "$0")/.."

if [ ! -f .env ]; then
  echo "[bootstrap] Creating .env from .env.example"
  cp .env.example .env
else
  echo "[bootstrap] .env already exists, leaving untouched"
fi

chmod +x scripts/*.sh

echo "[bootstrap] Done. Next: make up"
