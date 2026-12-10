package httpretry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRetryTransport_RoundTrip(t *testing.T) {
	t.Run("returns the response of the first attempt when it succeeds", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusOK}}}
			logger := &recordingLogger{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, response.StatusCode)
			assert.Len(t, upstream.requests, 1)
			assert.Empty(t, logger.infos)
		})
	})

	t.Run("sends a retryable status again after the initial backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, response.StatusCode)
			assert.Len(t, upstream.requests, 2)
			assert.Equal(t, time.Second, time.Since(start))
		})
	})

	t.Run("sends the request again when an attempt gets no response", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{err: errors.New("connection reset")},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, response.StatusCode)
			assert.Len(t, upstream.requests, 2)
		})
	})

	t.Run("doubles the backoff after each attempt and does not make it more than the maximum", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			logger := &recordingLogger{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 4,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  3 * time.Second,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, 6*time.Second, time.Since(start))
			assert.Equal(t, []string{
				"attempt failed, retry method=GET host=upstream.example attempt=1 wait=1s failure=status 503",
				"attempt failed, retry method=GET host=upstream.example attempt=2 wait=2s failure=status 503",
				"attempt failed, retry method=GET host=upstream.example attempt=3 wait=3s failure=status 503",
				"attempt failed, no retry method=GET host=upstream.example attempt=4 reason=no attempts remain failure=status 503",
			}, logger.infos)
		})
	})

	t.Run("returns the last response when no attempts remain", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 2,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusServiceUnavailable, response.StatusCode)
			assert.Len(t, upstream.requests, 2)
		})
	})

	t.Run("returns the last error with the number of attempts when no attempts remain and the last attempt got no response", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			connectionRefused := errors.New("connection refused")
			upstream := &scriptedTransport{responses: []scriptedResponse{{err: connectionRefused}}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 2,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			assert.ErrorIs(t, err, connectionRefused)
			assert.ErrorContains(t, err, "after 2 attempts: connection refused")
			assert.Len(t, upstream.requests, 2)
		})
	})

	t.Run("does not send a status that is not retryable again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusNotFound}}}
			logger := &recordingLogger{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusNotFound, response.StatusCode)
			assert.Len(t, upstream.requests, 1)
			assert.Empty(t, logger.infos)
		})
	})

	t.Run("sends a request again when the retry rule of the upstream says to", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusNotFound},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Retryable: func(response *http.Response, err error) bool {
					return err == nil && response.StatusCode == http.StatusNotFound
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, response.StatusCode)
			assert.Len(t, upstream.requests, 2)
		})
	})

	t.Run("calls the retry rule once for each attempt", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			retryRuleCalls := 0
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Retryable: func(response *http.Response, err error) bool {
					retryRuleCalls++
					return DefaultRetryable(response, err)
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/orders/42", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, 2, retryRuleCalls)
			assert.Equal(t, []recordedRequest{{outcome: "completed", attempts: 2, duration: time.Second}}, metrics.requests)
		})
	})

	t.Run("records a failed request and logs no completion when the retry rule does not retry an error after a retry", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{err: errors.New("certificate signed by unknown authority")},
			}}
			logger := &recordingLogger{}
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Retryable: func(response *http.Response, err error) bool {
					return err == nil && response.StatusCode == http.StatusServiceUnavailable
				},
				Logger:  logger,
				Metrics: metrics,
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/orders/42", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.Error(t, err)
			assert.Equal(t, []string{"attempt failed, retry method=GET host=upstream.example attempt=1 wait=1s failure=status 503"}, logger.infos)
			assert.Equal(t, []recordedRequest{{outcome: "failed", attempts: 2, duration: time.Second}}, metrics.requests)
		})
	})

	t.Run("does not send a request again when the retry rule of the upstream says not to", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Retryable: func(*http.Response, error) bool {
					return false
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusServiceUnavailable, response.StatusCode)
			assert.Len(t, upstream.requests, 1)
		})
	})

	t.Run("waits for the Retry-After time when it is longer than the backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusTooManyRequests, retryAfter: "30"},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, 30*time.Second, time.Since(start))
		})
	})

	t.Run("waits for the Retry-After date when it is later than the backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable, retryAfter: time.Now().Add(20 * time.Second).UTC().Format(http.TimeFormat)},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, 20*time.Second, time.Since(start))
		})
	})

	t.Run("uses the backoff when the Retry-After value cannot be read", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable, retryAfter: "later"},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, time.Second, time.Since(start))
		})
	})

	t.Run("does not send the request again when the request deadline ends before the next attempt", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			logger := &recordingLogger{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusServiceUnavailable, response.StatusCode)
			assert.Len(t, upstream.requests, 1)
			assert.Zero(t, time.Since(start))
			assert.Equal(t, []string{
				"attempt failed, no retry method=GET host=upstream.example attempt=1 reason=the request deadline ends before the next attempt failure=status 503",
			}, logger.infos)
		})
	})

	t.Run("sends the request again when the request deadline ends after the next attempt starts", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, response.StatusCode)
			assert.Len(t, upstream.requests, 2)
		})
	})

	t.Run("does not send the request again when the Retry-After time is more than the maximum backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusTooManyRequests, retryAfter: "3600"}}}
			logger := &recordingLogger{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusTooManyRequests, response.StatusCode)
			assert.Len(t, upstream.requests, 1)
			assert.Equal(t, []string{
				"attempt failed, no retry method=GET host=upstream.example attempt=1 reason=the upstream retry time 1h0m0s is more than the maximum backoff failure=status 429",
			}, logger.infos)
		})
	})

	t.Run("makes the backoff shorter by the jitter fraction times a random number", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  10 * time.Second,
					MaximumBackoff:  time.Minute,
					Jitter:          0.5,
				},
				Logger:             &recordingLogger{},
				Metrics:            &recordingMetrics{},
				RandomJitterFactor: func() float64 { return 0.4 },
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, 8*time.Second, time.Since(start))
		})
	})

	t.Run("closes the body of each response that it does not return", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			require.Len(t, upstream.responseBodies, 2)
			assert.True(t, upstream.responseBodies[0].closed)
			assert.False(t, upstream.responseBodies[1].closed)
		})
	})

	t.Run("reads a retried body to its end before it closes it when its Content-Length is not more than the maximum", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable, body: "service unavailable", contentLength: 19},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts:         3,
					AttemptTimeout:          time.Second,
					InitialBackoff:          time.Second,
					MaximumBackoff:          time.Minute,
					MaximumDrainedBodyBytes: 64,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, 19, upstream.responseBodies[0].bytesRead)
			assert.True(t, upstream.responseBodies[0].closed)
		})
	})

	t.Run("closes a retried body with no read when its Content-Length is more than the maximum", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable, body: strings.Repeat("x", 100), contentLength: 100},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts:         3,
					AttemptTimeout:          time.Second,
					InitialBackoff:          time.Second,
					MaximumBackoff:          time.Minute,
					MaximumDrainedBodyBytes: 64,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, 0, upstream.responseBodies[0].bytesRead)
			assert.True(t, upstream.responseBodies[0].closed)
		})
	})

	t.Run("reads a retried body of unknown size up to the maximum before it closes it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable, body: strings.Repeat("x", 100)},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts:         3,
					AttemptTimeout:          time.Second,
					InitialBackoff:          time.Second,
					MaximumBackoff:          time.Minute,
					MaximumDrainedBodyBytes: 64,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, 64, upstream.responseBodies[0].bytesRead)
			assert.True(t, upstream.responseBodies[0].closed)
		})
	})

	t.Run("closes each retried body with no read when the maximum drained body size is 0", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable, body: "service unavailable"},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts:         3,
					AttemptTimeout:          time.Second,
					InitialBackoff:          time.Second,
					MaximumBackoff:          time.Minute,
					MaximumDrainedBodyBytes: 0,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, 0, upstream.responseBodies[0].bytesRead)
			assert.True(t, upstream.responseBodies[0].closed)
		})
	})

	t.Run("keeps the attempt context active until the caller closes the body", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusOK}}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)
			require.NoError(t, err)
			attemptContext := upstream.requests[0].Context()

			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			assert.Equal(t, "response body", string(body))
			assert.NoError(t, attemptContext.Err())

			require.NoError(t, response.Body.Close())
			assert.ErrorIs(t, attemptContext.Err(), context.Canceled)
		})
	})

	t.Run("cancels each attempt that is longer than the attempt timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: blockingTransport{},
				Settings: Settings{
					MaximumAttempts: 2,
					AttemptTimeout:  2 * time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			_, err = client.Do(request)

			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Equal(t, 2*time.Second+time.Second+2*time.Second, time.Since(start))
			assert.Equal(t, []recordedAttempt{
				{outcome: "failed", duration: 2 * time.Second},
				{outcome: "failed", duration: 2 * time.Second},
			}, metrics.attempts)
		})
	})

	t.Run("stops and returns the context error when the request context ends during the backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(500*time.Millisecond, cancel)
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			_, err = client.Do(request)

			assert.ErrorIs(t, err, context.Canceled)
			assert.Equal(t, 500*time.Millisecond, time.Since(start))
			assert.Len(t, upstream.requests, 1)
			assert.True(t, upstream.responseBodies[0].closed)
		})
	})

	t.Run("stops, returns the context error and records a canceled attempt with no log when the request context ends during an attempt", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			logger := &recordingLogger{}
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: blockingTransport{},
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  10 * time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  logger,
				Metrics: metrics,
			})
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			_, err = client.Do(request)

			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Equal(t, time.Second, time.Since(start))
			assert.Equal(t, []recordedAttempt{{outcome: "canceled", duration: time.Second}}, metrics.attempts)
			assert.Empty(t, logger.infos)
		})
	})

	t.Run("stops at once and returns an error when the request body cannot be got again for the next attempt", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 5,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodPut, "http://upstream.example/orders/1", strings.NewReader("order"))
			require.NoError(t, err)
			request.GetBody = func() (io.ReadCloser, error) {
				return nil, errors.New("body is no longer available")
			}

			start := time.Now()
			_, err = client.Do(request)

			assert.ErrorContains(t, err, "get the request body again for attempt 2: body is no longer available")
			assert.Len(t, upstream.requests, 1)
			assert.Equal(t, time.Second, time.Since(start))
		})
	})

	t.Run("does not send a POST request again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			logger := &recordingLogger{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodPost, "http://upstream.example/orders", strings.NewReader("order"))
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusServiceUnavailable, response.StatusCode)
			assert.Len(t, upstream.requests, 1)
			assert.Equal(t, []string{
				"attempt failed, no retry method=POST host=upstream.example attempt=1 reason=the request cannot be sent again failure=status 503",
			}, logger.infos)
		})
	})

	t.Run("sends a PUT request again with the same body", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodPut, "http://upstream.example/orders/1", strings.NewReader("order"))
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, response.StatusCode)
			assert.Equal(t, []string{"order", "order"}, upstream.sentBodies)
		})
	})

	t.Run("does not send a request again when its body cannot be read again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodPut, "http://upstream.example/orders/1", io.NopCloser(strings.NewReader("order")))
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusServiceUnavailable, response.StatusCode)
			assert.Len(t, upstream.requests, 1)
		})
	})

	t.Run("records each attempt with its status and duration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{err: errors.New("connection reset")},
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, []recordedAttempt{
				{outcome: "failed", duration: 0},
				{outcome: "completed", statusCode: http.StatusServiceUnavailable, duration: 0},
				{outcome: "completed", statusCode: http.StatusOK, duration: 0},
			}, metrics.attempts)
		})
	})

	t.Run("records a request that a retry recovers as completed, with its attempts and the duration that includes the backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, []recordedRequest{{outcome: "completed", attempts: 2, duration: time.Second}}, metrics.requests)
		})
	})

	t.Run("records a request with a status that is not retryable as completed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusNotFound}}}
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, []recordedRequest{{outcome: "completed", attempts: 1, duration: 0}}, metrics.requests)
		})
	})

	t.Run("records a request that ends with a retryable status as failed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 2,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, []recordedRequest{{outcome: "failed", attempts: 2, duration: time.Second}}, metrics.requests)
		})
	})

	t.Run("records a request that ends with no response as failed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{err: errors.New("connection refused")}}}
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 2,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.Error(t, err)
			assert.Equal(t, []recordedRequest{{outcome: "failed", attempts: 2, duration: time.Second}}, metrics.requests)
		})
	})

	t.Run("records a request that the caller stops during the backoff as canceled", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			})
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(500*time.Millisecond, cancel)
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.Error(t, err)
			assert.Equal(t, []recordedRequest{{outcome: "canceled", attempts: 1, duration: 500 * time.Millisecond}}, metrics.requests)
		})
	})

	t.Run("returns the context error with the number of attempts when the request context ends during a later backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 5,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(2*time.Second, cancel)
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			assert.ErrorIs(t, err, context.Canceled)
			assert.ErrorContains(t, err, "after 2 attempts: context canceled")
		})
	})

	t.Run("returns a response that is retryable with no error when the request context ends after the response", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			client, err := NewClient(Config{
				Name: "orders-api",
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Transport: transportFunc(func(request *http.Request) (*http.Response, error) {
					cancel()
					return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody, Request: request}, nil
				}),
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusServiceUnavailable, response.StatusCode)
		})
	})

	t.Run("logs the failed attempt and the attempt that completes after it at info level, with no URL query", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			logger := &recordingLogger{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query?apikey=secret-key", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, []string{
				"attempt failed, retry method=GET host=upstream.example attempt=1 wait=1s failure=status 503",
				"request completed after a retry method=GET host=upstream.example attempt=2",
			}, logger.infos)
		})
	})
}

