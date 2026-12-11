package httpretry

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient(t *testing.T) {
	t.Run("uses the default transport, the default retry rule, and the default random jitter factor when they are not set", func(t *testing.T) {
		client := NewClient(Config{
			Name: "orders-api",
			Settings: Settings{
				MaximumAttempts: 3,
				AttemptTimeout:  time.Second,
				InitialBackoff:  time.Second,
				MaximumBackoff:  time.Minute,
			},
			Logger:  &recordingLogger{},
			Metrics: &recordingMetrics{},
		})

		transport, ok := client.Transport.(*retryTransport)
		require.True(t, ok)
		assert.Same(t, http.DefaultTransport, transport.config.Transport)
		assert.NotNil(t, transport.config.Retryable)
		assert.NotNil(t, transport.config.RandomJitterFactor)
	})
}

func TestDefaultRetryable(t *testing.T) {
	t.Run("returns true when the attempt got no response", func(t *testing.T) {
		assert.True(t, DefaultRetryable(nil, errors.New("connection refused")))
	})

	t.Run("returns true for the statuses that tell the client to try again", func(t *testing.T) {
		assert.True(t, DefaultRetryable(&http.Response{StatusCode: http.StatusRequestTimeout}, nil))
		assert.True(t, DefaultRetryable(&http.Response{StatusCode: http.StatusTooManyRequests}, nil))
		assert.True(t, DefaultRetryable(&http.Response{StatusCode: http.StatusInternalServerError}, nil))
		assert.True(t, DefaultRetryable(&http.Response{StatusCode: http.StatusBadGateway}, nil))
		assert.True(t, DefaultRetryable(&http.Response{StatusCode: http.StatusServiceUnavailable}, nil))
		assert.True(t, DefaultRetryable(&http.Response{StatusCode: http.StatusGatewayTimeout}, nil))
	})

	t.Run("returns false for a success and for the statuses that the same request cannot correct", func(t *testing.T) {
		assert.False(t, DefaultRetryable(&http.Response{StatusCode: http.StatusOK}, nil))
		assert.False(t, DefaultRetryable(&http.Response{StatusCode: http.StatusBadRequest}, nil))
		assert.False(t, DefaultRetryable(&http.Response{StatusCode: http.StatusUnauthorized}, nil))
		assert.False(t, DefaultRetryable(&http.Response{StatusCode: http.StatusNotFound}, nil))
		assert.False(t, DefaultRetryable(&http.Response{StatusCode: http.StatusNotImplemented}, nil))
	})
}

func TestDefaultRandomJitterFactor(t *testing.T) {
	t.Run("returns a random float64", func(t *testing.T) {
		result := DefaultRandomJitterFactor()
		assert.True(t, result >= 0 && result < 1)
	})

	t.Run("returns a different float64 each time", func(t *testing.T) {
		result1 := DefaultRandomJitterFactor()
		result2 := DefaultRandomJitterFactor()
		assert.NotEqual(t, result1, result2)
	})
}

func TestSettings_WorstCaseDuration(t *testing.T) {
	t.Run("is 9.6s with the defaults: 3 attempts of 3s and backoffs of 200ms and 400ms", func(t *testing.T) {
		settings := Settings{
			AttemptTimeout:  3 * time.Second,
			InitialBackoff:  200 * time.Millisecond,
			MaximumAttempts: 3,
			MaximumBackoff:  2 * time.Second,
		}

		assert.Equal(t, 9600*time.Millisecond, settings.WorstCaseDuration())
	})

	t.Run("uses the maximum backoff when the doubled backoff is larger", func(t *testing.T) {
		settings := Settings{
			AttemptTimeout:  time.Second,
			InitialBackoff:  time.Second,
			MaximumAttempts: 4,
			MaximumBackoff:  1500 * time.Millisecond,
		}

		assert.Equal(t, 4*time.Second+time.Second+1500*time.Millisecond+1500*time.Millisecond, settings.WorstCaseDuration())
	})

	t.Run("has no backoff with one attempt", func(t *testing.T) {
		settings := Settings{AttemptTimeout: 3 * time.Second, InitialBackoff: time.Second, MaximumAttempts: 1, MaximumBackoff: time.Second}

		assert.Equal(t, 3*time.Second, settings.WorstCaseDuration())
	})
}
