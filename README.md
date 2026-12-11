# stock-ticker-challenge

[[_TOC_]]

Go HTTP service. It runs in Kubernetes.

## How to run

### Local development

Docker is necessary.

The service needs an Alpha Vantage API key. Get a free key at
https://www.alphavantage.co/support/#api-key.

```bash
cp .env.example .env     # then set ALPHA_VANTAGE_API_KEY in .env
make dev
```

`make dev` builds the image and runs it. It is the same image that
`make deploy` and CI use.

The API is on `http://localhost:5000`. After a code change, run `make dev`
again. Ctrl+C stops the container at once, because `.env.example` sets
`ENDPOINT_REMOVAL_DELAY=0s`.

```bash
curl http://localhost:5000/stock-ticker
```

To run without Docker, use Go 1.27.5:

```bash
set -a; . ./.env; set +a
go run ./cmd/stock-ticker-challenge-api
```

### Minikube

Set `ALPHA_VANTAGE_API_KEY` in
`deployments/kubernetes/stock-ticker-challenge-api/secret.yaml`, then:

```bash
make deploy
```

Without a key, the pod does not start, and its log says
`ALPHA_VANTAGE_API_KEY is not set in the environment`.

The API is on `http://stock-ticker-challenge-api.local/`.

With the Docker driver, the minikube IP is not reachable from the host. Run
the tunnel in a different terminal. It asks for the sudo password.

```bash
minikube tunnel
```

```bash
curl -H 'Host: stock-ticker-challenge-api.local' http://127.0.0.1/stock-ticker
```

`make deploy` uses `APP=stock-ticker-challenge-api`. To deploy a different
application, set `APP`, for example `make deploy APP=<app>`.

## Architecture

```mermaid
sequenceDiagram
    participant Client
    participant Handler as stockticker handler
    participant Service as stockticker service
    participant Cache as cache
    participant Client2 as alphavantage client
    participant Retry as retries and rate limit
    participant AV as Alpha Vantage

    Client->>Handler: GET /stock-ticker
    Handler->>Service: Summary(SYMBOL, NDAYS)
    Service->>Cache: daily closes of SYMBOL
    alt cache hit
        Cache-->>Service: closes
    else cache miss
        Cache->>Client2: load SYMBOL
        Client2->>Retry: GET /query?function=TIME_SERIES_DAILY
        Retry->>AV: up to 3 attempts, 1 each second
        AV-->>Retry: 100 days
        Retry-->>Client2: response
        Client2-->>Cache: closes
    end
    Service-->>Handler: newest NDAYS closes and their average
    Handler-->>Client: 200 JSON
```

| Package | Job |
|---|---|
| `stockticker` | Product rules: the symbol, the number of days, the newest closes, the average, the HTTP handler, and the background refresher. |
| `alphavantage` | The Alpha Vantage API: the request, the JSON, and errors in a 200 body. A rate limit in a 200 body becomes a 429, so it is retried. |
| `cache` | Read-through cache. One load for each key when many requests miss at the same time. |
| `httpretry`, `httplimit` | Retries with backoff, and a rate limit that waits before each attempt. |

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

### GET /stock-ticker

Returns up to the last `NDAYS` trading days of closing prices of `SYMBOL`,
newest first, and their average.

```json
{
  "results": [
    {
      "symbol": "MSFT",
      "as_of": "2026-12-09",
      "number_of_days": 7,
      "average_closing_price": 419.4214,
      "daily_closes": [
        {"date": "2026-12-09", "closing_price": 420.55},
        {"date": "2026-12-08", "closing_price": 418.1},
        {"date": "2026-12-05", "closing_price": 421.3},
        {"date": "2026-12-04", "closing_price": 419.75},
        {"date": "2026-12-03", "closing_price": 422},
        {"date": "2026-12-02", "closing_price": 417.85},
        {"date": "2026-12-01", "closing_price": 416.4}
      ]
    }
  ]
}
```

| Field | Description |
|---|---|
| `as_of` | Date of the newest close. |
| `number_of_days` | Number of items in `daily_closes`. It is less than `NDAYS` when the symbol has fewer trading days. |
| `average_closing_price` | Average of `daily_closes`, rounded to 4 decimal places. |

**Responses:**

| Status | Body | `Cache-Control` |
|---|---|---|
| `200` | The JSON above. | `public, max-age=60`, from `RESPONSE_MAX_AGE` |
| `404` | `the symbol does not exist` | `no-store` |
| `503` | `the stock prices are not available`. Alpha Vantage failed, timed out or rejected the request. | `no-store` |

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

