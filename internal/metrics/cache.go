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
	evictions    *prometheus.CounterVec
	entries      *prometheus.GaugeVec
	storeErrors  *prometheus.CounterVec
}

func (metrics *Metrics) Cache() *Cache {
	return metrics.cache
}

func newCache(registry *prometheus.Registry) *Cache {
	return &Cache{
		requests: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "cache_requests_total",
			Help: "Reads from a cache, by result: hit for a fresh value, or miss.",
		}, []string{"cache", "result"}),
		loads: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "cache_loads_total",
			Help: "Loads by a cache, by result: success or failure.",
		}, []string{"cache", "result"}),
		loadDuration: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name: "cache_load_duration_seconds",
			Help: "Time of a load by a cache.",
		}, []string{"cache"}),
		evictions: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "cache_evictions_total",
			Help: "Entries removed from a cache because it was full.",
		}, []string{"cache"}),
		entries: promauto.With(registry).NewGaugeVec(prometheus.GaugeOpts{
			Name: "cache_entries",
			Help: "Keys in a cache.",
		}, []string{"cache"}),
		storeErrors: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "cache_store_errors_total",
			Help: "Failed reads and writes of a cache store, by operation: read or write, and by reason: timeout or error.",
		}, []string{"cache", "operation", "reason"}),
	}
}

func (cache *Cache) Hit(name string) {
	cache.requests.WithLabelValues(name, "hit").Inc()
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

func (cache *Cache) EntryEvicted(name string) {
	cache.evictions.WithLabelValues(name).Inc()
}

func (cache *Cache) EntryCountChanged(name string, count int) {
	cache.entries.WithLabelValues(name).Set(float64(count))
}

func (cache *Cache) StoreReadFailed(name string, reason string) {
	cache.storeErrors.WithLabelValues(name, "read", reason).Inc()
}

func (cache *Cache) StoreWriteFailed(name string, reason string) {
	cache.storeErrors.WithLabelValues(name, "write", reason).Inc()
}
