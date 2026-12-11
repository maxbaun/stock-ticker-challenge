package health

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestProbes(t *testing.T) {
	t.Run("the liveness path gives the result of the liveness checks", func(t *testing.T) {
		liveness := New(&recordingLogger{}, time.Second, discardMetrics{},
			stubHealthCheck{name: "poll-loop", err: nil},
		)
		readiness := New(&recordingLogger{}, time.Second, discardMetrics{},
			stubHealthCheck{name: "queue", err: errors.New("connection refused")},
		)

		request := httptest.NewRequest(http.MethodGet, "/livez", nil)
		response := httptest.NewRecorder()

		Probes(liveness, readiness).ServeHTTP(response, request)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Contains(t, response.Body.String(), "poll-loop")
		assert.NotContains(t, response.Body.String(), "queue")
	})

	t.Run("the readiness path gives the result of the readiness checks", func(t *testing.T) {
		liveness := New(&recordingLogger{}, time.Second, discardMetrics{},
			stubHealthCheck{name: "poll-loop", err: nil},
		)
		readiness := New(&recordingLogger{}, time.Second, discardMetrics{},
			stubHealthCheck{name: "queue", err: errors.New("connection refused")},
		)

		request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		response := httptest.NewRecorder()

		Probes(liveness, readiness).ServeHTTP(response, request)

		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.Contains(t, response.Body.String(), "queue")
		assert.NotContains(t, response.Body.String(), "poll-loop")
	})

	t.Run("the liveness path returns 200 when there are no liveness checks", func(t *testing.T) {
		liveness := New(&recordingLogger{}, time.Second, discardMetrics{})
		readiness := New(&recordingLogger{}, time.Second, discardMetrics{})

		request := httptest.NewRequest(http.MethodGet, "/livez", nil)
		response := httptest.NewRecorder()

		Probes(liveness, readiness).ServeHTTP(response, request)

		assert.Equal(t, http.StatusOK, response.Code)
	})

	t.Run("a different path returns 404", func(t *testing.T) {
		liveness := New(&recordingLogger{}, time.Second, discardMetrics{})
		readiness := New(&recordingLogger{}, time.Second, discardMetrics{})

		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()

		Probes(liveness, readiness).ServeHTTP(response, request)

		assert.Equal(t, http.StatusNotFound, response.Code)
	})

	t.Run("a request that is not a GET returns 405", func(t *testing.T) {
		liveness := New(&recordingLogger{}, time.Second, discardMetrics{})
		readiness := New(&recordingLogger{}, time.Second, discardMetrics{})

		request := httptest.NewRequest(http.MethodPost, "/livez", nil)
		response := httptest.NewRecorder()

		Probes(liveness, readiness).ServeHTTP(response, request)

		assert.Equal(t, http.StatusMethodNotAllowed, response.Code)
	})
}
