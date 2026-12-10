package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithRequestLog(t *testing.T) {
	t.Run("writes a debug line when the request starts and when it completes, with the status and the duration and no query", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			logger := &recordingRequestLogger{}
			handler := WithRequestLog(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
				time.Sleep(1500 * time.Microsecond)
				response.WriteHeader(http.StatusServiceUnavailable)
			}), logger)
			request := httptest.NewRequest(http.MethodGet, "/orders?apikey=secret", nil)

			handler.ServeHTTP(httptest.NewRecorder(), request)

			assert.Equal(t, []string{
				"request started method=GET path=/orders",
				"request completed method=GET path=/orders status=503 duration=1.5ms",
			}, logger.messages)
		})
	})

	t.Run("writes an aborted line when the handler aborts the request with a panic", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			logger := &recordingRequestLogger{}
			handler := WithRequestLog(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
				_, _ = response.Write([]byte("part of the orders"))
				panic(http.ErrAbortHandler)
			}), logger)
			request := httptest.NewRequest(http.MethodGet, "/orders", nil)

			assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
				handler.ServeHTTP(httptest.NewRecorder(), request)
			})
			assert.Equal(t, []string{
				"request started method=GET path=/orders",
				"request aborted method=GET path=/orders status=200 duration=0s",
			}, logger.messages)
		})
	})

	t.Run("lets the handler flush the response through http.ResponseController", func(t *testing.T) {
		var flushErr error
		handler := WithRequestLog(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte("part 1"))
			flushErr = http.NewResponseController(response).Flush()
		}), &recordingRequestLogger{})
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

		assert.NoError(t, flushErr)
		assert.True(t, response.Flushed)
	})

	t.Run("gives the logger the context of the request", func(t *testing.T) {
		logger := &recordingRequestLogger{}
		handler := WithRequestLog(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), logger)
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request = request.WithContext(context.WithValue(request.Context(), traceKey{}, "abc123"))

		handler.ServeHTTP(httptest.NewRecorder(), request)

		require.Len(t, logger.contexts, 2)
		assert.Equal(t, "abc123", logger.contexts[0].Value(traceKey{}))
		assert.Equal(t, "abc123", logger.contexts[1].Value(traceKey{}))
	})
}
