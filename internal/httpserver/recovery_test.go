package httpserver

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithRecovery(t *testing.T) {
	t.Run("lets a request with no panic through unchanged", func(t *testing.T) {
		logger := &recordingRecoveryLogger{}
		metrics := &recordingRecoveryMetrics{}
		handler := WithRecovery(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusCreated)
			_, _ = response.Write([]byte("created"))
		}), logger, metrics)
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/orders", nil))

		assert.Equal(t, http.StatusCreated, response.Code)
		assert.Equal(t, "created", response.Body.String())
		assert.Empty(t, logger.messages)
		assert.Empty(t, metrics.panickedRoutes)
	})

	t.Run("returns 500 with a plain body when the handler panics before the response starts", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /orders/{id}", func(http.ResponseWriter, *http.Request) {
			panic("the database password is wrong")
		})
		handler := WithRecovery(mux, &recordingRecoveryLogger{}, &recordingRecoveryMetrics{})
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/orders/42", nil))

		assert.Equal(t, http.StatusInternalServerError, response.Code)
		assert.Equal(t, "Internal Server Error\n", response.Body.String())
	})

	t.Run("logs one line with the request context, the method, the path, the panic value and the stack", func(t *testing.T) {
		logger := &recordingRecoveryLogger{}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /orders/{id}", func(http.ResponseWriter, *http.Request) {
			panic("the database password is wrong")
		})
		handler := WithRecovery(mux, logger, &recordingRecoveryMetrics{})
		request := httptest.NewRequest(http.MethodGet, "/orders/42", nil)
		request = request.WithContext(context.WithValue(request.Context(), traceKey{}, "abc123"))

		handler.ServeHTTP(httptest.NewRecorder(), request)

		require.Len(t, logger.messages, 1)
		assert.True(t, strings.HasPrefix(logger.messages[0], "handler panicked method=GET path=/orders/42 panic=the database password is wrong stack=goroutine "))
		assert.Contains(t, logger.messages[0], "TestWithRecovery")
		assert.Equal(t, "abc123", logger.contexts[0].Value(traceKey{}))
	})

	t.Run("counts the panic with the route pattern", func(t *testing.T) {
		metrics := &recordingRecoveryMetrics{}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /orders/{id}", func(http.ResponseWriter, *http.Request) {
			panic("bug")
		})
		handler := WithRecovery(mux, &recordingRecoveryLogger{}, metrics)

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders/42", nil))

		assert.Equal(t, []string{"GET /orders/{id}"}, metrics.panickedRoutes)
	})

	t.Run("counts the panic with the route unmatched when no route pattern matched", func(t *testing.T) {
		metrics := &recordingRecoveryMetrics{}
		handler := WithRecovery(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic("bug")
		}), &recordingRecoveryLogger{}, metrics)

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders/42", nil))

		assert.Equal(t, []string{"unmatched"}, metrics.panickedRoutes)
	})

	t.Run("logs and counts the panic, then aborts with http.ErrAbortHandler, when the handler wrote the status", func(t *testing.T) {
		logger := &recordingRecoveryLogger{}
		metrics := &recordingRecoveryMetrics{}
		handler := WithRecovery(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusOK)
			panic("bug")
		}), logger, metrics)

		assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		})
		assert.Len(t, logger.messages, 1)
		assert.Equal(t, []string{"unmatched"}, metrics.panickedRoutes)
	})

	t.Run("aborts with http.ErrAbortHandler when the handler wrote a body with no status", func(t *testing.T) {
		handler := WithRecovery(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte("part"))
			panic("bug")
		}), &recordingRecoveryLogger{}, &recordingRecoveryMetrics{})

		assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		})
	})

	t.Run("aborts with http.ErrAbortHandler when the handler flushed through http.ResponseController", func(t *testing.T) {
		handler := WithRecovery(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_ = http.NewResponseController(response).Flush()
			panic("bug")
		}), &recordingRecoveryLogger{}, &recordingRecoveryMetrics{})

		assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		})
	})

	t.Run("continues a panic with http.ErrAbortHandler with no log line and no metric", func(t *testing.T) {
		logger := &recordingRecoveryLogger{}
		metrics := &recordingRecoveryMetrics{}
		handler := WithRecovery(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		}), logger, metrics)

		assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		})
		assert.Empty(t, logger.messages)
		assert.Empty(t, metrics.panickedRoutes)
	})

	t.Run("lets WithMetrics record a panic as a 500 on the route pattern", func(t *testing.T) {
		metrics := &recordingMetrics{}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /orders/{id}", func(http.ResponseWriter, *http.Request) {
			panic("bug")
		})
		handler := WithMetrics(WithRecovery(mux, &recordingRecoveryLogger{}, &recordingRecoveryMetrics{}), metrics)

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders/42", nil))

		require.Len(t, metrics.requests, 1)
		assert.Equal(t, http.MethodGet, metrics.requests[0].method)
		assert.Equal(t, "GET /orders/{id}", metrics.requests[0].route)
		assert.Equal(t, http.StatusInternalServerError, metrics.requests[0].status)
	})

	t.Run("gives the client a broken response, not a short one, when the handler panics after it flushed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			listener := &pipeListener{connections: make(chan net.Conn), closed: make(chan struct{})}
			server := &Server{
				Handler: WithRecovery(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
					_, _ = response.Write([]byte("part"))
					_ = http.NewResponseController(response).Flush()
					panic("bug")
				}), &recordingRecoveryLogger{}, &recordingRecoveryMetrics{}),
				Logger:          &recordingLogger{},
				ShutdownTimeout: time.Second,
				Settings: Settings{
					ReadHeaderTimeout: 5 * time.Second,
					ReadTimeout:       10 * time.Second,
					WriteTimeout:      15 * time.Second,
					IdleTimeout:       120 * time.Second,
					MaximumBodyBytes:  1024,
				},
			}

			ctx, cancel := context.WithCancel(context.Background())
			serveErr := make(chan error, 1)
			go func() { serveErr <- server.Serve(ctx, listener) }()

			connection := listener.dial()
			_, err := connection.Write([]byte("GET / HTTP/1.1\r\nHost: test\r\n\r\n"))
			require.NoError(t, err)
			response, err := http.ReadResponse(bufio.NewReader(connection), nil)
			require.NoError(t, err)

			body, err := io.ReadAll(response.Body)

			assert.Equal(t, "part", string(body))
			assert.ErrorIs(t, err, io.ErrUnexpectedEOF)

			cancel()
			require.NoError(t, <-serveErr)
		})
	})
}