func TestRetryTransport_RoundTrip_WaitBeforeAttempt(t *testing.T) {
	t.Run("calls the wait once before each attempt", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			waits := 0
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
				WaitBeforeAttempt: func(context.Context) error {
					waits++
					return nil
				},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Len(t, upstream.requests, 3)
			assert.Equal(t, 3, waits)
		})
	})

	t.Run("starts the attempt timeout after the wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := transportFunc(func(request *http.Request) (*http.Response, error) {
				select {
				case <-request.Context().Done():
					return nil, request.Context().Err()
				case <-time.After(2 * time.Second):
					return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: request}, nil
				}
			})
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 1,
					AttemptTimeout:  3 * time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
				WaitBeforeAttempt: func(context.Context) error {
					time.Sleep(5 * time.Second)
					return nil
				},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, response.StatusCode)
			assert.Equal(t, []recordedRequest{{outcome: "completed", attempts: 1, duration: 7 * time.Second}}, metrics.requests)
		})
	})

	t.Run("sends no request, returns the error and records a failed request when the wait fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusOK}}}
			waitErr := errors.New("rate: Wait(n=1) would exceed context deadline")
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:            &recordingLogger{},
				Metrics:           metrics,
				WaitBeforeAttempt: func(context.Context) error { return waitErr },
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			assert.ErrorIs(t, err, waitErr)
			assert.Empty(t, upstream.requests)
			assert.Equal(t, []recordedRequest{{outcome: "failed", attempts: 0}}, metrics.requests)
		})
	})

	t.Run("returns the wait error with the number of attempts when the wait before a retry fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusServiceUnavailable}}}
			waitErr := errors.New("rate: Wait(n=1) would exceed context deadline")
			waits := 0
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
				WaitBeforeAttempt: func(context.Context) error {
					waits++
					if waits == 3 {
						return waitErr
					}

					return nil
				},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			assert.ErrorIs(t, err, waitErr)
			assert.EqualError(t, err, "Get \"http://upstream.example/query\": after 2 attempts: rate: Wait(n=1) would exceed context deadline")
			assert.Len(t, upstream.requests, 2)
		})
	})

	t.Run("records a canceled request when the wait fails because the request context ended", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusOK}}}
			metrics := &recordingMetrics{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
				WaitBeforeAttempt: func(ctx context.Context) error {
					<-ctx.Done()
					return ctx.Err()
				},
			})
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(500*time.Millisecond, cancel)
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			assert.ErrorIs(t, err, context.Canceled)
			assert.Empty(t, upstream.requests)
			assert.Equal(t, []recordedRequest{{outcome: "canceled", attempts: 0, duration: 500 * time.Millisecond}}, metrics.requests)
		})
	})

	t.Run("sends with no wait when the wait is nil", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{{statusCode: http.StatusOK}}}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			start := time.Now()
			response, err := client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, response.StatusCode)
			assert.Equal(t, time.Duration(0), time.Since(start))
		})
	})
}

