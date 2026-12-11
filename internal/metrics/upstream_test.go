package metrics

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestMetrics_Upstream(t *testing.T) {
	t.Run("returns the same Upstream for each call", func(t *testing.T) {
		metrics := New(discardLogger{})

		first := metrics.Upstream()
		second := metrics.Upstream()

		assert.NotNil(t, first)
		assert.Same(t, first, second)
	})
}

func TestUpstream_RequestCompleted(t *testing.T) {
	t.Run("counts a completed request and records its duration and attempts", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().RequestCompleted("orders-api", 2, time.Second)

		expected := `
			# HELP upstream_requests_total Requests to an upstream, by result: completed, failed after all possible attempts, or canceled by the caller.
			# TYPE upstream_requests_total counter
			upstream_requests_total{result="completed",upstream="orders-api"} 1
			# HELP upstream_request_duration_seconds Time of a completed or failed request to an upstream, including the waits between attempts.
			# TYPE upstream_request_duration_seconds histogram
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.05"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.1"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.2"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.4"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.8"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="1.6"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="3.2"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="6.4"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="12.8"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="25.6"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="+Inf"} 1
			upstream_request_duration_seconds_sum{upstream="orders-api"} 1
			upstream_request_duration_seconds_count{upstream="orders-api"} 1
			# HELP upstream_request_attempts_per_request Attempts of a completed or failed request to an upstream.
			# TYPE upstream_request_attempts_per_request histogram
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="1"} 0
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="2"} 1
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="3"} 1
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="4"} 1
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="5"} 1
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="10"} 1
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="+Inf"} 1
			upstream_request_attempts_per_request_sum{upstream="orders-api"} 2
			upstream_request_attempts_per_request_count{upstream="orders-api"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_requests_total", "upstream_request_duration_seconds", "upstream_request_attempts_per_request")
		assert.NoError(t, err)
	})
}

func TestUpstream_RequestFailed(t *testing.T) {
	t.Run("counts a failed request and records its duration and attempts", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().RequestFailed("orders-api", 3, time.Second)

		expected := `
			# HELP upstream_requests_total Requests to an upstream, by result: completed, failed after all possible attempts, or canceled by the caller.
			# TYPE upstream_requests_total counter
			upstream_requests_total{result="failed",upstream="orders-api"} 1
			# HELP upstream_request_duration_seconds Time of a completed or failed request to an upstream, including the waits between attempts.
			# TYPE upstream_request_duration_seconds histogram
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.05"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.1"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.2"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.4"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="0.8"} 0
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="1.6"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="3.2"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="6.4"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="12.8"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="25.6"} 1
			upstream_request_duration_seconds_bucket{upstream="orders-api",le="+Inf"} 1
			upstream_request_duration_seconds_sum{upstream="orders-api"} 1
			upstream_request_duration_seconds_count{upstream="orders-api"} 1
			# HELP upstream_request_attempts_per_request Attempts of a completed or failed request to an upstream.
			# TYPE upstream_request_attempts_per_request histogram
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="1"} 0
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="2"} 0
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="3"} 1
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="4"} 1
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="5"} 1
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="10"} 1
			upstream_request_attempts_per_request_bucket{upstream="orders-api",le="+Inf"} 1
			upstream_request_attempts_per_request_sum{upstream="orders-api"} 3
			upstream_request_attempts_per_request_count{upstream="orders-api"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_requests_total", "upstream_request_duration_seconds", "upstream_request_attempts_per_request")
		assert.NoError(t, err)
	})
}

func TestUpstream_RequestCanceled(t *testing.T) {
	t.Run("counts a canceled request and does not record its duration or attempts", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().RequestCanceled("orders-api", 1, time.Second)

		expected := `
			# HELP upstream_requests_total Requests to an upstream, by result: completed, failed after all possible attempts, or canceled by the caller.
			# TYPE upstream_requests_total counter
			upstream_requests_total{result="canceled",upstream="orders-api"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_requests_total", "upstream_request_duration_seconds", "upstream_request_attempts_per_request")
		assert.NoError(t, err)
	})
}

func TestUpstream_AttemptCompleted(t *testing.T) {
	t.Run("counts an attempt by its status and records its duration", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().AttemptCompleted("orders-api", 503, time.Second)

		expected := `
			# HELP upstream_request_attempts_total Attempts to send a request to an upstream, by status: the HTTP status, no_response, or canceled by the caller.
			# TYPE upstream_request_attempts_total counter
			upstream_request_attempts_total{status="503",upstream="orders-api"} 1
			# HELP upstream_request_attempt_duration_seconds Time from the send of an attempt to the response headers or the failure. Canceled attempts are not included.
			# TYPE upstream_request_attempt_duration_seconds histogram
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.005"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.01"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.025"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.05"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.1"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.25"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.5"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="1"} 1
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="2.5"} 1
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="5"} 1
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="10"} 1
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="+Inf"} 1
			upstream_request_attempt_duration_seconds_sum{upstream="orders-api"} 1
			upstream_request_attempt_duration_seconds_count{upstream="orders-api"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_request_attempts_total", "upstream_request_attempt_duration_seconds")
		assert.NoError(t, err)
	})
}

