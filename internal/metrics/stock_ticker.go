package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type StockTicker struct {
	priceAge *prometheus.GaugeVec
}

func (metrics *Metrics) StockTicker() *StockTicker {
	return metrics.stockTicker
}

func newStockTicker(registry *prometheus.Registry) *StockTicker {
	return &StockTicker{
		priceAge: promauto.With(registry).NewGaugeVec(prometheus.GaugeOpts{
			Name: "stock_price_age_seconds",
			Help: "Time since the date of the newest close in the last response, by symbol.",
		}, []string{"symbol"}),
	}
}

func (stockTicker *StockTicker) PriceServed(symbol string, age time.Duration) {
	stockTicker.priceAge.WithLabelValues(symbol).Set(age.Seconds())
}
