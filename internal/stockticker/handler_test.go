package stockticker

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const MSFT_SEVEN_DAYS_BODY = `{
  "results": [
    {
      "symbol": "MSFT",
      "as_of": "2026-12-09",
      "number_of_days": 7,
      "average_closing_price": 419.4214,
      "daily_closes": [
        {"date": "2026-12-09", "closing_price": 420.55},
        {"date": "2026-12-08", "closing_price": 418.1},
        {"date": "2026-12-05", "closing_price": 421.3},
        {"date": "2026-12-04", "closing_price": 419.75},
        {"date": "2026-12-03", "closing_price": 422},
        {"date": "2026-12-02", "closing_price": 417.85},
        {"date": "2026-12-01", "closing_price": 416.4}
      ]
    }
  ]
}`

func TestHandler(t *testing.T) {
	t.Run("returns 200 and the newest 7 closes with their average as JSON", func(t *testing.T) {
		reader := &fakePriceReader{closes: eightMSFTCloses()}

		response := serveStockTicker(t, reader, &recordingHandlerMetrics{}, &recordingLogger{})

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
		assert.JSONEq(t, MSFT_SEVEN_DAYS_BODY, response.Body.String())
	})

	t.Run("sets Cache-Control to public with the response maximum age on a 200", func(t *testing.T) {
		reader := &fakePriceReader{closes: eightMSFTCloses()}

		response := serveStockTicker(t, reader, &recordingHandlerMetrics{}, &recordingLogger{})

		assert.Equal(t, "public, max-age=60", response.Header().Get("Cache-Control"))
	})

	t.Run("returns as_of as the date of the newest close", func(t *testing.T) {
		reader := &fakePriceReader{closes: []DailyClose{
			{Date: time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC), ClosingPrice: 421.30},
			{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
		}}

		response := serveStockTicker(t, reader, &recordingHandlerMetrics{}, &recordingLogger{})

		assert.Contains(t, response.Body.String(), `"as_of":"2026-12-08"`)
	})

	t.Run("records the age of the newest close on a 200", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingHandlerMetrics{}
			reader := &fakePriceReader{closes: []DailyClose{
				{Date: time.Now().Add(-48 * time.Hour), ClosingPrice: 420.55},
			}}

			serveStockTicker(t, reader, metrics, &recordingLogger{})

			assert.Equal(t, []recordedPrice{{symbol: "MSFT", age: 48 * time.Hour}}, metrics.prices)
		})
	})

	t.Run("returns 404 with no-store when the reader returns ErrSymbolNotFound", func(t *testing.T) {
		reader := &fakePriceReader{err: ErrSymbolNotFound}

		response := serveStockTicker(t, reader, &recordingHandlerMetrics{}, &recordingLogger{})

		assert.Equal(t, http.StatusNotFound, response.Code)
		assert.Equal(t, "the symbol does not exist\n", response.Body.String())
		assert.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	})

	t.Run("returns 503 with the fixed message and no-store when the reader fails", func(t *testing.T) {
		reader := &fakePriceReader{err: errors.New("Alpha Vantage returned status 500")}

		response := serveStockTicker(t, reader, &recordingHandlerMetrics{}, &recordingLogger{})

		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.Equal(t, "the stock prices are not available\n", response.Body.String())
		assert.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	})

	t.Run("does not write the error text in the 503 body", func(t *testing.T) {
		reader := &fakePriceReader{err: errors.New("Alpha Vantage returned status 500")}

		response := serveStockTicker(t, reader, &recordingHandlerMetrics{}, &recordingLogger{})

		assert.NotContains(t, response.Body.String(), "Alpha Vantage")
	})

	t.Run("logs the error once at error level when the reader fails", func(t *testing.T) {
		logger := &recordingLogger{}
		reader := &fakePriceReader{err: errors.New("Alpha Vantage returned status 500")}

		serveStockTicker(t, reader, &recordingHandlerMetrics{}, logger)

		assert.Equal(t, []string{"stock prices not available symbol=MSFT error=read daily closes of MSFT: Alpha Vantage returned status 500"}, logger.errors)
	})

	t.Run("records no age when the reader fails", func(t *testing.T) {
		metrics := &recordingHandlerMetrics{}
		reader := &fakePriceReader{err: errors.New("Alpha Vantage returned status 500")}

		serveStockTicker(t, reader, metrics, &recordingLogger{})

		assert.Empty(t, metrics.prices)
	})
}

func serveStockTicker(t *testing.T, reader PriceReader, metrics *recordingHandlerMetrics, logger *recordingLogger) *httptest.ResponseRecorder {
	t.Helper()

	symbol, err := ParseSymbol("MSFT")
	require.NoError(t, err)
	days, err := NewNumberOfDays(7, 100)
	require.NoError(t, err)

	mux := http.NewServeMux()
	mux.Handle("GET /stock-ticker", NewHandler(HandlerConfig{
		Days:           days,
		Logger:         logger,
		Metrics:        metrics,
		ResponseMaxAge: time.Minute,
		Service:        NewService(reader),
		Symbol:         symbol,
	}))
	response := httptest.NewRecorder()

	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/stock-ticker", nil))

	return response
}

func eightMSFTCloses() []DailyClose {
	return []DailyClose{
		{Date: time.Date(2026, time.December, 2, 0, 0, 0, 0, time.UTC), ClosingPrice: 417.85},
		{Date: time.Date(2026, time.November, 28, 0, 0, 0, 0, time.UTC), ClosingPrice: 415.00},
		{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		{Date: time.Date(2026, time.December, 4, 0, 0, 0, 0, time.UTC), ClosingPrice: 419.75},
		{Date: time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC), ClosingPrice: 416.40},
		{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
		{Date: time.Date(2026, time.December, 3, 0, 0, 0, 0, time.UTC), ClosingPrice: 422.00},
		{Date: time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC), ClosingPrice: 421.30},
	}
}
