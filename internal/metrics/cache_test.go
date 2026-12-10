package metrics

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestMetrics_Cache(t *testing.T) {
	t.Run("returns the same Cache for each call", func(t *testing.T) {
		metrics := New(discardLogger{})

		first := metrics.Cache()
		second := metrics.Cache()

		assert.NotNil(t, first)
		assert.Same(t, first, second)
	})
}

func TestCache_Hit(t *testing.T) {
	t.Run("counts a hit for the cache", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().Hit("users")

		expected := `
			# HELP cache_requests_total Reads from a cache, by result: hit for a fresh value, or miss.
			# TYPE cache_requests_total counter
			cache_requests_total{cache="users",result="hit"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_evictions_total", "cache_entries", "cache_store_errors_total")
		assert.NoError(t, err)
	})
}

func TestCache_Miss(t *testing.T) {
	t.Run("counts a miss for the cache", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().Miss("users")

		expected := `
			# HELP cache_requests_total Reads from a cache, by result: hit for a fresh value, or miss.
			# TYPE cache_requests_total counter
			cache_requests_total{cache="users",result="miss"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_evictions_total", "cache_entries", "cache_store_errors_total")
		assert.NoError(t, err)
	})
}

func TestCache_LoadSucceeded(t *testing.T) {
	t.Run("counts a successful load and records its duration", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().LoadSucceeded("users", time.Second)

		expected := `
			# HELP cache_loads_total Loads by a cache, by result: success or failure.
			# TYPE cache_loads_total counter
			cache_loads_total{cache="users",result="success"} 1
			# HELP cache_load_duration_seconds Time of a load by a cache.
			# TYPE cache_load_duration_seconds histogram
			cache_load_duration_seconds_bucket{cache="users",le="0.005"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.01"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.025"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.05"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.1"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.25"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.5"} 0
			cache_load_duration_seconds_bucket{cache="users",le="1"} 1
			cache_load_duration_seconds_bucket{cache="users",le="2.5"} 1
			cache_load_duration_seconds_bucket{cache="users",le="5"} 1
			cache_load_duration_seconds_bucket{cache="users",le="10"} 1
			cache_load_duration_seconds_bucket{cache="users",le="+Inf"} 1
			cache_load_duration_seconds_sum{cache="users"} 1
			cache_load_duration_seconds_count{cache="users"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_evictions_total", "cache_entries", "cache_store_errors_total")
		assert.NoError(t, err)
	})
}

func TestCache_LoadFailed(t *testing.T) {
	t.Run("counts a failed load and records its duration", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().LoadFailed("users", time.Second)

		expected := `
			# HELP cache_loads_total Loads by a cache, by result: success or failure.
			# TYPE cache_loads_total counter
			cache_loads_total{cache="users",result="failure"} 1
			# HELP cache_load_duration_seconds Time of a load by a cache.
			# TYPE cache_load_duration_seconds histogram
			cache_load_duration_seconds_bucket{cache="users",le="0.005"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.01"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.025"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.05"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.1"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.25"} 0
			cache_load_duration_seconds_bucket{cache="users",le="0.5"} 0
			cache_load_duration_seconds_bucket{cache="users",le="1"} 1
			cache_load_duration_seconds_bucket{cache="users",le="2.5"} 1
			cache_load_duration_seconds_bucket{cache="users",le="5"} 1
			cache_load_duration_seconds_bucket{cache="users",le="10"} 1
			cache_load_duration_seconds_bucket{cache="users",le="+Inf"} 1
			cache_load_duration_seconds_sum{cache="users"} 1
			cache_load_duration_seconds_count{cache="users"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_evictions_total", "cache_entries", "cache_store_errors_total")
		assert.NoError(t, err)
	})
}

func TestCache_EntryEvicted(t *testing.T) {
	t.Run("counts an eviction for the cache", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().EntryEvicted("users")

		expected := `
			# HELP cache_evictions_total Entries removed from a cache because it was full.
			# TYPE cache_evictions_total counter
			cache_evictions_total{cache="users"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_evictions_total", "cache_entries", "cache_store_errors_total")
		assert.NoError(t, err)
	})
}

func TestCache_EntryCountChanged(t *testing.T) {
	t.Run("sets the number of entries of the cache to the last count", func(t *testing.T) {
		metrics := New(discardLogger{})
		metrics.Cache().EntryCountChanged("users", 5)
		metrics.Cache().EntryCountChanged("users", 3)

		expected := `
			# HELP cache_entries Keys in a cache.
			# TYPE cache_entries gauge
			cache_entries{cache="users"} 3
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_evictions_total", "cache_entries", "cache_store_errors_total")
		assert.NoError(t, err)
	})
}

func TestCache_StoreReadFailed(t *testing.T) {
	t.Run("counts a failed store read for the cache, with the reason", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().StoreReadFailed("users", "timeout")

		expected := `
			# HELP cache_store_errors_total Failed reads and writes of a cache store, by operation: read or write, and by reason: timeout or error.
			# TYPE cache_store_errors_total counter
			cache_store_errors_total{cache="users",operation="read",reason="timeout"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_evictions_total", "cache_entries", "cache_store_errors_total")
		assert.NoError(t, err)
	})
}

func TestCache_StoreWriteFailed(t *testing.T) {
	t.Run("counts a failed store write for the cache, with the reason", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().StoreWriteFailed("users", "error")

		expected := `
			# HELP cache_store_errors_total Failed reads and writes of a cache store, by operation: read or write, and by reason: timeout or error.
			# TYPE cache_store_errors_total counter
			cache_store_errors_total{cache="users",operation="write",reason="error"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_evictions_total", "cache_entries", "cache_store_errors_total")
		assert.NoError(t, err)
	})
}
