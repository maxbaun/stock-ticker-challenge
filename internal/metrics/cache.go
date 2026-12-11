package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type Cache struct {
	requests     *prometheus.CounterVec
	loads        *prometheus.CounterVec
	loadDuration *prometheus.HistogramVec
	skips        *prometheus.CounterVec
}

func (metrics *Metrics) Cache() *Cache {
	return metrics.cache
}

func newCache(registry *prometheus.Registry) *Cache {
	return &Cache{
		requests: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "cache_requests_total",
			Help: "Reads from a cache, by result: hit for a fresh value, stale for a value older than the time to live, or miss.",
		}, []string{"cache", "result"}),
		loads: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "cache_loads_total",
			Help: "Loads by a cache, by result: success or failure.",
		}, []string{"cache", "result"}),
		loadDuration: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name: "cache_load_duration_seconds",
			Help: "Time of a load by a cache.",
		}, []string{"cache"}),
		skips: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "cache_refreshes_skipped_total",
			Help: "Refreshes that did not call the upstream because the stored value is from this refresh interval.",
		}, []string{"cache"}),
	}
}

func (cache *Cache) Hit(name string) {
	cache.requests.WithLabelValues(name, "hit").Inc()
}

func (cache *Cache) Stale(name string) {
	cache.requests.WithLabelValues(name, "stale").Inc()
}

func (cache *Cache) Miss(name string) {
	cache.requests.WithLabelValues(name, "miss").Inc()
}

func (cache *Cache) LoadSucceeded(name string, duration time.Duration) {
	cache.loads.WithLabelValues(name, "success").Inc()
	cache.loadDuration.WithLabelValues(name).Observe(duration.Seconds())
}

func (cache *Cache) LoadFailed(name string, duration time.Duration) {
	cache.loads.WithLabelValues(name, "failure").Inc()
	cache.loadDuration.WithLabelValues(name).Observe(duration.Seconds())
}

func (cache *Cache) RefreshSkipped(name string) {
	cache.skips.WithLabelValues(name).Inc()
}
