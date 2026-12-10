package alphavantage

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const RATE_LIMIT_INFORMATION_BODY = `{"Information": "Thank you for using Alpha Vantage! Please consider spreading out your free API requests more sparingly (1 request per second). You may subscribe to any of the premium plans at https://www.alphavantage.co/premium/ to lift the free key rate limit (25 requests per day), raise the per-second burst limit, and instantly unlock all premium endpoints"}`

const PREMIUM_INFORMATION_BODY = `{"Information": "Thank you for using Alpha Vantage! This is a premium endpoint. You may subscribe to any of the premium plans at https://www.alphavantage.co/premium/ to instantly unlock all premium endpoints"}`

type roundTripFunc func(request *http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

func respondWith(status int, body string) roundTripFunc {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func roundTrip(t *testing.T, next http.RoundTripper) (*http.Response, string) {
	t.Helper()

	request, err := http.NewRequest(http.MethodGet, "http://alpha-vantage.test/query", nil)
	require.NoError(t, err)

	response, err := NewRateLimitTransport(next).RoundTrip(request)
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	return response, string(body)
}

func TestRateLimitTransport(t *testing.T) {
	t.Run("changes a 200 with the rate-limit Information to 429", func(t *testing.T) {
		response, body := roundTrip(t, respondWith(http.StatusOK, RATE_LIMIT_INFORMATION_BODY))

		assert.Equal(t, http.StatusTooManyRequests, response.StatusCode)
		assert.Equal(t, RATE_LIMIT_INFORMATION_BODY, body)
	})

	t.Run("changes a 200 with the daily-quota Information to 429", func(t *testing.T) {
		response, _ := roundTrip(t, respondWith(http.StatusOK, `{"Information": "We have detected your API key as test-key and our standard API rate limit is 25 requests per day."}`))

		assert.Equal(t, http.StatusTooManyRequests, response.StatusCode)
	})

	t.Run("changes a 200 with a Note to 429", func(t *testing.T) {
		response, _ := roundTrip(t, respondWith(http.StatusOK, `{"Note": "Our standard API call frequency is 5 calls per minute."}`))

		assert.Equal(t, http.StatusTooManyRequests, response.StatusCode)
	})

	t.Run("keeps a 200 with Information that is not about the rate limit", func(t *testing.T) {
		response, _ := roundTrip(t, respondWith(http.StatusOK, PREMIUM_INFORMATION_BODY))

		assert.Equal(t, http.StatusOK, response.StatusCode)
	})

	t.Run("keeps a 200 with prices, and the caller can read the full body", func(t *testing.T) {
		response, body := roundTrip(t, respondWith(http.StatusOK, DAILY_TIME_SERIES_BODY))

		assert.Equal(t, http.StatusOK, response.StatusCode)
		assert.Equal(t, DAILY_TIME_SERIES_BODY, body)
	})

	t.Run("keeps a response that is not 200", func(t *testing.T) {
		response, body := roundTrip(t, respondWith(http.StatusInternalServerError, RATE_LIMIT_INFORMATION_BODY))

		assert.Equal(t, http.StatusInternalServerError, response.StatusCode)
		assert.Equal(t, RATE_LIMIT_INFORMATION_BODY, body)
	})

	t.Run("returns the error of the next transport", func(t *testing.T) {
		failure := errors.New("connection refused")
		request, err := http.NewRequest(http.MethodGet, "http://alpha-vantage.test/query", nil)
		require.NoError(t, err)

		_, err = NewRateLimitTransport(roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, failure
		})).RoundTrip(request)

		assert.ErrorIs(t, err, failure)
	})
}
