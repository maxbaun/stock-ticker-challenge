package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUnavailableAfter(t *testing.T) {
	t.Run("sends the request to the handler while the context is active", func(t *testing.T) {
		ctx, stop := context.WithCancel(context.Background())
		defer stop()

		handlerCalled := false
		handler := http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			handlerCalled = true
			response.WriteHeader(http.StatusTeapot)
		})

		request := httptest.NewRequest(http.MethodGet, ReadinessPath, nil)
		response := httptest.NewRecorder()

		UnavailableAfter(ctx, handler).ServeHTTP(response, request)

		assert.True(t, handlerCalled)
		assert.Equal(t, http.StatusTeapot, response.Code)
	})

	t.Run("returns 503 and does not call the handler after the context is cancelled", func(t *testing.T) {
		ctx, stop := context.WithCancel(context.Background())

		handlerCalled := false
		handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			handlerCalled = true
		})

		wrapped := UnavailableAfter(ctx, handler)

		stop()

		request := httptest.NewRequest(http.MethodGet, ReadinessPath, nil)
		response := httptest.NewRecorder()

		wrapped.ServeHTTP(response, request)

		assert.False(t, handlerCalled)
		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.Equal(t, "the process is terminating\n", response.Body.String())
	})
}
