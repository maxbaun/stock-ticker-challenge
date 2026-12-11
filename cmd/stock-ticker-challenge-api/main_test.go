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
	"stock-ticker-challenge/internal/config"
	"stock-ticker-challenge/internal/logging"
	"stock-ticker-challenge/internal/stockticker"
)

func TestRun(t *testing.T) {
	t.Run("starts the servers and returns nil when the context is canceled", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("API_PORT", "0")
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("SHUTDOWN_DELAY", "0s")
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
		t.Setenv("SHUTDOWN_DELAY", "soon")

		err := run(context.Background())

		assert.EqualError(t, err, `load config: failed to set field ShutdownDelay from env SHUTDOWN_DELAY: time: invalid duration "soon"`)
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
		t.Setenv("SHUTDOWN_DELAY", "0s")

		err = run(context.Background())

		assert.EqualError(t, err, fmt.Sprintf("api: http server listen error: listen tcp :%d: bind: address already in use", port))
	})

	t.Run("returns an error when the price refresh interval is 0", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("PRICE_REFRESH_INTERVAL", "0s")

		err := run(context.Background())

		assert.EqualError(t, err, "config: PRICE_REFRESH_INTERVAL must be more than 0")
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

	t.Run("returns an error when the API key is not set", func(t *testing.T) {
		t.Setenv("ALPHA_VANTAGE_API_KEY", "")
		t.Setenv("SYMBOL", "")
		t.Setenv("NDAYS", "")

		err := run(context.Background())

		assert.EqualError(t, err, "load config: ALPHA_VANTAGE_API_KEY is not set in the environment")
	})
}

func TestConfig(t *testing.T) {
	t.Run("loads with only the required settings", func(t *testing.T) {
		setRequiredEnvironment(t)
		var cfg Config

		err := config.LoadFromEnvironment(&cfg)

		require.NoError(t, err)
		assert.Equal(t, Config{
			APIPort:     "5000",
			HealthPort:  "5001",
			MetricsPort: "5002",

			ShutdownDelay: 5 * time.Second,

			AlphaVantage:         alphavantage.Settings{APIKey: "test-key", BaseURL: "https://www.alphavantage.co"},
			NumberOfDays:         7,
			PriceRefreshInterval: 2 * time.Hour,
			Symbol:               "MSFT",

			Log: logging.Settings{Format: "text", Level: "info"},
		}, cfg)
	})

	t.Run("uses MSFT and 7 days when SYMBOL and NDAYS are not set", func(t *testing.T) {
		t.Setenv("ALPHA_VANTAGE_API_KEY", "test-key")
		t.Setenv("SYMBOL", "")
		t.Setenv("NDAYS", "")
		var cfg Config

		err := config.LoadFromEnvironment(&cfg)

		require.NoError(t, err)
		assert.Equal(t, "MSFT", cfg.Symbol)
		assert.Equal(t, 7, cfg.NumberOfDays)
	})

	t.Run("loads each optional setting from its variable", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("ALPHA_VANTAGE_URL", "http://localhost:18080")
		t.Setenv("PRICE_REFRESH_INTERVAL", "30m")
		t.Setenv("SHUTDOWN_DELAY", "0s")
		var cfg Config

		err := config.LoadFromEnvironment(&cfg)

		require.NoError(t, err)
		assert.Equal(t, "http://localhost:18080", cfg.AlphaVantage.BaseURL)
		assert.Equal(t, 30*time.Minute, cfg.PriceRefreshInterval)
		assert.Equal(t, time.Duration(0), cfg.ShutdownDelay)
	})
}

func TestNewAlphaVantageConfig(t *testing.T) {
	t.Run("keeps prices in the cache for 2 refresh intervals", func(t *testing.T) {
		alphaVantage := newAlphaVantageConfig(alphavantage.Settings{}, 30*time.Minute)

		assert.Equal(t, time.Hour, alphaVantage.Cache.TimeToLive)
	})

	t.Run("gives the cache the price refresh interval", func(t *testing.T) {
		alphaVantage := newAlphaVantageConfig(alphavantage.Settings{}, 30*time.Minute)

		assert.Equal(t, 30*time.Minute, alphaVantage.Cache.RefreshInterval)
	})
}

func setRequiredEnvironment(t *testing.T) {
	t.Helper()

	t.Setenv("ALPHA_VANTAGE_API_KEY", "test-key")
	t.Setenv("SYMBOL", "MSFT")
	t.Setenv("NDAYS", "7")
}
