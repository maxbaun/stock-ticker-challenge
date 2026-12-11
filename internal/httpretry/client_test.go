package httpretry

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/config"
)

func TestNewClient(t *testing.T) {
	t.Run("returns all the problems of an empty configuration", func(t *testing.T) {
		client, err := NewClient(Config{})

		assert.Nil(t, client)
		assert.EqualError(t, err, "httpretry config: Name is empty\n"+
			"MaximumAttempts must be 1 or more\n"+
			"AttemptTimeout must be more than 0\n"+
			"InitialBackoff must be more than 0\n"+
			"Logger is nil\n"+
			"Metrics is nil")
	})

	t.Run("returns an error when the maximum backoff is less than the initial backoff", func(t *testing.T) {
		client, err := NewClient(Config{
			Name: "orders-api",
			Settings: Settings{
				MaximumAttempts: 3,
				AttemptTimeout:  time.Second,
				InitialBackoff:  time.Minute,
				MaximumBackoff:  time.Second,
			},
			Logger:  &recordingLogger{},
			Metrics: &recordingMetrics{},
		})

		assert.Nil(t, client)
		assert.EqualError(t, err, "httpretry config: MaximumBackoff must not be less than InitialBackoff")
	})

	t.Run("returns an error when the jitter is less than 0", func(t *testing.T) {
		client, err := NewClient(Config{
			Name: "orders-api",
			Settings: Settings{
				MaximumAttempts: 3,
				AttemptTimeout:  time.Second,
				InitialBackoff:  time.Second,
				MaximumBackoff:  time.Minute,
				Jitter:          -0.1,
			},
			Logger:  &recordingLogger{},
			Metrics: &recordingMetrics{},
		})

		assert.Nil(t, client)
		assert.EqualError(t, err, "httpretry config: Jitter must be from 0 up to but not including 1")
	})

	t.Run("returns an error when the maximum drained body size is less than 0", func(t *testing.T) {
		client, err := NewClient(Config{
			Name: "orders-api",
			Settings: Settings{
				MaximumAttempts:         3,
				AttemptTimeout:          time.Second,
				InitialBackoff:          time.Second,
				MaximumBackoff:          time.Minute,
				MaximumDrainedBodyBytes: -1,
			},
			Logger:  &recordingLogger{},
			Metrics: &recordingMetrics{},
		})

		assert.Nil(t, client)
		assert.EqualError(t, err, "httpretry config: MaximumDrainedBodyBytes must not be less than 0")
	})

	t.Run("returns an error when the jitter is 1", func(t *testing.T) {
		client, err := NewClient(Config{
			Name: "orders-api",
			Settings: Settings{
				MaximumAttempts: 3,
				AttemptTimeout:  time.Second,
				InitialBackoff:  time.Second,
				MaximumBackoff:  time.Minute,
				Jitter:          1,
			},
			Logger:  &recordingLogger{},
			Metrics: &recordingMetrics{},
		})

		assert.Nil(t, client)
		assert.EqualError(t, err, "httpretry config: Jitter must be from 0 up to but not including 1")
	})

	t.Run("uses the default transport, the default retry rule, and the default random jitter factor when they are not set", func(t *testing.T) {
		client, err := NewClient(Config{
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
		require.NoError(t, err)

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

func TestSettings(t *testing.T) {
	t.Run("loads the defaults from an empty environment, and the defaults are valid", func(t *testing.T) {
		var settings Settings

		err := config.LoadFromEnvironment(&settings)

		require.NoError(t, err)
		assert.Equal(t, Settings{
			MaximumAttempts:         3,
			AttemptTimeout:          3 * time.Second,
			InitialBackoff:          200 * time.Millisecond,
			MaximumBackoff:          2 * time.Second,
			Jitter:                  0.2,
			MaximumDrainedBodyBytes: 65536,
		}, settings)
		client, err := NewClient(Config{Name: "orders-api", Settings: settings, Logger: &recordingLogger{}, Metrics: &recordingMetrics{}})
		assert.NoError(t, err)
		assert.NotNil(t, client)
	})

	t.Run("loads each value from the environment under the prefix of the upstream", func(t *testing.T) {
		var serviceConfig struct {
			OrdersRetry Settings `envPrefix:"ORDERS_API_RETRY_"`
		}
		t.Setenv("ORDERS_API_RETRY_MAXIMUM_ATTEMPTS", "5")
		t.Setenv("ORDERS_API_RETRY_ATTEMPT_TIMEOUT", "1s")
		t.Setenv("ORDERS_API_RETRY_INITIAL_BACKOFF", "100ms")
		t.Setenv("ORDERS_API_RETRY_MAXIMUM_BACKOFF", "10s")
		t.Setenv("ORDERS_API_RETRY_JITTER", "0.5")
		t.Setenv("ORDERS_API_RETRY_MAXIMUM_DRAINED_BODY_BYTES", "0")

		err := config.LoadFromEnvironment(&serviceConfig)

		require.NoError(t, err)
		assert.Equal(t, Settings{
			MaximumAttempts:         5,
			AttemptTimeout:          time.Second,
			InitialBackoff:          100 * time.Millisecond,
			MaximumBackoff:          10 * time.Second,
			Jitter:                  0.5,
			MaximumDrainedBodyBytes: 0,
		}, serviceConfig.OrdersRetry)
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
