#!/usr/bin/env bash
set -euo pipefail

RATE="${RATE:-1000}"
DURATION="${DURATION:-60s}"

if [ -z "${BASE_URL:-}" ]; then
  BASE_URL="http://$(minikube ip)"
  HOST_HEADER="${HOST_HEADER-stock-ticker-challenge-api.local}"
  DOCKER_NETWORK=minikube
else
  BASE_URL="${BASE_URL/127.0.0.1/host.docker.internal}"
  BASE_URL="${BASE_URL/localhost/host.docker.internal}"
  HOST_HEADER="${HOST_HEADER-}"
  DOCKER_NETWORK=bridge
fi

docker run --rm \
  --network "$DOCKER_NETWORK" \
  --add-host=host.docker.internal:host-gateway \
  -e BASE_URL="$BASE_URL" \
  -e HOST_HEADER="$HOST_HEADER" \
  -e RATE="$RATE" \
  -e DURATION="$DURATION" \
  -v "$(pwd)/tests/load:/scripts:ro" \
  grafana/k6 run /scripts/stock-ticker.js