func TestUpstream_AttemptFailed(t *testing.T) {
	t.Run("counts an attempt with no response as status no_response and records its duration", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().AttemptFailed("orders-api", time.Second)

		expected := `
			# HELP upstream_request_attempts_total Attempts to send a request to an upstream, by status: the HTTP status, no_response, or canceled by the caller.
			# TYPE upstream_request_attempts_total counter
			upstream_request_attempts_total{status="no_response",upstream="orders-api"} 1
			# HELP upstream_request_attempt_duration_seconds Time from the send of an attempt to the response headers or the failure. Canceled attempts are not included.
			# TYPE upstream_request_attempt_duration_seconds histogram
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.005"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.01"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.025"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.05"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.1"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.25"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="0.5"} 0
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="1"} 1
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="2.5"} 1
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="5"} 1
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="10"} 1
			upstream_request_attempt_duration_seconds_bucket{upstream="orders-api",le="+Inf"} 1
			upstream_request_attempt_duration_seconds_sum{upstream="orders-api"} 1
			upstream_request_attempt_duration_seconds_count{upstream="orders-api"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_request_attempts_total", "upstream_request_attempt_duration_seconds")
		assert.NoError(t, err)
	})
}

func TestUpstream_AttemptCanceled(t *testing.T) {
	t.Run("counts a canceled attempt as status canceled and does not record its duration", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().AttemptCanceled("orders-api", time.Second)

		expected := `
			# HELP upstream_request_attempts_total Attempts to send a request to an upstream, by status: the HTTP status, no_response, or canceled by the caller.
			# TYPE upstream_request_attempts_total counter
			upstream_request_attempts_total{status="canceled",upstream="orders-api"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_request_attempts_total", "upstream_request_attempt_duration_seconds")
		assert.NoError(t, err)
	})
}

func TestUpstream_ResponseSucceeded(t *testing.T) {
	t.Run("counts a response with result succeeded", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().ResponseSucceeded("alpha-vantage")

		expected := `
			# HELP upstream_responses_total Upstream responses with status 200, by the result in the body: succeeded, rejected, symbol_not_found or not_valid.
			# TYPE upstream_responses_total counter
			upstream_responses_total{result="succeeded",upstream="alpha-vantage"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_responses_total")
		assert.NoError(t, err)
	})
}

func TestUpstream_ResponseRejected(t *testing.T) {
	t.Run("counts a response with result rejected", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().ResponseRejected("alpha-vantage")

		expected := `
			# HELP upstream_responses_total Upstream responses with status 200, by the result in the body: succeeded, rejected, symbol_not_found or not_valid.
			# TYPE upstream_responses_total counter
			upstream_responses_total{result="rejected",upstream="alpha-vantage"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_responses_total")
		assert.NoError(t, err)
	})
}

func TestUpstream_SymbolNotFound(t *testing.T) {
	t.Run("counts a response with result symbol_not_found", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().SymbolNotFound("alpha-vantage")

		expected := `
			# HELP upstream_responses_total Upstream responses with status 200, by the result in the body: succeeded, rejected, symbol_not_found or not_valid.
			# TYPE upstream_responses_total counter
			upstream_responses_total{result="symbol_not_found",upstream="alpha-vantage"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_responses_total")
		assert.NoError(t, err)
	})
}

func TestUpstream_ResponseNotValid(t *testing.T) {
	t.Run("counts a response with result not_valid", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().ResponseNotValid("alpha-vantage")

		expected := `
			# HELP upstream_responses_total Upstream responses with status 200, by the result in the body: succeeded, rejected, symbol_not_found or not_valid.
			# TYPE upstream_responses_total counter
			upstream_responses_total{result="not_valid",upstream="alpha-vantage"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_responses_total")
		assert.NoError(t, err)
	})
}

func TestUpstream_RateLimitWaited(t *testing.T) {
	t.Run("records the wait duration", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Upstream().RateLimitWaited("alpha-vantage", time.Second)

		expected := `
			# HELP upstream_rate_limit_wait_seconds Time that an attempt to an upstream waits for the rate limit before it is sent.
			# TYPE upstream_rate_limit_wait_seconds histogram
			upstream_rate_limit_wait_seconds_bucket{upstream="alpha-vantage",le="0"} 0
			upstream_rate_limit_wait_seconds_bucket{upstream="alpha-vantage",le="0.5"} 0
			upstream_rate_limit_wait_seconds_bucket{upstream="alpha-vantage",le="1"} 1
			upstream_rate_limit_wait_seconds_bucket{upstream="alpha-vantage",le="2"} 1
			upstream_rate_limit_wait_seconds_bucket{upstream="alpha-vantage",le="4"} 1
			upstream_rate_limit_wait_seconds_bucket{upstream="alpha-vantage",le="8"} 1
			upstream_rate_limit_wait_seconds_bucket{upstream="alpha-vantage",le="16"} 1
			upstream_rate_limit_wait_seconds_bucket{upstream="alpha-vantage",le="+Inf"} 1
			upstream_rate_limit_wait_seconds_sum{upstream="alpha-vantage"} 1
			upstream_rate_limit_wait_seconds_count{upstream="alpha-vantage"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "upstream_rate_limit_wait_seconds")
		assert.NoError(t, err)
	})
}
