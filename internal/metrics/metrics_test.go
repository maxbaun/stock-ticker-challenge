package metrics

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	t.Run("returns a new Metrics instance", func(t *testing.T) {
		logger := discardLogger{}

		metrics := New(logger)

		assert.NotNil(t, metrics)
		assert.Equal(t, logger, metrics.logger)
	})
}

func TestMetrics_Server(t *testing.T) {
	t.Run("serves the registered metrics and the Go runtime metrics in the Prometheus text format", func(t *testing.T) {
		metrics := New(discardLogger{})
		metrics.HTTPServer().RequestCompleted(http.MethodGet, "GET /orders", http.StatusOK, time.Second)
		response := httptest.NewRecorder()

		metrics.Server().ServeHTTP(response, httptest.NewRequest(http.MethodGet, MetricsPath, nil))

		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, response.Code)
		assert.Contains(t, response.Header().Get("Content-Type"), "text/plain")
		assert.Contains(t, string(body), `http_server_requests_total{method="GET",route="GET /orders",status="200"} 1`)
		assert.Contains(t, string(body), "go_goroutines ")
		assert.Contains(t, string(body), "process_cpu_seconds_total ")
	})

	t.Run("serves only the metrics of its own registry", func(t *testing.T) {
		first := New(discardLogger{})
		second := New(discardLogger{})
		first.HTTPServer().RequestCompleted(http.MethodGet, "GET /orders", http.StatusOK, time.Second)
		response := httptest.NewRecorder()

		second.Server().ServeHTTP(response, httptest.NewRequest(http.MethodGet, MetricsPath, nil))

		assert.NotContains(t, response.Body.String(), "GET /orders")
	})

	t.Run("logs an error and returns 500 when a metric cannot be collected", func(t *testing.T) {
		logger := &recordingLogger{}
		metrics := New(logger)
		metrics.registry.MustRegister(failingCollector{
			description: prometheus.NewDesc("orders_in_database", "Number of orders in the database.", nil, nil),
		})
		response := httptest.NewRecorder()

		metrics.Server().ServeHTTP(response, httptest.NewRequest(http.MethodGet, MetricsPath, nil))

		assert.Equal(t, http.StatusInternalServerError, response.Code)
		require.Len(t, logger.errors, 1)
		assert.Regexp(t, `^metrics scrape failed error=error gathering metrics: .*orders_in_database.*: the database is not available$`, logger.errors[0])
	})

	t.Run("logs no error when all the metrics are collected", func(t *testing.T) {
		logger := &recordingLogger{}
		metrics := New(logger)
		response := httptest.NewRecorder()

		metrics.Server().ServeHTTP(response, httptest.NewRequest(http.MethodGet, MetricsPath, nil))

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Empty(t, logger.errors)
	})
}
