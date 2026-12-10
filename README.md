# stock-ticker-challenge

[[_TOC_]]

Go HTTP service. It runs in Kubernetes.

## How to run

### Local development

Docker Compose is necessary.

```bash
cp .env.example .env 
make dev  
```

The API is on `http://localhost:5000`. A change to a `.go` file restarts it.

```bash
curl http://localhost:5000/
```

To run without Docker, use Go 1.27.5:

```bash
set -a; . ./.env; set +a
go run ./cmd/stock-ticker-challenge-api
```

### Minikube

```bash
make deploy
```

The API is on `http://stock-ticker-challenge-api.local/`.

With the Docker driver, the minikube IP is not reachable from the host. Run
the tunnel in a different terminal. It asks for the sudo password.

```bash
minikube tunnel
```

```bash
curl -H 'Host: stock-ticker-challenge-api.local' http://127.0.0.1/
```

`make deploy` uses `APP=stock-ticker-challenge-api`. To deploy a different
application, set `APP`, for example `make deploy APP=<app>`.

## Architecture

```mermaid
sequenceDiagram
    participant Client
    participant API as stock-ticker-challenge-api

    Client->>API: GET /
    API-->>Client: 200 stock-ticker-challenge-api
```

## Layout

| Path | Contents |
|---|---|
| `cmd/<app>/` | Entry point and routes of one application |
| `build/package/<app>/` | Dockerfile and live reload settings of one application |
| `deployments/kubernetes/<app>/` | Kubernetes manifests of one application |
| `internal/` | Packages that all applications use |

The only application is `stock-ticker-challenge-api`. To add an application,
for example a worker, add a folder with its name at each of the three `<app>`
paths.

## Ports

| Port | Purpose |
|---|---|
| `5000` | API |
| `5001` | Probes: `/livez`, `/readyz` |
| `5002` | Prometheus metrics: `/` |

## API

### GET /

Returns the name of the service.

**Responses:**
- `200`: The value of `SERVICE_NAME`, for example `stock-ticker-challenge-api`.

### Symbol format

A symbol is 1 to 10 letters or digits, with up to 2 suffixes. Each suffix is
1 to 5 letters or digits, after a dot or a hyphen.

| Example | Type |
|---|---|
| `MSFT` | US stock |
| `BRK.B`, `BRK-B` | share class |
| `TSCO.LON`, `600104.SHH` | stock on an exchange outside the US |
| `ABR-P-D`, `MIMO-WS-A` | preferred share, warrant |

