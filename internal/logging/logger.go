package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

const (
	FormatText = "text"

	FormatJSON = "json"
)

type Settings struct {
	Format string `default:"text" env:"FORMAT"`
	Level  string `default:"info" env:"LEVEL"`
}

type ContextAttributes func(ctx context.Context) []slog.Attr

func New(output io.Writer, settings Settings, contextAttributes ContextAttributes) (*slog.Logger, error) {
	var problems []error

	var level slog.Level
	switch strings.ToLower(settings.Level) {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		problems = append(problems, fmt.Errorf("unknown log level %q: use debug, info, warn or error", settings.Level))
	}

	options := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	switch settings.Format {
	case FormatText:
		handler = slog.NewTextHandler(output, options)
	case FormatJSON:
		handler = slog.NewJSONHandler(output, options)
	default:
		problems = append(problems, fmt.Errorf("unknown log format %q: use %s or %s", settings.Format, FormatText, FormatJSON))
	}

	if len(problems) > 0 {
		return nil, fmt.Errorf("log config: %w", errors.Join(problems...))
	}

	if contextAttributes == nil {
		return slog.New(handler), nil
	}

	return slog.New(contextHandler{Handler: handler, contextAttributes: contextAttributes}), nil
}

type contextHandler struct {
	slog.Handler
	contextAttributes ContextAttributes
}

func (handler contextHandler) Handle(ctx context.Context, record slog.Record) error {
	record.AddAttrs(handler.contextAttributes(ctx)...)
	return handler.Handler.Handle(ctx, record)
}

func (handler contextHandler) WithAttrs(attributes []slog.Attr) slog.Handler {
	return contextHandler{Handler: handler.Handler.WithAttrs(attributes), contextAttributes: handler.contextAttributes}
}

func (handler contextHandler) WithGroup(name string) slog.Handler {
	return contextHandler{Handler: handler.Handler.WithGroup(name), contextAttributes: handler.contextAttributes}
}
