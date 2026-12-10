package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

type Logger interface {
	Info(msg string, args ...any)
	Error(msg string, args ...any)
	ErrorContext(ctx context.Context, msg string, args ...any)
}

type Middleware func(next http.Handler) http.Handler

type Settings struct {
	IdleTimeout       time.Duration `default:"120s" env:"IDLE_TIMEOUT"`
	MaximumBodyBytes  int64         `default:"1048576" env:"MAXIMUM_BODY_BYTES"`
	ReadHeaderTimeout time.Duration `default:"5s" env:"READ_HEADER_TIMEOUT"`
	ReadTimeout       time.Duration `default:"10s" env:"READ_TIMEOUT"`
	WriteTimeout      time.Duration `default:"15s" env:"WRITE_TIMEOUT"`
}

type Server struct {
	Address         string
	Handler         http.Handler
	Logger          Logger
	PanicMetrics    PanicMetrics
	Middleware      []Middleware
	ShutdownTimeout time.Duration
	Settings
}

type serverErrorWriter struct {
	logger Logger
}

func (writer serverErrorWriter) Write(line []byte) (int, error) {
	writer.logger.Error("net/http error", "error", strings.TrimSuffix(string(line), "\n"))
	return len(line), nil
}

func (server *Server) Run(ctx context.Context) error {
	if err := server.validate(); err != nil {
		return err
	}

	listener, err := net.Listen("tcp", server.Address)
	if err != nil {
		return fmt.Errorf("http server listen error: %w", err)
	}

	return server.Serve(ctx, listener)
}

func (server *Server) Serve(ctx context.Context, listener net.Listener) error {
	if err := server.validate(); err != nil {
		return errors.Join(err, listener.Close())
	}

	httpServer := &http.Server{
		Handler:           http.MaxBytesHandler(server.handlerWithMiddleware(), server.MaximumBodyBytes),
		ReadHeaderTimeout: server.ReadHeaderTimeout,
		ReadTimeout:       server.ReadTimeout,
		WriteTimeout:      server.WriteTimeout,
		IdleTimeout:       server.IdleTimeout,
		ErrorLog:          log.New(serverErrorWriter{logger: server.Logger}, "", 0),
	}

	server.Logger.Info("http server started", "address", listener.Addr().String())

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server error: %w", err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), server.ShutdownTimeout)
		defer cancel()

		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("http server shutdown error: %w", errors.Join(err, httpServer.Close()))
		}

		server.Logger.Info("http server stopped")

		return nil
	}
}

func (server *Server) handlerWithMiddleware() http.Handler {
	handler := withRecovery(server.Handler, server.Logger, server.PanicMetrics)

	for index := len(server.Middleware) - 1; index >= 0; index-- {
		handler = server.Middleware[index](handler)
	}

	return handler
}

func (server *Server) validate() error {
	var problems []error

	if server.Handler == nil {
		problems = append(problems, errors.New("Handler is nil"))
	}

	if server.Logger == nil {
		problems = append(problems, errors.New("Logger is nil"))
	}

	if server.PanicMetrics == nil {
		problems = append(problems, errors.New("PanicMetrics is nil"))
	}

	for index, middleware := range server.Middleware {
		if middleware == nil {
			problems = append(problems, fmt.Errorf("Middleware item %d is nil", index))
		}
	}

	if server.ShutdownTimeout < 0 {
		problems = append(problems, errors.New("ShutdownTimeout must not be less than 0"))
	}

	if server.ReadHeaderTimeout <= 0 {
		problems = append(problems, errors.New("ReadHeaderTimeout must be more than 0"))
	}

	if server.ReadTimeout < server.ReadHeaderTimeout {
		problems = append(problems, errors.New("ReadTimeout must not be less than ReadHeaderTimeout"))
	}

	if server.WriteTimeout <= 0 {
		problems = append(problems, errors.New("WriteTimeout must be more than 0"))
	}

	if server.IdleTimeout <= 0 {
		problems = append(problems, errors.New("IdleTimeout must be more than 0"))
	}

	if server.MaximumBodyBytes <= 0 {
		problems = append(problems, errors.New("MaximumBodyBytes must be more than 0"))
	}

	if len(problems) > 0 {
		return fmt.Errorf("http server config: %w", errors.Join(problems...))
	}

	return nil
}