Find a symbol with the Alpha Vantage
[Search endpoint](https://www.alphavantage.co/documentation/#symbolsearch).

## Configuration

All settings come from environment variables. Durations use Go syntax, for
example `500ms`, `5s` or `1m`.

| Variable | Default | Description |
|---|---|---|
| `SERVICE_NAME` | `stock-ticker-challenge-api` | Name that `GET /` returns. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `LOG_FORMAT` | `text` | `text` or `json`. Use `json` in Kubernetes. |
| `API_PORT` | `5000` | Port of the API. |
| `HEALTH_PORT` | `5001` | Port of the probes. |
| `METRICS_PORT` | `5002` | Port of the metrics. |
| `ENDPOINT_REMOVAL_DELAY` | `5s` | Time to serve after SIGTERM. During this time, `/readyz` returns 503. |
| `REQUEST_COMPLETION_TIMEOUT` | `15s` | Time for open requests to complete after the listeners close. |
| `HEALTH_CHECK_TIMEOUT` | `1s` | Time limit for all checks of one probe. |
| `HTTP_SERVER_READ_HEADER_TIMEOUT` | `5s` | Time to read the request headers. |
| `HTTP_SERVER_READ_TIMEOUT` | `10s` | Time to read the full request. |
| `HTTP_SERVER_WRITE_TIMEOUT` | `15s` | Time from the request headers to the end of the response. |
| `HTTP_SERVER_IDLE_TIMEOUT` | `120s` | Time that an idle keep-alive connection stays open. |
| `HTTP_SERVER_MAXIMUM_BODY_BYTES` | `1048576` | Largest request body, in bytes. |

`REQUEST_COMPLETION_TIMEOUT` must not be less than `HTTP_SERVER_WRITE_TIMEOUT`.
`terminationGracePeriodSeconds` must be more than `ENDPOINT_REMOVAL_DELAY` +
`REQUEST_COMPLETION_TIMEOUT`.

## Tests

```bash
make test              # go vet and go test -race
```

## Metrics

Prometheus reads the metrics on port `5002` at `/`.

| Metric | Type | Labels | Description |
|---|---|---|---|
| `http_server_requests_total` | counter | `method`, `route`, `status` | API requests. |
| `http_server_request_duration_seconds` | histogram | `method`, `route` | API request time. |
| `http_server_panics_total` | counter | `route` | Handler panics. |
| `health_check_healthy` | gauge | `check` | Health check result: `1` or `0`. |
| `health_check_duration_seconds` | histogram | `check` | Health check time. |
| `upstream_requests_total` | counter | `upstream`, `result` | Upstream requests, after retries. |
| `upstream_request_duration_seconds` | histogram | `upstream` | Upstream request time, with retries. |
| `upstream_request_attempts_per_request` | histogram | `upstream` | Attempts per upstream request. |
| `upstream_request_attempts_total` | counter | `upstream`, `status` | Upstream attempts. |
| `upstream_request_attempt_duration_seconds` | histogram | `upstream` | Upstream attempt time. |
| `upstream_rate_limit_wait_seconds` | histogram | `upstream` | Time an attempt waits for the rate limit. |
| `upstream_responses_total` | counter | `upstream`, `result` | 200 responses, by the result in the body: `succeeded`, `rejected`, `symbol_not_found` or `not_valid`. |
| `cache_requests_total` | counter | `cache`, `result` | Cache reads. |
| `cache_loads_total` | counter | `cache`, `result` | Cache loads. |
| `cache_load_duration_seconds` | histogram | `cache` | Cache load time. |
| `cache_evictions_total` | counter | `cache` | Cache evictions. |
| `cache_entries` | gauge | `cache` | Cache keys. |
| `cache_store_errors_total` | counter | `cache`, `operation`, `reason` | Failed cache store reads and writes. `reason` is `timeout` or `error`. |

### Alerting

Recommended Alertmanager alerts:

| Alert | Condition | Meaning |
|---|---|---|
| Handler panic | `increase(http_server_panics_total[5m]) > 0` | A handler panicked. |
| Server errors | `sum(rate(http_server_requests_total{status=~"5.."}[5m])) / sum(rate(http_server_requests_total[5m])) > 0.05` for 10m | More than 5% of requests fail. |
| Slow API | `histogram_quantile(0.99, sum by (le, route) (rate(http_server_request_duration_seconds_bucket[5m]))) > 2` for 10m | p99 request time is more than 2s. |
| Unhealthy check | `health_check_healthy == 0` for 5m | A health check fails. |
| Upstream failures | `sum by (upstream) (rate(upstream_requests_total{result="failed"}[5m])) > 0` for 10m | Upstream requests fail after retries. |
| Upstream rate limit | `sum by (upstream) (rate(upstream_request_attempts_total{status="429"}[15m])) > 0` | The upstream returns 429. |
| Upstream rejects requests | `sum by (upstream) (rate(upstream_responses_total{result="rejected"}[5m])) > 0` for 5m | The API key is not valid, or the quota is used up. |
| Upstream quota almost used | `sum by (upstream) (increase(upstream_request_attempts_total{upstream="alpha-vantage"}[24h])) > 20` for 5m | More than 80% of the daily quota is used. 25 is the free quota. Change 20 to 80% of the quota of your key. |
| Cache load failures | `sum by (cache) (rate(cache_loads_total{result="failure"}[10m])) > 0` for 15m | Cache loads fail. |
| Cache store errors | `sum by (cache, operation, reason) (rate(cache_store_errors_total[5m])) > 0` for 10m | The cache store is slow or fails. |
| Low cache hit ratio | `sum(rate(cache_requests_total{result="hit"}[1h])) / sum(rate(cache_requests_total[1h])) < 0.5` | Fewer than 50% of cache reads are hits. |
