package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type traceKey struct{}

func TestNew(t *testing.T) {
	t.Run("writes key=value lines in the text format", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "info", Format: FormatText}, nil)
		require.NoError(t, err)

		logger.Info("fetch failed", "key", "orders/42", "attempt", 2)

		assert.Contains(t, output.String(), ` level=INFO msg="fetch failed" key=orders/42 attempt=2`+"\n")
	})

	t.Run("writes one JSON object for each line in the json format", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "info", Format: FormatJSON}, nil)
		require.NoError(t, err)

		logger.Info("fetch failed", "key", "orders/42", "attempt", 2)

		var line map[string]any
		require.NoError(t, json.Unmarshal(output.Bytes(), &line))
		assert.Equal(t, "INFO", line["level"])
		assert.Equal(t, "fetch failed", line["msg"])
		assert.Equal(t, "orders/42", line["key"])
		assert.Equal(t, float64(2), line["attempt"])
	})

	t.Run("returns an error that names the formats for an unknown format", func(t *testing.T) {
		var output bytes.Buffer

		logger, err := New(&output, Settings{Level: "info", Format: "yaml"}, nil)

		assert.Nil(t, logger)
		assert.EqualError(t, err, `log config: unknown log format "yaml": use text or json`)
	})

	t.Run("returns an error that names the levels for an unknown level", func(t *testing.T) {
		var output bytes.Buffer

		logger, err := New(&output, Settings{Level: "verbose", Format: FormatText}, nil)

		assert.Nil(t, logger)
		assert.EqualError(t, err, `log config: unknown log level "verbose": use debug, info, warn or error`)
	})

	t.Run("returns an error for a level with an offset, which slog accepts", func(t *testing.T) {
		var output bytes.Buffer

		logger, err := New(&output, Settings{Level: "DEBUG+2", Format: FormatText}, nil)

		assert.Nil(t, logger)
		assert.EqualError(t, err, `log config: unknown log level "DEBUG+2": use debug, info, warn or error`)
	})

	t.Run("returns both problems when the level and the format are unknown", func(t *testing.T) {
		var output bytes.Buffer

		_, err := New(&output, Settings{Level: "verbose", Format: "yaml"}, nil)

		assert.EqualError(t, err, "log config: unknown log level \"verbose\": use debug, info, warn or error\n"+
			"unknown log format \"yaml\": use text or json")
	})

	t.Run("reads the level in any case", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "WARN", Format: FormatText}, nil)
		require.NoError(t, err)

		logger.Info("hidden")
		logger.Warn("shown")

		assert.NotContains(t, output.String(), "hidden")
		assert.Contains(t, output.String(), ` level=WARN msg=shown`+"\n")
	})

	t.Run("writes debug lines when the level is debug", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "debug", Format: FormatText}, nil)
		require.NoError(t, err)

		logger.Debug("request started")

		assert.Contains(t, output.String(), ` level=DEBUG msg="request started"`+"\n")
	})

	t.Run("writes only error lines when the level is error", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "error", Format: FormatText}, nil)
		require.NoError(t, err)

		logger.Warn("hidden")
		logger.Error("shown")

		assert.NotContains(t, output.String(), "hidden")
		assert.Contains(t, output.String(), ` level=ERROR msg=shown`+"\n")
	})

	t.Run("drops the lines below the level", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "info", Format: FormatText}, nil)
		require.NoError(t, err)

		logger.Debug("hidden")
		logger.DebugContext(context.Background(), "hidden")

		assert.Empty(t, output.String())
	})

	t.Run("adds the context attributes to each line that has a context", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "info", Format: FormatText}, func(ctx context.Context) []slog.Attr {
			return []slog.Attr{slog.String("request_id", ctx.Value(traceKey{}).(string))}
		})
		require.NoError(t, err)
		ctx := context.WithValue(context.Background(), traceKey{}, "abc123")

		logger.InfoContext(ctx, "request started", "path", "/orders")

		assert.Contains(t, output.String(), ` msg="request started" path=/orders request_id=abc123`+"\n")
	})

	t.Run("writes no context attributes when the function returns nil", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "info", Format: FormatText}, func(context.Context) []slog.Attr {
			return nil
		})
		require.NoError(t, err)

		logger.Info("component started")

		assert.Contains(t, output.String(), ` msg="component started"`+"\n")
	})

	t.Run("keeps the context attributes on a logger made with With", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "info", Format: FormatText}, func(context.Context) []slog.Attr {
			return []slog.Attr{slog.String("request_id", "abc123")}
		})
		require.NoError(t, err)

		logger.With("component", "api").InfoContext(context.Background(), "request started")

		assert.Contains(t, output.String(), ` msg="request started" component=api request_id=abc123`+"\n")
	})

	t.Run("keeps the context attributes, in the group, on a logger made with WithGroup", func(t *testing.T) {
		var output bytes.Buffer
		logger, err := New(&output, Settings{Level: "info", Format: FormatText}, func(context.Context) []slog.Attr {
			return []slog.Attr{slog.String("request_id", "abc123")}
		})
		require.NoError(t, err)

		logger.WithGroup("orders").InfoContext(context.Background(), "order read", "id", "42")

		assert.Contains(t, output.String(), ` msg="order read" orders.id=42 orders.request_id=abc123`+"\n")
	})

	t.Run("does not call the context attributes function for a line below the level", func(t *testing.T) {
		var output bytes.Buffer
		calls := 0
		logger, err := New(&output, Settings{Level: "info", Format: FormatText}, func(context.Context) []slog.Attr {
			calls++
			return nil
		})
		require.NoError(t, err)

		logger.DebugContext(context.Background(), "hidden")

		assert.Equal(t, 0, calls)
	})
}
