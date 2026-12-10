package alphavantage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/stockticker"
)

const DAILY_TIME_SERIES_BODY = `{
    "Meta Data": {
        "1. Information": "Daily Prices (open, high, low, close) and Volumes",
        "2. Symbol": "MSFT",
        "3. Last Refreshed": "2026-12-09",
        "4. Output Size": "Compact",
        "5. Time Zone": "US/Eastern"
    },
    "Time Series (Daily)": {
        "2026-12-09": {
            "1. open": "418.2000",
            "2. high": "421.9900",
            "3. low": "417.5000",
            "4. close": "420.5500",
            "5. volume": "18234567"
        },
        "2026-12-08": {
            "1. open": "419.0000",
            "2. high": "420.1000",
            "3. low": "416.8000",
            "4. close": "418.1000",
            "5. volume": "17654321"
        }
    }
}`

func TestClient_DailyCloses(t *testing.T) {
	t.Run("sends GET /query with the function, the output size, the symbol and the API key", func(t *testing.T) {
		var method, path string
		var query url.Values
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			method, path, query = request.Method, request.URL.Path, request.URL.Query()
			_, _ = response.Write([]byte(DAILY_TIME_SERIES_BODY))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		require.NoError(t, err)
		assert.Equal(t, http.MethodGet, method)
		assert.Equal(t, "/query", path)
		assert.Equal(t, url.Values{
			"apikey":     {"test-key"},
			"function":   {"TIME_SERIES_DAILY"},
			"outputsize": {"compact"},
			"symbol":     {"MSFT"},
		}, query)
	})

	t.Run("returns one close for each row, with the date and the closing price", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(DAILY_TIME_SERIES_BODY))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		closes, err := NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		require.NoError(t, err)
		assert.ElementsMatch(t, []stockticker.DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
			{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
		}, closes)
	})

	t.Run("returns ErrRequestRejected for an Information body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{"Information": "Thank you for using Alpha Vantage! Please consider spreading out your free API requests more sparingly (1 request per second). You may subscribe to any of the premium plans at https://www.alphavantage.co/premium/ to lift the free key rate limit (25 requests per day), raise the per-second burst limit, and instantly unlock all premium endpoints"}`))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.ErrorIs(t, err, ErrRequestRejected)
	})

	t.Run("returns ErrRequestRejected for a Note body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{"Note": "Thank you for using Alpha Vantage! Our standard API call frequency is 5 calls per minute and 500 calls per day."}`))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.ErrorIs(t, err, ErrRequestRejected)
	})

	t.Run("returns ErrRateLimited with the text of Alpha Vantage for a 429", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusTooManyRequests)
			_, _ = response.Write([]byte(RATE_LIMIT_INFORMATION_BODY))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.ErrorIs(t, err, ErrRateLimited)
		assert.ErrorIs(t, err, ErrRequestRejected)
		assert.True(t, strings.HasPrefix(err.Error(), "Alpha Vantage rejected the request: rate limited: Thank you for using Alpha Vantage!"), err.Error())
		assert.NotContains(t, err.Error(), "test-key")
	})

	t.Run("removes the API key from the text of Alpha Vantage", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusTooManyRequests)
			_, _ = response.Write([]byte(`{"Information": "We have detected your API key as test-key and our standard API rate limit is 25 requests per day."}`))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.ErrorIs(t, err, ErrRateLimited)
		assert.EqualError(t, err, "Alpha Vantage rejected the request: rate limited: We have detected your API key as <api-key> and our standard API rate limit is 25 requests per day.")
	})

	t.Run("returns ErrRequestRejected with the text of Alpha Vantage for other Information", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(PREMIUM_INFORMATION_BODY))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.ErrorIs(t, err, ErrRequestRejected)
		assert.NotErrorIs(t, err, ErrRateLimited)
		assert.Contains(t, err.Error(), "This is a premium endpoint")
	})

	t.Run("returns ErrSymbolNotFound for an Error Message body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{"Error Message": "Invalid API call. Please retry or visit the documentation (https://www.alphavantage.co/documentation/) for TIME_SERIES_DAILY."}`))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("NOSUCH")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.ErrorIs(t, err, stockticker.ErrSymbolNotFound)
	})

	t.Run("returns ErrSymbolNotFound for an empty time series", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{"Meta Data": {}, "Time Series (Daily)": {}}`))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.ErrorIs(t, err, stockticker.ErrSymbolNotFound)
	})

	t.Run("returns an error for a closing price that is not a number", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{"Time Series (Daily)": {"2026-12-09": {"4. close": "abc"}}}`))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.EqualError(t, err, `decode the Alpha Vantage response: close of 2026-12-09: strconv.ParseFloat: parsing "abc": invalid syntax`)
	})

	t.Run("returns an error for a date that is not valid", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{"Time Series (Daily)": {"09-12-2026": {"4. close": "420.5500"}}}`))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.EqualError(t, err, `decode the Alpha Vantage response: date "09-12-2026": parsing time "09-12-2026" as "2006-01-02": cannot parse "09-12-2026" as "2006"`)
	})

	t.Run("returns an error for a body that is more than the maximum size", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(strings.Repeat(" ", MAXIMUM_RESPONSE_BYTES+1)))
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.EqualError(t, err, "the Alpha Vantage response is more than 1048576 bytes")
	})

	t.Run("returns an error with the status for a status that is not 200", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		assert.EqualError(t, err, "Alpha Vantage returned status 500")
	})

	t.Run("returns an error without the API key when the request fails", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {}))
		server.Close()
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", &recordingMetrics{}).DailyCloses(context.Background(), symbol)

		require.Error(t, err)
		assert.True(t, strings.HasPrefix(err.Error(), "send request to Alpha Vantage: "), err.Error())
		assert.NotContains(t, err.Error(), "test-key")
	})
}

func TestClient_DailyCloses_Metrics(t *testing.T) {
	t.Run("counts a response with closes as succeeded", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(DAILY_TIME_SERIES_BODY))
		}))
		defer server.Close()
		metrics := &recordingMetrics{}
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", metrics).DailyCloses(context.Background(), symbol)

		require.NoError(t, err)
		assert.Equal(t, []string{"ResponseSucceeded alpha-vantage"}, metrics.calls)
	})

	t.Run("counts an Information body as rejected", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{"Information": "Thank you for using Alpha Vantage! Please consider spreading out your free API requests more sparingly (1 request per second)."}`))
		}))
		defer server.Close()
		metrics := &recordingMetrics{}
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", metrics).DailyCloses(context.Background(), symbol)

		require.ErrorIs(t, err, ErrRequestRejected)
		assert.Equal(t, []string{"ResponseRejected alpha-vantage"}, metrics.calls)
	})

	t.Run("counts an Error Message body as symbol not found", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{"Error Message": "Invalid API call. Please retry or visit the documentation (https://www.alphavantage.co/documentation/) for TIME_SERIES_DAILY."}`))
		}))
		defer server.Close()
		metrics := &recordingMetrics{}
		symbol, err := stockticker.ParseSymbol("NOSUCH")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", metrics).DailyCloses(context.Background(), symbol)

		require.ErrorIs(t, err, stockticker.ErrSymbolNotFound)
		assert.Equal(t, []string{"SymbolNotFound alpha-vantage"}, metrics.calls)
	})

	t.Run("counts a body that does not decode as not valid", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{"Time Series (Daily)": {"2026-12-09": {"4. close": "abc"}}}`))
		}))
		defer server.Close()
		metrics := &recordingMetrics{}
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", metrics).DailyCloses(context.Background(), symbol)

		require.Error(t, err)
		assert.Equal(t, []string{"ResponseNotValid alpha-vantage"}, metrics.calls)
	})

	t.Run("counts a body that is more than the maximum size as not valid", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(strings.Repeat(" ", MAXIMUM_RESPONSE_BYTES+1)))
		}))
		defer server.Close()
		metrics := &recordingMetrics{}
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", metrics).DailyCloses(context.Background(), symbol)

		require.Error(t, err)
		assert.Equal(t, []string{"ResponseNotValid alpha-vantage"}, metrics.calls)
	})

	t.Run("counts a 429 with a rate-limit body as rejected", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusTooManyRequests)
			_, _ = response.Write([]byte(RATE_LIMIT_INFORMATION_BODY))
		}))
		defer server.Close()
		metrics := &recordingMetrics{}
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", metrics).DailyCloses(context.Background(), symbol)

		require.ErrorIs(t, err, ErrRateLimited)
		assert.Equal(t, []string{"ResponseRejected alpha-vantage"}, metrics.calls)
	})

	t.Run("does not count a status that is not 200", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()
		metrics := &recordingMetrics{}
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", metrics).DailyCloses(context.Background(), symbol)

		require.Error(t, err)
		assert.Empty(t, metrics.calls)
	})

	t.Run("does not count a request that gets no response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {}))
		server.Close()
		metrics := &recordingMetrics{}
		symbol, err := stockticker.ParseSymbol("MSFT")
		require.NoError(t, err)

		_, err = NewClient(server.Client(), server.URL, "test-key", metrics).DailyCloses(context.Background(), symbol)

		require.Error(t, err)
		assert.Empty(t, metrics.calls)
	})
}
