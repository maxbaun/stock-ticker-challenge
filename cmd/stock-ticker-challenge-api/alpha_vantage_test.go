package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/alphavantage"
	"stock-ticker-challenge/internal/config"
	"stock-ticker-challenge/internal/metrics"
	"stock-ticker-challenge/internal/stockticker"
)

const RATE_LIMIT_BODY = `{"Information": "Thank you for using Alpha Vantage! Please consider spreading out your free API requests more sparingly (1 request per second). You may subscribe to any of the premium plans at https://www.alphavantage.co/premium/ to lift the free key rate limit (25 requests per day), raise the per-second burst limit, and instantly unlock all premium endpoints"}`

const DAILY_QUOTA_BODY = `{"Information": "We have detected your API key as test-key and our standard API rate limit is 25 requests per day. Please subscribe to any of the premium plans at https://www.alphavantage.co/premium/ to instantly remove all daily rate limits."}`

const PRICES_BODY = `{"Time Series (Daily)": {"2026-12-09": {"4. close": "420.5500"}}}`

func newTestAlphaVantageClient(t *testing.T, bodies ...string) (*alphavantage.Client, *atomic.Int32) {
	t.Helper()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		call := int(calls.Add(1)) - 1
		_, _ = response.Write([]byte(bodies[min(call, len(bodies)-1)]))
	}))
	t.Cleanup(server.Close)

	setRequiredEnvironment(t)
	t.Setenv("ALPHA_VANTAGE_BASE_URL", server.URL)
	t.Setenv("ALPHA_VANTAGE_RATE_LIMIT_REQUESTS_PER_SECOND", "1000")
	t.Setenv("ALPHA_VANTAGE_RETRY_INITIAL_BACKOFF", "1ms")
	var cfg Config
	require.NoError(t, config.LoadFromEnvironment(&cfg))

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	client, err := newAlphaVantageClient(cfg.AlphaVantage, logger, metrics.New(logger))
	require.NoError(t, err)

	return client, &calls
}

func TestNewAlphaVantageClient(t *testing.T) {
	symbol, err := stockticker.ParseSymbol("MSFT")
	require.NoError(t, err)

	t.Run("retries a rate limit in a 200 body and returns the prices of the next attempt", func(t *testing.T) {
		client, calls := newTestAlphaVantageClient(t, RATE_LIMIT_BODY, PRICES_BODY)

		closes, err := client.DailyCloses(context.Background(), symbol)

		require.NoError(t, err)
		assert.Len(t, closes, 1)
		assert.Equal(t, int32(2), calls.Load())
	})

	t.Run("returns ErrRateLimited without the API key after the last attempt", func(t *testing.T) {
		client, calls := newTestAlphaVantageClient(t, DAILY_QUOTA_BODY)

		_, err := client.DailyCloses(context.Background(), symbol)

		assert.ErrorIs(t, err, alphavantage.ErrRateLimited)
		assert.NotContains(t, err.Error(), "test-key")
		assert.Equal(t, int32(3), calls.Load())
	})
}
