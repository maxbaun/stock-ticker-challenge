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
	IdleTimeout       time.Duration
	MaximumBodyBytes  int64
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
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
	listener, err := net.Listen("tcp", server.Address)
	if err != nil {
		return fmt.Errorf("http server listen error: %w", err)
	}

	return server.Serve(ctx, listener)
}

func (server *Server) Serve(ctx context.Context, listener net.Listener) error {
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