| Variable | Required | Default | Description |
|---|---|---|---|
| `SERVICE_NAME` | no | `stock-ticker-challenge-api` | Name that `GET /` returns. |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn` or `error`. |
| `LOG_FORMAT` | no | `text` | `text` or `json`. Use `json` in Kubernetes. |
| `API_PORT` | no | `5000` | Port of the API. |
| `HEALTH_PORT` | no | `5001` | Port of the probes. |
| `METRICS_PORT` | no | `5002` | Port of the metrics. |
| `ENDPOINT_REMOVAL_DELAY` | no | `5s` | Time to serve after SIGTERM. During this time, `/readyz` returns 503. |
| `REQUEST_COMPLETION_TIMEOUT` | no | `15s` | Time for open requests to complete after the listeners close. |
| `HEALTH_CHECK_TIMEOUT` | no | `1s` | Time limit for all checks of one probe. |
| `HTTP_SERVER_READ_HEADER_TIMEOUT` | no | `5s` | Time to read the request headers. |
| `HTTP_SERVER_READ_TIMEOUT` | no | `10s` | Time to read the full request. |
| `HTTP_SERVER_WRITE_TIMEOUT` | no | `15s` | Time from the request headers to the end of the response. |
| `HTTP_SERVER_IDLE_TIMEOUT` | no | `120s` | Time that an idle keep-alive connection stays open. |
| `HTTP_SERVER_MAXIMUM_BODY_BYTES` | no | `1048576` | Largest request body, in bytes. |
| `SYMBOL` | yes | none | Stock symbol that `GET /stock-ticker` returns, for example `MSFT`. See [Symbol format](#symbol-format). |
| `NDAYS` | yes | none | Number of trading days to return: 1 to 100. |
| `RESPONSE_MAX_AGE` | no | `60s` | `max-age` of `Cache-Control` on a `200`. |
| `ALPHA_VANTAGE_API_KEY` | yes | none | Alpha Vantage API key. |
| `ALPHA_VANTAGE_BASE_URL` | no | `https://www.alphavantage.co` | Alpha Vantage URL. Change it only for a test server. |
| `ALPHA_VANTAGE_RETRY_MAXIMUM_ATTEMPTS` | no | `3` | Attempts for one request, including the first. |
| `ALPHA_VANTAGE_RETRY_ATTEMPT_TIMEOUT` | no | `3s` | Time limit of one attempt. |
| `ALPHA_VANTAGE_RETRY_INITIAL_BACKOFF` | no | `200ms` | Wait before the first retry. |
| `ALPHA_VANTAGE_RETRY_MAXIMUM_BACKOFF` | no | `2s` | Longest wait between attempts. |
| `ALPHA_VANTAGE_RETRY_JITTER` | no | `0.2` | Fraction, from 0 up to but not including 1, by which a wait is made shorter at random. |
| `ALPHA_VANTAGE_RETRY_MAXIMUM_DRAINED_BODY_BYTES` | no | `65536` | Largest body that is read to its end before a retry, so the connection can be used again. |
| `ALPHA_VANTAGE_RATE_LIMIT_REQUESTS_PER_SECOND` | no | `1` | Attempts to Alpha Vantage each second. The free key allows 1. |
| `ALPHA_VANTAGE_RATE_LIMIT_BURST` | no | `1` | Attempts that can go at once, with no wait. |
| `ALPHA_VANTAGE_CACHE_ENABLED` | no | `true` | `false` turns off the cache. Then each request calls Alpha Vantage and uses the quota. |
| `ALPHA_VANTAGE_CACHE_TIME_TO_LIVE` | no | `1h` | Time that a symbol stays in the cache. |
| `ALPHA_VANTAGE_CACHE_REFRESH_INTERVAL` | no | none, no refresh | Time between background refreshes of `SYMBOL`. Must be less than `ALPHA_VANTAGE_CACHE_TIME_TO_LIVE`, and needs `ALPHA_VANTAGE_CACHE_ENABLED=true`. When set, `/readyz` fails until a refresh loads the prices, and `/livez` fails when no refresh ended for 2 intervals. A failed first refresh is retried after 5s, then 10s, 20s and so on, up to 5 minutes, until the prices load. |
| `ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT` | no | `12s` | Time limit of one load from Alpha Vantage, with all retries and waits. |
| `ALPHA_VANTAGE_CACHE_STORE_TIMEOUT` | no | `1s` | Time limit of one read or write of the cache store. |
| `ALPHA_VANTAGE_CACHE_MAXIMUM_ENTRIES` | no | `1000` | Largest number of symbols in the cache. When it is full, a random symbol is removed. |

The timeouts must fit inside each other. The service does not start, and
names each problem, when:

- `ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT` is not more than the worst case of the
  retries: `ALPHA_VANTAGE_RETRY_MAXIMUM_ATTEMPTS` ×
  `ALPHA_VANTAGE_RETRY_ATTEMPT_TIMEOUT`, plus each backoff (9.6s with the
  defaults).
