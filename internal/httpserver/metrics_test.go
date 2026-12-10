package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithMetrics(t *testing.T) {
	t.Run("records the method, the route pattern, the status and the duration of each request", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			mux := http.NewServeMux()
			mux.HandleFunc("POST /orders/{id}", func(response http.ResponseWriter, _ *http.Request) {
				time.Sleep(2 * time.Millisecond)
				response.WriteHeader(http.StatusCreated)
			})
			handler := WithMetrics(mux, metrics)

			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/orders/42", nil))

			assert.Equal(t, []recordedRequest{
				{method: "POST", route: "POST /orders/{id}", status: http.StatusCreated, duration: 2 * time.Millisecond},
			}, metrics.requests)
		})
	})

	t.Run("records the first final status when the handler sets a second one", func(t *testing.T) {
		metrics := &recordingMetrics{}
		mux := http.NewServeMux()
		mux.HandleFunc("POST /orders", func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusCreated)
			response.WriteHeader(http.StatusInternalServerError)
		})
		handler := WithMetrics(mux, metrics)
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/orders", nil))

		require.Len(t, metrics.requests, 1)
		assert.Equal(t, http.StatusCreated, response.Code)
		assert.Equal(t, http.StatusCreated, metrics.requests[0].status)
	})

	t.Run("records the final status and not an informational status", func(t *testing.T) {
		metrics := &recordingMetrics{}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /orders", func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusEarlyHints)
			_, _ = response.Write([]byte("orders"))
		})
		handler := WithMetrics(mux, metrics)

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders", nil))

		require.Len(t, metrics.requests, 1)
		assert.Equal(t, http.StatusOK, metrics.requests[0].status)
	})

	t.Run("records status 200 when the handler sets a status after the first write", func(t *testing.T) {
		metrics := &recordingMetrics{}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /orders", func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte("orders"))
			response.WriteHeader(http.StatusInternalServerError)
		})
		handler := WithMetrics(mux, metrics)

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders", nil))

		require.Len(t, metrics.requests, 1)
		assert.Equal(t, http.StatusOK, metrics.requests[0].status)
	})

	t.Run("records a request that the handler aborts with a panic, with the status that was sent", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			mux := http.NewServeMux()
			mux.HandleFunc("GET /orders", func(response http.ResponseWriter, _ *http.Request) {
				_, _ = response.Write([]byte("part of the orders"))
				panic(http.ErrAbortHandler)
			})
			handler := WithMetrics(mux, metrics)

			assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
				handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders", nil))
			})
			assert.Equal(t, []recordedRequest{
				{method: "GET", route: "GET /orders", status: http.StatusOK, duration: 0},
			}, metrics.requests)
		})
	})

	t.Run("records status 200 when the handler does not set a status", func(t *testing.T) {
		metrics := &recordingMetrics{}
		mux := http.NewServeMux()
		mux.HandleFunc("GET /orders", func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte("orders"))
		})
		handler := WithMetrics(mux, metrics)

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders", nil))

		require.Len(t, metrics.requests, 1)
		assert.Equal(t, http.StatusOK, metrics.requests[0].status)
	})

	t.Run("lets the handler flush the response through http.ResponseController", func(t *testing.T) {
		var flushErr error
		handler := WithMetrics(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte("part 1"))
			flushErr = http.NewResponseController(response).Flush()
		}), &recordingMetrics{})
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

		assert.NoError(t, flushErr)
		assert.True(t, response.Flushed)
	})

	t.Run("records the route unmatched for each request that matches no route", func(t *testing.T) {
		metrics := &recordingMetrics{}
		handler := WithMetrics(http.NewServeMux(), metrics)

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/missing", nil))
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/other/missing", nil))

		require.Len(t, metrics.requests, 2)
		assert.Equal(t, "unmatched", metrics.requests[0].route)
		assert.Equal(t, "unmatched", metrics.requests[1].route)
		assert.Equal(t, http.StatusNotFound, metrics.requests[0].status)
	})

	t.Run("records the method OTHER for each request with a method that is not standard", func(t *testing.T) {
		metrics := &recordingMetrics{}
		handler := WithMetrics(http.NewServeMux(), metrics)

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("FOO1", "/missing", nil))
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("get", "/missing", nil))

		require.Len(t, metrics.requests, 2)
		assert.Equal(t, "OTHER", metrics.requests[0].method)
		assert.Equal(t, "OTHER", metrics.requests[1].method)
	})

	t.Run("records the method of each request with a standard method", func(t *testing.T) {
		metrics := &recordingMetrics{}
		handler := WithMetrics(http.NewServeMux(), metrics)

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPatch, "/missing", nil))
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodOptions, "/missing", nil))

		require.Len(t, metrics.requests, 2)
		assert.Equal(t, http.MethodPatch, metrics.requests[0].method)
		assert.Equal(t, http.MethodOptions, metrics.requests[1].method)
	})
}

func TestSanitizeRequestMethodForMetrics(t *testing.T) {
	t.Run("returns each standard method unchanged", func(t *testing.T) {
		standardMethods := []string{
			http.MethodGet,
			http.MethodHead,
			http.MethodPost,
			http.MethodPut,
			http.MethodPatch,
			http.MethodDelete,
			http.MethodConnect,
			http.MethodOptions,
			http.MethodTrace,
		}

		for _, method := range standardMethods {
			t.Run(method, func(t *testing.T) {
				assert.Equal(t, method, sanitizeRequestMethodForMetrics(method))
			})
		}
	})

	t.Run("returns OTHER for each method that is not standard", func(t *testing.T) {
		otherMethods := []string{"FOO1", "PROPFIND", "BREW"}

		for _, method := range otherMethods {
			t.Run(method, func(t *testing.T) {
				assert.Equal(t, "OTHER", sanitizeRequestMethodForMetrics(method))
			})
		}
	})

	t.Run("returns OTHER for a standard method in lowercase, because methods are case-sensitive", func(t *testing.T) {
		assert.Equal(t, "OTHER", sanitizeRequestMethodForMetrics("get"))
	})

	t.Run("returns OTHER for an empty method", func(t *testing.T) {
		assert.Equal(t, "OTHER", sanitizeRequestMethodForMetrics(""))
	})
}
