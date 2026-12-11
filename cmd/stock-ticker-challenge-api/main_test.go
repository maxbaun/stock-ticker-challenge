package main

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/alphavantage"
	"stock-ticker-challenge/internal/cache"
	"stock-ticker-challenge/internal/cache/memorystore"
	"stock-ticker-challenge/internal/config"
	"stock-ticker-challenge/internal/httplimit"
	"stock-ticker-challenge/internal/httpretry"
	"stock-ticker-challenge/internal/stockticker"
)

func TestRun(t *testing.T) {
	t.Run("starts the servers and returns nil when the context is canceled", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("API_PORT", "0")
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("ENDPOINT_REMOVAL_DELAY", "0s")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := run(ctx)

		assert.NoError(t, err)
	})

	t.Run("returns an error when a setting is not valid", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("API_PORT", "0")
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("ENDPOINT_REMOVAL_DELAY", "soon")

		err := run(context.Background())

		assert.EqualError(t, err, `load config: failed to set field EndpointRemovalDelay from env ENDPOINT_REMOVAL_DELAY: time: invalid duration "soon"`)
	})

	t.Run("returns an error when the log level is unknown", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("API_PORT", "0")
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("LOG_LEVEL", "loud")

		err := run(context.Background())

		assert.EqualError(t, err, `log config: unknown log level "loud": use debug, info, warn or error`)
	})

	t.Run("returns an error that names the server when its port is in use", func(t *testing.T) {
		listener, err := net.Listen("tcp", ":0")
		require.NoError(t, err)
		defer listener.Close()
		port := listener.Addr().(*net.TCPAddr).Port
		setRequiredEnvironment(t)
		t.Setenv("API_PORT", fmt.Sprint(port))
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("ENDPOINT_REMOVAL_DELAY", "0s")

		err = run(context.Background())

		assert.EqualError(t, err, fmt.Sprintf("api: http server listen error: listen tcp :%d: bind: address already in use", port))
	})

	t.Run("starts with the cache off", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("API_PORT", "0")
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("ENDPOINT_REMOVAL_DELAY", "0s")
		t.Setenv("ALPHA_VANTAGE_CACHE_ENABLED", "false")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := run(ctx)

		assert.NoError(t, err)
	})

	t.Run("starts with the price refresher", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("API_PORT", "0")
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("ENDPOINT_REMOVAL_DELAY", "0s")
		t.Setenv("ALPHA_VANTAGE_CACHE_REFRESH_INTERVAL", "30m")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := run(ctx)

		assert.NoError(t, err)
	})

	t.Run("returns an error when the refresh interval is not less than the time to live", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("ALPHA_VANTAGE_CACHE_REFRESH_INTERVAL", "1h")

		err := run(context.Background())

		assert.EqualError(t, err, "config: ALPHA_VANTAGE_CACHE_REFRESH_INTERVAL must be less than ALPHA_VANTAGE_CACHE_TIME_TO_LIVE")
	})

	t.Run("returns an error when the refresh interval is set and the cache is off", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("ALPHA_VANTAGE_CACHE_REFRESH_INTERVAL", "30m")
		t.Setenv("ALPHA_VANTAGE_CACHE_ENABLED", "false")

		err := run(context.Background())

		assert.EqualError(t, err, "config: ALPHA_VANTAGE_CACHE_REFRESH_INTERVAL needs ALPHA_VANTAGE_CACHE_ENABLED=true")
	})

	t.Run("returns an error when the timeouts do not fit inside each other", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT", "20s")

		err := run(context.Background())

		assert.EqualError(t, err, "config: HTTP_SERVER_WRITE_TIMEOUT (15s) must be more than ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT (20s)")
	})

	t.Run("returns an error when SYMBOL is not valid", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("SYMBOL", "MSFT&apikey=x")

		err := run(context.Background())

		assert.ErrorIs(t, err, stockticker.ErrInvalidSymbol)
		assert.ErrorContains(t, err, "config: SYMBOL: ")
	})

	t.Run("returns an error when NDAYS is more than 100", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("NDAYS", "101")

		err := run(context.Background())

		assert.EqualError(t, err, "config: NDAYS: the number of days is not valid: it must be from 1 to 100, but it is 101")
	})

	t.Run("returns an error that names each required setting that is not set", func(t *testing.T) {
		t.Setenv("ALPHA_VANTAGE_API_KEY", "")
		t.Setenv("SYMBOL", "")
		t.Setenv("NDAYS", "")

		err := run(context.Background())

		assert.EqualError(t, err, "load config: ALPHA_VANTAGE_API_KEY is not set in the environment\n"+
			"NDAYS is not set in the environment\n"+
			"SYMBOL is not set in the environment")
	})
}

func TestConfig(t *testing.T) {
	t.Run("loads with only the required settings, with the cache on and a time to live of 1 hour", func(t *testing.T) {
		setRequiredEnvironment(t)
		var cfg Config

		err := config.LoadFromEnvironment(&cfg)

		require.NoError(t, err)
		assert.Equal(t, "MSFT", cfg.Symbol)
		assert.Equal(t, 7, cfg.NumberOfDays)
		assert.Equal(t, time.Minute, cfg.ResponseMaxAge)
		assert.Equal(t, alphaVantageConfig{
			Cache: cache.Settings{
				LoadTimeout:  12 * time.Second,
				StoreTimeout: time.Second,
				TimeToLive:   time.Hour,
			},
			CacheEnabled: true,
			CacheStore:   memorystore.Settings{MaximumEntries: 1000},
			Client: alphavantage.Settings{
				APIKey:  "test-key",
				BaseURL: "https://www.alphavantage.co",
			},
			RateLimit: httplimit.Settings{Burst: 1, RequestsPerSecond: 1},
			Retry: httpretry.Settings{
				AttemptTimeout:          3 * time.Second,
				InitialBackoff:          200 * time.Millisecond,
				Jitter:                  0.2,
				MaximumAttempts:         3,
				MaximumBackoff:          2 * time.Second,
				MaximumDrainedBodyBytes: 65536,
			},
		}, cfg.AlphaVantage)
	})

	t.Run("loads the cache and the cache store settings under the same CACHE_ prefix", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("ALPHA_VANTAGE_CACHE_TIME_TO_LIVE", "30m")
		t.Setenv("ALPHA_VANTAGE_CACHE_MAXIMUM_ENTRIES", "50")
		var cfg Config

		err := config.LoadFromEnvironment(&cfg)

		require.NoError(t, err)
		assert.Equal(t, 30*time.Minute, cfg.AlphaVantage.Cache.TimeToLive)
		assert.Equal(t, 50, cfg.AlphaVantage.CacheStore.MaximumEntries)
	})
}

func setRequiredEnvironment(t *testing.T) {
	t.Helper()

	t.Setenv("ALPHA_VANTAGE_API_KEY", "test-key")
	t.Setenv("SYMBOL", "MSFT")
	t.Setenv("NDAYS", "7")
}
