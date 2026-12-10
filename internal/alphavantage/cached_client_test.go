package alphavantage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/cache"
	"stock-ticker-challenge/internal/cache/memorystore"
	"stock-ticker-challenge/internal/stockticker"
)

var (
	_ stockticker.PriceReader                  = (*Client)(nil)
	_ stockticker.PriceReader                  = (*CachedClient)(nil)
	_ DailyClosesCache                         = (*cache.ReadThrough[[]stockticker.DailyClose])(nil)
	_ cache.LoadFunc[[]stockticker.DailyClose] = LoadDailyCloses(nil)
)

func TestCachedClient_DailyCloses(t *testing.T) {
	t.Run("returns the closes of the load on a miss", func(t *testing.T) {
		loader := &fakeDailyCloseLoader{closes: []stockticker.DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}}
		cached := newTestCachedClient(t, loader)
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		closes, err := cached.DailyCloses(context.Background(), symbol)

		require.NoError(t, err)
		assert.Equal(t, []stockticker.DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}, closes)
	})

	t.Run("does not call the load again on a hit", func(t *testing.T) {
		loader := &fakeDailyCloseLoader{closes: []stockticker.DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}}
		cached := newTestCachedClient(t, loader)
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)
		_, err = cached.DailyCloses(context.Background(), symbol)
		require.NoError(t, err)

		closes, err := cached.DailyCloses(context.Background(), symbol)

		require.NoError(t, err)
		assert.Len(t, closes, 1)
		assert.Equal(t, []string{"MSFT"}, loader.loadedKeys())
	})

	t.Run("uses the key MSFT for the symbol msft", func(t *testing.T) {
		loader := &fakeDailyCloseLoader{closes: []stockticker.DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}}
		cached := newTestCachedClient(t, loader)
		symbol, err := stockticker.ParseSymbol("msft")
		require.NoError(t, err)

		_, err = cached.DailyCloses(context.Background(), symbol)

		require.NoError(t, err)
		assert.Equal(t, []string{"MSFT"}, loader.loadedKeys())
	})

	t.Run("returns the error of the load, and does not store it", func(t *testing.T) {
		loader := &fakeDailyCloseLoader{err: ErrRequestRejected}
		cached := newTestCachedClient(t, loader)
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, firstErr := cached.DailyCloses(context.Background(), symbol)
		_, secondErr := cached.DailyCloses(context.Background(), symbol)

		assert.ErrorIs(t, firstErr, ErrRequestRejected)
		assert.ErrorIs(t, secondErr, ErrRequestRejected)
		assert.Equal(t, []string{"MSFT", "MSFT"}, loader.loadedKeys())
	})
}

func TestCachedClient_Refresh(t *testing.T) {
	t.Run("calls the load for the key of the symbol", func(t *testing.T) {
		loader := &fakeDailyCloseLoader{closes: []stockticker.DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}}
		cached := newTestCachedClient(t, loader)
		symbol, err := stockticker.ParseSymbol("msft")
		require.NoError(t, err)

		err = cached.Refresh(context.Background(), symbol)

		require.NoError(t, err)
		assert.Equal(t, []string{"MSFT"}, loader.loadedKeys())
	})

	t.Run("stores the closes, so the next read is a hit", func(t *testing.T) {
		loader := &fakeDailyCloseLoader{closes: []stockticker.DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}}
		cached := newTestCachedClient(t, loader)
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)
		require.NoError(t, cached.Refresh(context.Background(), symbol))

		closes, err := cached.DailyCloses(context.Background(), symbol)

		require.NoError(t, err)
		assert.Len(t, closes, 1)
		assert.Equal(t, []string{"MSFT"}, loader.loadedKeys())
	})

	t.Run("returns the error of the load", func(t *testing.T) {
		loader := &fakeDailyCloseLoader{err: ErrRequestRejected}
		cached := newTestCachedClient(t, loader)
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		err = cached.Refresh(context.Background(), symbol)

		assert.ErrorIs(t, err, ErrRequestRejected)
	})
}

func TestLoadDailyCloses(t *testing.T) {
	t.Run("calls the client with the symbol of the key", func(t *testing.T) {
		var symbol string
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			symbol = request.URL.Query().Get("symbol")
			_, _ = response.Write([]byte(DAILY_TIME_SERIES_BODY))
		}))
		defer server.Close()
		load := LoadDailyCloses(NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}))

		closes, err := load(context.Background(), "MSFT")

		require.NoError(t, err)
		assert.Len(t, closes, 2)
		assert.Equal(t, "MSFT", symbol)
	})

	t.Run("returns ErrInvalidSymbol and sends no request for a key that is not a symbol", func(t *testing.T) {
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			requests++
		}))
		defer server.Close()
		load := LoadDailyCloses(NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}))

		_, err := load(context.Background(), "MSFT&apikey=x")

		assert.ErrorIs(t, err, stockticker.ErrInvalidSymbol)
		assert.Equal(t, 0, requests)
	})
}

func newTestCachedClient(t *testing.T, loader *fakeDailyCloseLoader) *CachedClient {
	t.Helper()

	store, err := memorystore.New[[]stockticker.DailyClose](memorystore.Config{
		Name:     UPSTREAM_NAME,
		Settings: memorystore.Settings{MaximumEntries: 10},
		Logger:   discardLogger{},
		Metrics:  discardCacheMetrics{},
	})
	require.NoError(t, err)

	readThrough, err := cache.NewReadThrough(cache.Config{
		Name: UPSTREAM_NAME,
		Settings: cache.Settings{
			TimeToLive:   time.Hour,
			LoadTimeout:  time.Second,
			StoreTimeout: time.Second,
		},
		Logger:  discardLogger{},
		Metrics: discardCacheMetrics{},
	}, store, loader.load)
	require.NoError(t, err)

	return NewCachedClient(readThrough)
}
