package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	REFRESH_RESULT_FAILED    = "failed"
	REFRESH_RESULT_SUCCEEDED = "succeeded"
)

type PriceRefresh struct {
	lastPassCompleted prometheus.Gauge
	refreshes         *prometheus.CounterVec
}

func (metrics *Metrics) PriceRefresh() *PriceRefresh {
	return metrics.priceRefresh
}

func newPriceRefresh(registry *prometheus.Registry) *PriceRefresh {
	return &PriceRefresh{
		lastPassCompleted: promauto.With(registry).NewGauge(prometheus.GaugeOpts{
			Name: "price_refresh_last_pass_timestamp_seconds",
			Help: "Unix time when the last refresh pass of all symbols ended.",
		}),
		refreshes: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "price_refreshes_total",
			Help: "Background refreshes of one symbol, by result.",
		}, []string{"result"}),
	}
}

func (priceRefresh *PriceRefresh) RefreshSucceeded() {
	priceRefresh.refreshes.WithLabelValues(REFRESH_RESULT_SUCCEEDED).Inc()
}

func (priceRefresh *PriceRefresh) RefreshFailed() {
	priceRefresh.refreshes.WithLabelValues(REFRESH_RESULT_FAILED).Inc()
}

func (priceRefresh *PriceRefresh) RefreshPassCompleted(completedAt time.Time) {
	priceRefresh.lastPassCompleted.Set(float64(completedAt.Unix()))
}
