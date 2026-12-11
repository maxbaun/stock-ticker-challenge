package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/config"
)

func TestConfig_validateTimeouts(t *testing.T) {
	loadConfig := func(t *testing.T) Config {
		t.Helper()

		var cfg Config
		require.NoError(t, config.LoadFromEnvironment(&cfg))

		return cfg
	}

	t.Run("returns nil with the defaults", func(t *testing.T) {
		setRequiredEnvironment(t)

		assert.NoError(t, loadConfig(t).validateTimeouts())
	})

	t.Run("returns an error when the load timeout is not more than the worst case of the retries", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT", "9s")

		err := loadConfig(t).validateTimeouts()

		assert.EqualError(t, err, "config: ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT (9s) must be more than the worst case of the retries (9.6s)")
	})

	t.Run("returns an error when the write timeout is not more than the load timeout", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT", "15s")

		err := loadConfig(t).validateTimeouts()

		assert.EqualError(t, err, "config: HTTP_SERVER_WRITE_TIMEOUT (15s) must be more than ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT (15s)")
	})

	t.Run("returns an error when the completion timeout is less than the write timeout", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("REQUEST_COMPLETION_TIMEOUT", "14s")

		err := loadConfig(t).validateTimeouts()

		assert.EqualError(t, err, "config: REQUEST_COMPLETION_TIMEOUT (14s) must not be less than HTTP_SERVER_WRITE_TIMEOUT (15s)")
	})

	t.Run("returns each problem at once", func(t *testing.T) {
		setRequiredEnvironment(t)
		t.Setenv("ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT", "20s")
		t.Setenv("REQUEST_COMPLETION_TIMEOUT", "10s")

		err := loadConfig(t).validateTimeouts()

		assert.EqualError(t, err, "config: HTTP_SERVER_WRITE_TIMEOUT (15s) must be more than ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT (20s)\n"+
			"config: REQUEST_COMPLETION_TIMEOUT (10s) must not be less than HTTP_SERVER_WRITE_TIMEOUT (15s)")
	})
}
