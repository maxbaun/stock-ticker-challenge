package metrics

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestMetrics_Health(t *testing.T) {
	t.Run("returns the same Health for each call", func(t *testing.T) {
		metrics := New(discardLogger{})

		first := metrics.Health()
		second := metrics.Health()

		assert.NotNil(t, first)
		assert.Same(t, first, second)
	})
}

func TestHealth_CheckPassed(t *testing.T) {
	t.Run("sets the check to healthy and records its duration", func(t *testing.T) {
		metrics := New(discardLogger{})

		metrics.Health().CheckPassed("database", time.Second)

		expected := `
			# HELP health_check_healthy Result of the last health check: 1 is healthy, 0 is unhealthy.
			# TYPE health_check_healthy gauge
			health_check_healthy{check="database"} 1
			# HELP health_check_duration_seconds Time to complete a health check.
			# TYPE health_check_duration_seconds histogram
			health_check_duration_seconds_bucket{check="database",le="0.005"} 0
			health_check_duration_seconds_bucket{check="database",le="0.01"} 0
			health_check_duration_seconds_bucket{check="database",le="0.025"} 0
			health_check_duration_seconds_bucket{check="database",le="0.05"} 0
			health_check_duration_seconds_bucket{check="database",le="0.1"} 0
			health_check_duration_seconds_bucket{check="database",le="0.25"} 0
			health_check_duration_seconds_bucket{check="database",le="0.5"} 0
			health_check_duration_seconds_bucket{check="database",le="1"} 1
			health_check_duration_seconds_bucket{check="database",le="2.5"} 1
			health_check_duration_seconds_bucket{check="database",le="5"} 1
			health_check_duration_seconds_bucket{check="database",le="10"} 1
			health_check_duration_seconds_bucket{check="database",le="+Inf"} 1
			health_check_duration_seconds_sum{check="database"} 1
			health_check_duration_seconds_count{check="database"} 1
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "health_check_healthy", "health_check_duration_seconds")
		assert.NoError(t, err)
	})
}

func TestHealth_CheckFailed(t *testing.T) {
	t.Run("sets a check that passed before to unhealthy and records both durations", func(t *testing.T) {
		metrics := New(discardLogger{})
		metrics.Health().CheckPassed("database", time.Second)
		metrics.Health().CheckFailed("database", 3*time.Second)

		expected := `
			# HELP health_check_healthy Result of the last health check: 1 is healthy, 0 is unhealthy.
			# TYPE health_check_healthy gauge
			health_check_healthy{check="database"} 0
			# HELP health_check_duration_seconds Time to complete a health check.
			# TYPE health_check_duration_seconds histogram
			health_check_duration_seconds_bucket{check="database",le="0.005"} 0
			health_check_duration_seconds_bucket{check="database",le="0.01"} 0
			health_check_duration_seconds_bucket{check="database",le="0.025"} 0
			health_check_duration_seconds_bucket{check="database",le="0.05"} 0
			health_check_duration_seconds_bucket{check="database",le="0.1"} 0
			health_check_duration_seconds_bucket{check="database",le="0.25"} 0
			health_check_duration_seconds_bucket{check="database",le="0.5"} 0
			health_check_duration_seconds_bucket{check="database",le="1"} 1
			health_check_duration_seconds_bucket{check="database",le="2.5"} 1
			health_check_duration_seconds_bucket{check="database",le="5"} 2
			health_check_duration_seconds_bucket{check="database",le="10"} 2
			health_check_duration_seconds_bucket{check="database",le="+Inf"} 2
			health_check_duration_seconds_sum{check="database"} 4
			health_check_duration_seconds_count{check="database"} 2
		`
		err := testutil.GatherAndCompare(metrics.registry, strings.NewReader(expected), "health_check_healthy", "health_check_duration_seconds")
		assert.NoError(t, err)
	})
}
