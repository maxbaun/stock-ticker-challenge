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