func TestResponseStartRecorder_WriteHeader(t *testing.T) {
	t.Run("marks the response as started and sends the status to the wrapped writer", func(t *testing.T) {
		response := httptest.NewRecorder()
		recorder := &responseStartRecorder{ResponseWriter: response}

		recorder.WriteHeader(http.StatusNotFound)

		assert.True(t, recorder.started)
		assert.Equal(t, http.StatusNotFound, response.Code)
	})

	t.Run("does not mark the response as started for an informational status", func(t *testing.T) {
		recorder := &responseStartRecorder{ResponseWriter: httptest.NewRecorder()}

		recorder.WriteHeader(http.StatusEarlyHints)

		assert.False(t, recorder.started)
	})
}

func TestResponseStartRecorder_Write(t *testing.T) {
	t.Run("marks the response as started and writes the body to the wrapped writer", func(t *testing.T) {
		response := httptest.NewRecorder()
		recorder := &responseStartRecorder{ResponseWriter: response}

		written, err := recorder.Write([]byte("orders"))

		require.NoError(t, err)
		assert.True(t, recorder.started)
		assert.Equal(t, 6, written)
		assert.Equal(t, "orders", response.Body.String())
	})
}

func TestResponseStartRecorder_FlushError(t *testing.T) {
	t.Run("marks the response as started and flushes the wrapped writer", func(t *testing.T) {
		response := httptest.NewRecorder()
		recorder := &responseStartRecorder{ResponseWriter: response}

		err := recorder.FlushError()

		require.NoError(t, err)
		assert.True(t, recorder.started)
		assert.True(t, response.Flushed)
	})
}

func TestResponseStartRecorder_Unwrap(t *testing.T) {
	t.Run("returns the wrapped writer", func(t *testing.T) {
		response := httptest.NewRecorder()
		recorder := &responseStartRecorder{ResponseWriter: response}

		assert.Same(t, response, recorder.Unwrap())
	})
}
