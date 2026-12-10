package metrics

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestPriceRefresh(t *testing.T) {
	t.Run("counts refreshes by result", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.PriceRefresh().RefreshSucceeded()
		metrics.PriceRefresh().RefreshSucceeded()
		metrics.PriceRefresh().RefreshFailed()

		expected := `
			# HELP price_refreshes_total Background refreshes of one symbol, by result.
			# TYPE price_refreshes_total counter
			price_refreshes_total{result="failed"} 1
			price_refreshes_total{result="succeeded"} 2
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "price_refreshes_total")
		assert.NoError(t, err)
	})

	t.Run("sets the time when the last pass ended", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.PriceRefresh().RefreshPassCompleted(time.Unix(1_765_400_000, 0))

		expected := `
			# HELP price_refresh_last_pass_timestamp_seconds Unix time when the last refresh pass of all symbols ended.
			# TYPE price_refresh_last_pass_timestamp_seconds gauge
			price_refresh_last_pass_timestamp_seconds 1.7654e+09
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "price_refresh_last_pass_timestamp_seconds")
		assert.NoError(t, err)
	})
}
