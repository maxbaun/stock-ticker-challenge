package metrics

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestMetrics_HTTPServer(t *testing.T) {
	t.Run("returns the same HTTPServer for each call", func(t *testing.T) {
		metrics := New(discardLogger{})

		first := metrics.HTTPServer()
		second := metrics.HTTPServer()

		assert.NotNil(t, first)
		assert.Same(t, first, second)
	})
}

func TestHTTPServer_RequestCompleted(t *testing.T) {
	t.Run("counts the request by method, route and status, and records its duration by method and route", func(t *testing.T) {
		metrics := New(discardLogger{})
		metrics.HTTPServer().RequestCompleted("GET", "GET /orders/{id}", 200, time.Second)
		metrics.HTTPServer().RequestCompleted("GET", "GET /orders/{id}", 404, 2*time.Second)

		expected := `
			# HELP http_server_requests_total HTTP requests that the server completed.
			# TYPE http_server_requests_total counter
			http_server_requests_total{method="GET",route="GET /orders/{id}",status="200"} 1
			http_server_requests_total{method="GET",route="GET /orders/{id}",status="404"} 1
			# HELP http_server_request_duration_seconds Time to complete an HTTP request.
			# TYPE http_server_request_duration_seconds histogram
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="0.005"} 0
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="0.01"} 0
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="0.025"} 0
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="0.05"} 0
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="0.1"} 0
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="0.25"} 0
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="0.5"} 0
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="1"} 1
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="2.5"} 2
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="5"} 2
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="10"} 2
			http_server_request_duration_seconds_bucket{method="GET",route="GET /orders/{id}",le="+Inf"} 2
			http_server_request_duration_seconds_sum{method="GET",route="GET /orders/{id}"} 3
			http_server_request_duration_seconds_count{method="GET",route="GET /orders/{id}"} 2
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "http_server_requests_total", "http_server_request_duration_seconds")
		assert.NoError(t, err)
	})
}

func TestHTTPServer_HandlerPanicked(t *testing.T) {
	t.Run("counts the panic by route", func(t *testing.T) {
		metrics := New(discardLogger{})
		metrics.HTTPServer().HandlerPanicked("GET /orders/{id}")
		metrics.HTTPServer().HandlerPanicked("GET /orders/{id}")
		metrics.HTTPServer().HandlerPanicked("unmatched")

		expected := `
			# HELP http_server_panics_total Panics in a handler. Each one is a bug.
			# TYPE http_server_panics_total counter
			http_server_panics_total{route="GET /orders/{id}"} 2
			http_server_panics_total{route="unmatched"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "http_server_panics_total")
		assert.NoError(t, err)
	})
}
