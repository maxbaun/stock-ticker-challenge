package httplimit

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLimiter(t *testing.T) {
	t.Run("returns all the problems of an empty configuration", func(t *testing.T) {
		limiter, err := NewLimiter(Config{})

		assert.Nil(t, limiter)
		assert.EqualError(t, err, "httplimit config: Name is empty\n"+
			"RequestsPerSecond must be more than 0\n"+
			"Burst must be 1 or more\n"+
			"Metrics is nil")
	})

	t.Run("returns an error when the name is empty", func(t *testing.T) {
		limiter, err := NewLimiter(Config{
			Metrics:  &recordingMetrics{},
			Settings: Settings{RequestsPerSecond: 1, Burst: 1},
		})

		assert.Nil(t, limiter)
		assert.EqualError(t, err, "httplimit config: Name is empty")
	})

	t.Run("returns an error when the requests per second is 0", func(t *testing.T) {
		limiter, err := NewLimiter(Config{
			Name:     "alpha-vantage",
			Metrics:  &recordingMetrics{},
			Settings: Settings{RequestsPerSecond: 0, Burst: 1},
		})

		assert.Nil(t, limiter)
		assert.EqualError(t, err, "httplimit config: RequestsPerSecond must be more than 0")
	})

	t.Run("returns an error when the requests per second is less than 0", func(t *testing.T) {
		limiter, err := NewLimiter(Config{
			Name:     "alpha-vantage",
			Metrics:  &recordingMetrics{},
			Settings: Settings{RequestsPerSecond: -1, Burst: 1},
		})

		assert.Nil(t, limiter)
		assert.EqualError(t, err, "httplimit config: RequestsPerSecond must be more than 0")
	})

	t.Run("returns an error when the burst is 0", func(t *testing.T) {
		limiter, err := NewLimiter(Config{
			Name:     "alpha-vantage",
			Metrics:  &recordingMetrics{},
			Settings: Settings{RequestsPerSecond: 1, Burst: 0},
		})

		assert.Nil(t, limiter)
		assert.EqualError(t, err, "httplimit config: Burst must be 1 or more")
	})

	t.Run("returns an error when the metrics are nil", func(t *testing.T) {
		limiter, err := NewLimiter(Config{
			Name:     "alpha-vantage",
			Settings: Settings{RequestsPerSecond: 1, Burst: 1},
		})

		assert.Nil(t, limiter)
		assert.EqualError(t, err, "httplimit config: Metrics is nil")
	})
}

func TestLimiter_Wait(t *testing.T) {
	t.Run("returns at once for the first call", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			limiter, err := NewLimiter(Config{
				Name:     "alpha-vantage",
				Metrics:  &recordingMetrics{},
				Settings: Settings{RequestsPerSecond: 1, Burst: 1},
			})
			require.NoError(t, err)

			start := time.Now()
			err = limiter.Wait(context.Background())

			require.NoError(t, err)
			assert.Equal(t, time.Duration(0), time.Since(start))
		})
	})

	t.Run("waits 1 second for the second call at 1 request each second", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			limiter, err := NewLimiter(Config{
				Name:     "alpha-vantage",
				Metrics:  &recordingMetrics{},
				Settings: Settings{RequestsPerSecond: 1, Burst: 1},
			})
			require.NoError(t, err)
			require.NoError(t, limiter.Wait(context.Background()))

			start := time.Now()
			err = limiter.Wait(context.Background())

			require.NoError(t, err)
			assert.Equal(t, time.Second, time.Since(start))
		})
	})

	t.Run("returns at once for 2 calls when the burst is 2", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			limiter, err := NewLimiter(Config{
				Name:     "alpha-vantage",
				Metrics:  &recordingMetrics{},
				Settings: Settings{RequestsPerSecond: 1, Burst: 2},
			})
			require.NoError(t, err)

			start := time.Now()
			firstErr := limiter.Wait(context.Background())
			secondErr := limiter.Wait(context.Background())

			require.NoError(t, firstErr)
			require.NoError(t, secondErr)
			assert.Equal(t, time.Duration(0), time.Since(start))
		})
	})

	t.Run("returns the context error when the context ends during the wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			limiter, err := NewLimiter(Config{
				Name:     "alpha-vantage",
				Metrics:  &recordingMetrics{},
				Settings: Settings{RequestsPerSecond: 1, Burst: 1},
			})
			require.NoError(t, err)
			require.NoError(t, limiter.Wait(context.Background()))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(500*time.Millisecond, cancel)

			start := time.Now()
			err = limiter.Wait(ctx)

			assert.ErrorIs(t, err, context.Canceled)
			assert.EqualError(t, err, "wait for the rate limit: context canceled")
			assert.Equal(t, 500*time.Millisecond, time.Since(start))
		})
	})

	t.Run("returns an error at once when the wait would go past the context deadline", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			limiter, err := NewLimiter(Config{
				Name:     "alpha-vantage",
				Metrics:  &recordingMetrics{},
				Settings: Settings{RequestsPerSecond: 1, Burst: 1},
			})
			require.NoError(t, err)
			require.NoError(t, limiter.Wait(context.Background()))
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()

			start := time.Now()
			err = limiter.Wait(ctx)

			assert.ErrorContains(t, err, "wait for the rate limit: ")
			assert.Equal(t, time.Duration(0), time.Since(start))
		})
	})

	t.Run("records the name and the wait duration of each call", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			limiter, err := NewLimiter(Config{
				Name:     "alpha-vantage",
				Metrics:  metrics,
				Settings: Settings{RequestsPerSecond: 1, Burst: 1},
			})
			require.NoError(t, err)

			require.NoError(t, limiter.Wait(context.Background()))
			require.NoError(t, limiter.Wait(context.Background()))

			assert.Equal(t, []recordedWait{
				{name: "alpha-vantage", duration: 0},
				{name: "alpha-vantage", duration: time.Second},
			}, metrics.waits)
		})
	})

	t.Run("records no wait when the wait fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			limiter, err := NewLimiter(Config{
				Name:     "alpha-vantage",
				Metrics:  metrics,
				Settings: Settings{RequestsPerSecond: 1, Burst: 1},
			})
			require.NoError(t, err)
			require.NoError(t, limiter.Wait(context.Background()))
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			err = limiter.Wait(ctx)

			require.Error(t, err)
			assert.Len(t, metrics.waits, 1)
		})
	})
}
