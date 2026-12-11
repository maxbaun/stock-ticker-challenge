package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestHealth_ServeHTTP(t *testing.T) {
	t.Run("returns 200 and the status of the check when it passes", func(t *testing.T) {
		health := New(&recordingLogger{}, time.Second, discardMetrics{}, "database", returns(nil))
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()

		health.ServeHTTP(response, request)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
		assert.Equal(t, `{"component":"database","status":"healthy"}`+"\n", response.Body.String())
	})

	t.Run("returns 503 and the error of the check when it fails", func(t *testing.T) {
		health := New(&recordingLogger{}, time.Second, discardMetrics{}, "database", returns(errors.New("connection refused")))
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()

		health.ServeHTTP(response, request)

		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.Equal(t, `{"component":"database","status":"unhealthy","error":"connection refused"}`+"\n", response.Body.String())
	})

	t.Run("gives the check the context of the request", func(t *testing.T) {
		type requestKey struct{}
		var gotValue any
		health := New(&recordingLogger{}, time.Second, discardMetrics{}, "database", func(ctx context.Context) error {
			gotValue = ctx.Value(requestKey{})
			return nil
		})
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request = request.WithContext(context.WithValue(request.Context(), requestKey{}, "probe-1"))

		health.ServeHTTP(httptest.NewRecorder(), request)

		assert.Equal(t, "probe-1", gotValue)
	})

	t.Run("cancels the check at the time limit and returns 503 with the context error", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			health := New(&recordingLogger{}, time.Second, discardMetrics{}, "database", func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			})
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			response := httptest.NewRecorder()
			start := time.Now()

			health.ServeHTTP(response, request)

			assert.Equal(t, time.Second, time.Since(start))
			assert.Equal(t, http.StatusServiceUnavailable, response.Code)
			assert.Equal(t, `{"component":"database","status":"unhealthy","error":"context deadline exceeded"}`+"\n", response.Body.String())
		})
	})
}

func TestHealth_ServeHTTP_Metrics(t *testing.T) {
	t.Run("records a check that passes with its duration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			health := New(&recordingLogger{}, time.Second, metrics, "database", func(context.Context) error {
				time.Sleep(200 * time.Millisecond)
				return nil
			})

			health.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

			assert.Equal(t, []recordedCheck{{name: "database", duration: 200 * time.Millisecond}}, metrics.passedChecks)
			assert.Empty(t, metrics.failedChecks)
		})
	})

	t.Run("records a check that fails with its duration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			health := New(&recordingLogger{}, time.Second, metrics, "database", func(context.Context) error {
				time.Sleep(300 * time.Millisecond)
				return errors.New("connection refused")
			})

			health.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

			assert.Empty(t, metrics.passedChecks)
			assert.Equal(t, []recordedCheck{{name: "database", duration: 300 * time.Millisecond}}, metrics.failedChecks)
		})
	})
}

func TestHealth_ServeHTTP_Logs(t *testing.T) {
	t.Run("logs an error when the check fails", func(t *testing.T) {
		logger := &recordingLogger{}
		health := New(logger, time.Second, discardMetrics{}, "database", returns(errors.New("connection refused")))

		health.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

		assert.Equal(t, []string{"health check failed check=database error=connection refused"}, logger.errors)
	})

	t.Run("logs nothing when the check passes", func(t *testing.T) {
		logger := &recordingLogger{}
		health := New(logger, time.Second, discardMetrics{}, "database", returns(nil))

		health.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

		assert.Empty(t, logger.errors)
	})
}
