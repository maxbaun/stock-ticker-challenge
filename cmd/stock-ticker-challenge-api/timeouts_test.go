package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"stock-ticker-challenge/internal/alphavantage"
)

func TestTimeouts(t *testing.T) {
	alphaVantage := newAlphaVantageConfig(alphavantage.Settings{}, 2*time.Hour)

	t.Run("the cache load timeout is more than the worst case of the retries", func(t *testing.T) {
		assert.Greater(t, alphaVantage.Cache.LoadTimeout, alphaVantage.Retry.WorstCaseDuration())
	})

	t.Run("the write timeout is more than the cache load timeout", func(t *testing.T) {
		assert.Greater(t, httpServerSettings.WriteTimeout, alphaVantage.Cache.LoadTimeout)
	})

	t.Run("the request completion timeout is not less than the write timeout", func(t *testing.T) {
		assert.GreaterOrEqual(t, time.Duration(REQUEST_COMPLETION_TIMEOUT), httpServerSettings.WriteTimeout)
	})
}