func TestRetryTransport_RoundTrip_DebugLogs(t *testing.T) {
	t.Run("logs each attempt when it is sent and its result, and the result of the request", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{err: errors.New("connection reset")},
				{statusCode: http.StatusOK},
			}}
			logger := &recordingLogger{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			request, err := http.NewRequest(http.MethodGet, "http://upstream.example/query?apikey=secret-key", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			assert.Equal(t, []string{
				"attempt sent method=GET host=upstream.example attempt=1 maximum_attempts=3",
				"attempt got no response method=GET host=upstream.example attempt=1 duration=0s error=connection reset",
				"attempt sent method=GET host=upstream.example attempt=2 maximum_attempts=3",
				"attempt got a response method=GET host=upstream.example attempt=2 status=200 duration=0s",
				"request ended method=GET host=upstream.example result=completed duration=1s attempts=2",
			}, logger.debugs)
		})
	})

	t.Run("gives the logger the context of the request with each line", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			type traceKey struct{}
			upstream := &scriptedTransport{responses: []scriptedResponse{
				{statusCode: http.StatusServiceUnavailable},
				{statusCode: http.StatusOK},
			}}
			logger := &recordingLogger{}
			client, err := NewClient(Config{
				Name:      "orders-api",
				Transport: upstream,
				Settings: Settings{
					MaximumAttempts: 3,
					AttemptTimeout:  time.Second,
					InitialBackoff:  time.Second,
					MaximumBackoff:  time.Minute,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			})
			require.NoError(t, err)
			ctx := context.WithValue(context.Background(), traceKey{}, "trace-1")
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://upstream.example/query", nil)
			require.NoError(t, err)

			_, err = client.Do(request)

			require.NoError(t, err)
			require.Len(t, logger.contexts, 7)
			for _, lineContext := range logger.contexts {
				assert.Equal(t, "trace-1", lineContext.Value(traceKey{}))
			}
		})
	})
}