- `HTTP_SERVER_WRITE_TIMEOUT` is not more than
  `ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT`.
- `REQUEST_COMPLETION_TIMEOUT` is less than `HTTP_SERVER_WRITE_TIMEOUT`.

`terminationGracePeriodSeconds` is in the manifest, so the service cannot
check it. It must be more than `ENDPOINT_REMOVAL_DELAY` +
`REQUEST_COMPLETION_TIMEOUT`.

## Tests

```bash
make test              # go vet and go test -race
```

## Load test

The load test sends 1000 requests each second to `GET /stock-ticker` for 60
seconds, through the ingress of minikube. It uses
[k6](https://grafana.com/docs/k6/) in Docker. It fails when more than 1% of
requests fail, or when p99 is more than 100ms.

```bash
make deploy
./tests/load.sh
```

`RATE` and `DURATION` change the rate and the time, for example
`DURATION=90s ./tests/load.sh`.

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
| `stock_price_age_seconds` | gauge | `symbol` | Time since the newest close in the last `200` of each symbol. |
| `upstream_responses_total` | counter | `upstream`, `result` | 200 responses, by the result in the body: `succeeded`, `rejected`, `symbol_not_found` or `not_valid`. |
| `cache_requests_total` | counter | `cache`, `result` | Cache reads. |
| `cache_loads_total` | counter | `cache`, `result` | Cache loads. |
| `cache_load_duration_seconds` | histogram | `cache` | Cache load time. |
| `cache_evictions_total` | counter | `cache` | Cache evictions. |
| `cache_entries` | gauge | `cache` | Cache keys. |
| `cache_store_errors_total` | counter | `cache`, `operation`, `reason` | Failed cache store reads and writes. `reason` is `timeout` or `error`. |
| `price_refreshes_total` | counter | `result` | Background refreshes of one symbol: `succeeded` or `failed`. |
| `price_refresh_last_pass_timestamp_seconds` | gauge | none | Unix time when the last refresh of all symbols ended. `0` until the first refresh ends. |

### Alerting

Recommended Alertmanager alerts:

| Alert | Condition | Meaning |
|---|---|---|
| Handler panic | `increase(http_server_panics_total[5m]) > 0` | A handler panicked. |
| Server errors | `sum(rate(http_server_requests_total{status=~"5.."}[5m])) / sum(rate(http_server_requests_total[5m])) > 0.05` for 10m | More than 5% of requests fail. |
| Slow API | `histogram_quantile(0.99, sum by (le, route) (rate(http_server_request_duration_seconds_bucket[5m]))) > 2` for 10m | p99 request time is more than 2s. |
| Unhealthy check | `health_check_healthy == 0` for 5m | A health check fails. |
| Upstream failures | `sum by (upstream) (rate(upstream_requests_total{result="failed"}[5m])) > 0` for 10m | Upstream requests fail after retries. |
| Upstream rate limit | `sum by (upstream) (rate(upstream_request_attempts_total{status="429"}[15m])) > 0` | The upstream returns 429, or Alpha Vantage sends its rate-limit message in a 200 body. Each one is retried. |
| Upstream rejects requests | `sum by (upstream) (rate(upstream_responses_total{result="rejected"}[5m])) > 0` for 5m | A request is rejected after all retries: the daily quota is used up, the API key is not valid, or the endpoint needs a premium key. The log has the text of Alpha Vantage. |
| Upstream quota almost used | `sum by (upstream) (increase(upstream_request_attempts_total{upstream="alpha-vantage"}[24h])) > 20` for 5m | More than 80% of the daily quota is used. 25 is the free quota. Change 20 to 80% of the quota of your key. |
| Stock prices are old | `max by (symbol) (stock_price_age_seconds) > 432000` for 1h | The newest close is more than 5 days old. A weekend and a holiday give at most 4 days. |
| Cache load failures | `sum by (cache) (rate(cache_loads_total{result="failure"}[10m])) > 0` for 15m | Cache loads fail. |
| Cache store errors | `sum by (cache, operation, reason) (rate(cache_store_errors_total[5m])) > 0` for 10m | The cache store is slow or fails. |
| Price refresh stopped | `price_refresh_last_pass_timestamp_seconds > 0 and time() - price_refresh_last_pass_timestamp_seconds > 14400` for 5m | No refresh ended for 2 intervals. `14400` is 2 × `2h`; change it to 2 × `ALPHA_VANTAGE_CACHE_REFRESH_INTERVAL` in seconds. |
| Low cache hit ratio | `sum(rate(cache_requests_total{result="hit"}[1h])) / sum(rate(cache_requests_total[1h])) < 0.5` | Fewer than 50% of cache reads are hits. |
