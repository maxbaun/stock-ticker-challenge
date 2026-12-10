package main

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRun(t *testing.T) {
	t.Run("starts the servers and returns nil when the context is canceled", func(t *testing.T) {
		t.Setenv("API_PORT", "0")
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("ENDPOINT_REMOVAL_DELAY", "0s")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := run(ctx)

		assert.NoError(t, err)
	})

	t.Run("returns an error when a setting is not valid", func(t *testing.T) {
		t.Setenv("API_PORT", "0")
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("ENDPOINT_REMOVAL_DELAY", "soon")

		err := run(context.Background())

		assert.EqualError(t, err, `load config: failed to set field EndpointRemovalDelay from env ENDPOINT_REMOVAL_DELAY: time: invalid duration "soon"`)
	})

	t.Run("returns an error when the log level is unknown", func(t *testing.T) {
		t.Setenv("API_PORT", "0")
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("LOG_LEVEL", "loud")

		err := run(context.Background())

		assert.EqualError(t, err, `log config: unknown log level "loud": use debug, info, warn or error`)
	})

	t.Run("returns an error that names the server when its port is in use", func(t *testing.T) {
		listener, err := net.Listen("tcp", ":0")
		require.NoError(t, err)
		defer listener.Close()
		port := listener.Addr().(*net.TCPAddr).Port
		t.Setenv("API_PORT", fmt.Sprint(port))
		t.Setenv("HEALTH_PORT", "0")
		t.Setenv("METRICS_PORT", "0")
		t.Setenv("ENDPOINT_REMOVAL_DELAY", "0s")

		err = run(context.Background())

		assert.EqualError(t, err, fmt.Sprintf("api: http server listen error: listen tcp :%d: bind: address already in use", port))
	})
}