func TestExponentialBackoff(t *testing.T) {
	t.Run("returns the initial backoff for the first attempt", func(t *testing.T) {
		assert.Equal(t, time.Second, exponentialBackoff(time.Second, time.Minute, 1))
	})

	t.Run("doubles the backoff for each attempt after the first", func(t *testing.T) {
		assert.Equal(t, 2*time.Second, exponentialBackoff(time.Second, time.Minute, 2))
		assert.Equal(t, 4*time.Second, exponentialBackoff(time.Second, time.Minute, 3))
		assert.Equal(t, 8*time.Second, exponentialBackoff(time.Second, time.Minute, 4))
	})

	t.Run("returns the maximum when the doubled backoff is more than the maximum", func(t *testing.T) {
		assert.Equal(t, 3*time.Second, exponentialBackoff(time.Second, 3*time.Second, 3))
	})

	t.Run("returns the maximum for a large attempt number with no overflow", func(t *testing.T) {
		assert.Equal(t, 24*time.Hour, exponentialBackoff(time.Hour, 24*time.Hour, 1000))
	})
}

func TestParseRetryAfter(t *testing.T) {
	responseWithRetryAfter := func(value string) *http.Response {
		response := &http.Response{Header: http.Header{}}
		response.Header.Set("Retry-After", value)
		return response
	}

	t.Run("returns 0 when there is no response", func(t *testing.T) {
		assert.Zero(t, parseRetryAfter(nil))
	})

	t.Run("returns 0 when the response has no Retry-After header", func(t *testing.T) {
		assert.Zero(t, parseRetryAfter(&http.Response{Header: http.Header{}}))
	})

	t.Run("returns the number of seconds when the value is a positive integer", func(t *testing.T) {
		assert.Equal(t, 120*time.Second, parseRetryAfter(responseWithRetryAfter("120")))
	})

	t.Run("returns 0 when the number of seconds is 0 or less", func(t *testing.T) {
		assert.Zero(t, parseRetryAfter(responseWithRetryAfter("0")))
		assert.Zero(t, parseRetryAfter(responseWithRetryAfter("-5")))
	})

	t.Run("returns 0 when the value is not an integer or a date", func(t *testing.T) {
		assert.Zero(t, parseRetryAfter(responseWithRetryAfter("1.5")))
		assert.Zero(t, parseRetryAfter(responseWithRetryAfter("soon")))
	})

	t.Run("returns the time until the date when the date is in the future", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			date := time.Now().Add(90 * time.Second).UTC().Format(http.TimeFormat)

			assert.Equal(t, 90*time.Second, parseRetryAfter(responseWithRetryAfter(date)))
		})
	})

	t.Run("returns 0 when the date is in the past", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			date := time.Now().Add(-90 * time.Second).UTC().Format(http.TimeFormat)

			assert.Zero(t, parseRetryAfter(responseWithRetryAfter(date)))
		})
	})
}
