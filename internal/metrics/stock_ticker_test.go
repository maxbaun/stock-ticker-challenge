package metrics

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestStockTicker_PriceServed(t *testing.T) {
	t.Run("sets the age of the newest close of the symbol", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.StockTicker().PriceServed("MSFT", 48*time.Hour)

		expected := `
			# HELP stock_price_age_seconds Time since the date of the newest close in the last response, by symbol.
			# TYPE stock_price_age_seconds gauge
			stock_price_age_seconds{symbol="MSFT"} 172800
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "stock_price_age_seconds")
		assert.NoError(t, err)
	})

	t.Run("keeps the last age of each symbol", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.StockTicker().PriceServed("MSFT", 48*time.Hour)
		metrics.StockTicker().PriceServed("MSFT", time.Hour)

		expected := `
			# HELP stock_price_age_seconds Time since the date of the newest close in the last response, by symbol.
			# TYPE stock_price_age_seconds gauge
			stock_price_age_seconds{symbol="MSFT"} 3600
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "stock_price_age_seconds")
		assert.NoError(t, err)
	})
}
