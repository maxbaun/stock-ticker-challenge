# Runbook

## No prices: Alpha Vantage fails and the cache is empty

This is a state where the service cannot answer.\

### Signs

- `kubectl get pods -l app.kubernetes.io/name=stock-ticker-challenge-api` shows the pod `0/1` ready or in `CrashLoopBackOff`.
- The ingress returns 503 for `/stock-ticker`.
- Alerts: "Health check fails"

### Find the cause

1. Read the logs:

   ```bash
   kubectl logs deploy/stock-ticker-challenge-api
   ```

   | Log line | Cause |
   |---|---|
   | `load config: ALPHA_VANTAGE_API_KEY is not set in the environment` | The Secret has no key. |
   | `refresh failed` with `rate limited: We have detected your API key` | The daily quota is used up. |
   | `refresh failed` with `rate limited: ... spreading out your free API requests` | Too many calls in one second, for example two pods at start. |
   | `refresh failed` with `Alpha Vantage rejected the request: ...` and other text | The key is not valid or the endpoint needs a premium key. |
   | `refresh failed` with `send request to Alpha Vantage` or `Alpha Vantage returned status` | Alpha Vantage or the network is down. |

2. Check readiness:

   ```bash
   kubectl port-forward deploy/stock-ticker-challenge-api 5001:5001
   curl localhost:5001/readyz
   ```

   `"error":"no refresh pass has loaded prices yet"` confirms the cache is empty.

3. Check the upstream results in Prometheus:

   ```promql
   sum by (result) (increase(upstream_responses_total[15m]))
   sum by (status) (increase(upstream_request_attempts_total[15m]))
   ```

### Fix

- **No key or a bad key.** Set the key and restart.
- **Daily quota used up.** Use another key or wait for a daily reset.
- **Alpha Vantage down.** No action is needed. The refresher retries after 5s, then doubles the wait up to 5 minutes. 
- **Long outage.** Point `ALPHA_VANTAGE_URL` in the ConfigMap at another endpoint that serves the same API. 

### Check

```bash
kubectl rollout status deployment/stock-ticker-challenge-api
curl -H 'Host: stock-ticker-challenge-api.local' http://127.0.0.1/stock-ticker
```
