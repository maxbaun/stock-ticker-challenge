# stock-ticker-challenge

A Go web service that returns the last `NDAYS` closing prices of the stock `SYMBOL` and the average closing price over those days.

## Quick start

Get a free API key at https://www.alphavantage.co/support/#api-key.

### Docker

```bash
cp .env.example .env
```

Edit .env and add your ALPHA_VANTAGE_API_KEY value.

```bash
make dev
curl http://localhost:5000/stock-ticker
```

### Minikube

Set `ALPHA_VANTAGE_API_KEY` in `deployments/kubernetes/stock-ticker-challenge-api/secret.yaml`.

```bash
make deploy
minikube tunnel         # in a different terminal, with the Docker driver
curl -H 'Host: stock-ticker-challenge-api.local' http://127.0.0.1/stock-ticker
```

## Commands

| Command | Action |
|---|---|
| `make test` | Run the unit tests |
| `make dev` | Build the image and run it on ports 5000, 5001, and 5002 |
| `make deploy` | Build the image, load it into minikube, and apply the manifests |

## Configuration

| Variable | Required | Default | Description |
|---|---|---|---|
| `ALPHA_VANTAGE_API_KEY` | yes | | Alpha Vantage API key |
| `SYMBOL` | no | `MSFT` | Stock symbol |
| `NDAYS` | no | `7` | Number of trading days to return, from 1 to 100 |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn`, or `error` |
| `LOG_FORMAT` | no | `text` | `text` or `json` |
| `API_PORT` | no | `5000` | API port |
| `HEALTH_PORT` | no | `5001` | Health port |
| `METRICS_PORT` | no | `5002` | Metrics port |
| `ALPHA_VANTAGE_URL` | no | `https://www.alphavantage.co` | Alpha Vantage URL |
| `PRICE_REFRESH_INTERVAL` | no | `2h` | Time between background refreshes of the prices |
| `SHUTDOWN_DELAY` | no | `5s` | How long the service keeps serving after a shutdown signal |

## API

| Port | Path | Description |
|---|---|---|
| `5000` | `GET /stock-ticker` | Closing prices and their average |
| `5001` | `GET /livez`, `GET /readyz` | Liveness and readiness probes |
| `5002` | `GET /` | Prometheus metrics |

### GET /stock-ticker

```json
{
  "symbol": "MSFT",
  "as_of": "2026-12-09",
  "number_of_days": 7,
  "average_closing_price": 419.4214,
  "daily_closes": [
    {"date": "2026-12-09", "closing_price": 420.55},
    {"date": "2026-12-08", "closing_price": 418.1}
  ]
}
```

| Status | Condition |
|---|---|
| `200` | The prices are available |
| `404` | Alpha Vantage does not know the symbol |
| `503` | Alpha Vantage failed |

## How it works

```mermaid
flowchart TB
    Client -->|GET /stock-ticker| Service
    Service --> Cache{Prices in cache?}
    Cache -->|Yes| OK[200: closes and average]
    Cache -->|No| AV[Alpha Vantage]
    AV -->|Success| OK
    AV -->|Failure after 3 attempts| Unavailable[503]
    Refresher[Background refresh every 2h] --> AV
```

## Observability

Prometheus reads the metrics on port `5002`. The main metrics:

| Metric | Description |
|---|---|
| `http_server_requests_total` | API requests by route and status |
| `http_server_request_duration_seconds` | API request time |
| `upstream_request_attempts_total` | Calls to Alpha Vantage by status |
| `upstream_responses_total` | Alpha Vantage results: `succeeded`, `rejected`, `symbol_not_found`, or `not_valid` |
| `price_refreshes_total` | Background refreshes: `succeeded` or `failed` |
| `price_refresh_last_pass_timestamp_seconds` | Time of the last refresh |
| `stock_price_age_seconds` | Age of the newest close that the API returned |
| `cache_requests_total` | Cache reads: `hit`, `stale` or `miss` |
| `cache_refreshes_skipped_total` | Refreshes that did not call Alpha Vantage because the cache had prices from this interval |
| `health_check_healthy` | Result of each health check: `1` or `0` |

Recommended alerts:

| Alert | Condition |
|---|---|
| Server errors | `sum(rate(http_server_requests_total{status=~"5.."}[5m])) / sum(rate(http_server_requests_total[5m])) > 0.05` |
| Slow API | `histogram_quantile(0.99, sum by (le) (rate(http_server_request_duration_seconds_bucket[5m]))) > 2` |
| Health check fails | `health_check_healthy == 0` |
| Alpha Vantage rejects calls | `sum(rate(upstream_responses_total{result="rejected"}[5m])) > 0` |
| Daily quota almost used | `sum(increase(upstream_request_attempts_total[24h])) > 20` |
| Refresh stopped | `price_refresh_last_pass_timestamp_seconds > 0 and time() - price_refresh_last_pass_timestamp_seconds > 14400` |
| Prices are old | `max(stock_price_age_seconds) > 432000` |
| Handler panic | `increase(http_server_panics_total[5m]) > 0` |
