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
			# HELP cache_requests_total Reads from a cache, by result: hit for a fresh value, stale for a value older than the time to live, or miss.
			# TYPE cache_requests_total counter
			cache_requests_total{cache="users",result="hit"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_refreshes_skipped_total")
		assert.NoError(t, err)
	})
}

func TestCache_Miss(t *testing.T) {
	t.Run("counts a miss for the cache", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().Miss("users")

		expected := `
			# HELP cache_requests_total Reads from a cache, by result: hit for a fresh value, stale for a value older than the time to live, or miss.
			# TYPE cache_requests_total counter
			cache_requests_total{cache="users",result="miss"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_refreshes_skipped_total")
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
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_refreshes_skipped_total")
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
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_refreshes_skipped_total")
		assert.NoError(t, err)
	})
}

func TestCache_Stale(t *testing.T) {
	t.Run("counts a stale read for the cache", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().Stale("users")

		expected := `
			# HELP cache_requests_total Reads from a cache, by result: hit for a fresh value, stale for a value older than the time to live, or miss.
			# TYPE cache_requests_total counter
			cache_requests_total{cache="users",result="stale"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_refreshes_skipped_total")
		assert.NoError(t, err)
	})
}

func TestCache_RefreshSkipped(t *testing.T) {
	t.Run("counts a refresh that did not call the upstream", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Cache().RefreshSkipped("users")

		expected := `
			# HELP cache_refreshes_skipped_total Refreshes that did not call the upstream because the stored value is from this refresh interval.
			# TYPE cache_refreshes_skipped_total counter
			cache_refreshes_skipped_total{cache="users"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "cache_requests_total", "cache_loads_total", "cache_load_duration_seconds", "cache_refreshes_skipped_total")
		assert.NoError(t, err)
	})
}
