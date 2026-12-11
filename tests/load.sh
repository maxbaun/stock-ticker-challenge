#!/usr/bin/env bash
set -euo pipefail

docker run --rm \
  --network minikube \
  -e BASE_URL="http://$(minikube ip)" \
  -e HOST_HEADER=stock-ticker-challenge-api.local \
  -e RATE="${RATE:-1000}" \
  -e DURATION="${DURATION:-60s}" \
  -v "$(pwd)/tests/load:/scripts:ro" \
  grafana/k6 run /scripts/stock-ticker.js
