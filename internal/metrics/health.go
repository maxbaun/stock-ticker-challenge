package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type Health struct {
	healthy  *prometheus.GaugeVec
	duration *prometheus.HistogramVec
}

func (metrics *Metrics) Health() *Health {
	return metrics.health
}

func newHealth(registry *prometheus.Registry) *Health {
	return &Health{
		healthy: promauto.With(registry).NewGaugeVec(prometheus.GaugeOpts{
			Name: "health_check_healthy",
			Help: "Result of the last health check: 1 is healthy, 0 is unhealthy.",
		}, []string{"check"}),
		duration: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name: "health_check_duration_seconds",
			Help: "Time to complete a health check.",
		}, []string{"check"}),
	}
}

func (health *Health) CheckPassed(name string, duration time.Duration) {
	health.healthy.WithLabelValues(name).Set(1)
	health.duration.WithLabelValues(name).Observe(duration.Seconds())
}

func (health *Health) CheckFailed(name string, duration time.Duration) {
	health.healthy.WithLabelValues(name).Set(0)
	health.duration.WithLabelValues(name).Observe(duration.Seconds())
}
