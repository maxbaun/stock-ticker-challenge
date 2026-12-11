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

func TestCheckFunction_ComponentName(t *testing.T) {
	t.Run("returns the name", func(t *testing.T) {
		check := CheckFunction{Name: "database", Function: func(context.Context) error { return nil }}

		assert.Equal(t, "database", check.ComponentName())
	})
}

func TestCheckFunction_Check(t *testing.T) {
	t.Run("calls the function with the context and returns its error", func(t *testing.T) {
		var gotContext context.Context
		check := CheckFunction{Name: "database", Function: func(ctx context.Context) error {
			gotContext = ctx
			return errors.New("connection refused")
		}}
		ctx := context.Background()

		err := check.Check(ctx)

		assert.EqualError(t, err, "connection refused")
		assert.Equal(t, ctx, gotContext)
	})
}

func TestHealth_ServeHTTP(t *testing.T) {
	t.Run("returns 200 and the status of each check in order when all the checks pass", func(t *testing.T) {
		health := New(&recordingLogger{}, time.Second, discardMetrics{},
			stubHealthCheck{name: "database"},
			stubHealthCheck{name: "queue"},
		)
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()

		health.ServeHTTP(response, request)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
		assert.Equal(t, `[{"component":"database","status":"healthy"},{"component":"queue","status":"healthy"}]`+"\n", response.Body.String())
	})

	t.Run("returns 503 and the error of the check that fails", func(t *testing.T) {
		health := New(&recordingLogger{}, time.Second, discardMetrics{},
			stubHealthCheck{name: "database"},
			stubHealthCheck{name: "queue", err: errors.New("connection refused")},
		)
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()

		health.ServeHTTP(response, request)

		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.Equal(t, `[{"component":"database","status":"healthy"},{"component":"queue","status":"unhealthy","error":"connection refused"}]`+"\n", response.Body.String())
	})

	t.Run("returns 200 and an empty array when there are no checks", func(t *testing.T) {
		health := New(&recordingLogger{}, time.Second, discardMetrics{})
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()

		health.ServeHTTP(response, request)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "[]\n", response.Body.String())
	})

	t.Run("does the checks at the same time", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			slowCheck := func(context.Context) error {
				time.Sleep(600 * time.Millisecond)
				return nil
			}
			health := New(&recordingLogger{}, time.Second, discardMetrics{},
				CheckFunction{Name: "database", Function: slowCheck},
				CheckFunction{Name: "queue", Function: slowCheck},
			)
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			response := httptest.NewRecorder()
			start := time.Now()

			health.ServeHTTP(response, request)

			assert.Equal(t, http.StatusOK, response.Code)
			assert.Equal(t, 600*time.Millisecond, time.Since(start))
		})
	})

	t.Run("cancels the checks at the time limit and returns 503 with the context error", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			health := New(&recordingLogger{}, time.Second, discardMetrics{},
				stubHealthCheck{name: "database"},
				CheckFunction{Name: "queue", Function: func(ctx context.Context) error {
					<-ctx.Done()
					return ctx.Err()
				}},
			)
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			response := httptest.NewRecorder()
			start := time.Now()

			health.ServeHTTP(response, request)

			assert.Equal(t, time.Second, time.Since(start))
			assert.Equal(t, http.StatusServiceUnavailable, response.Code)
			assert.Equal(t, `[{"component":"database","status":"healthy"},{"component":"queue","status":"unhealthy","error":"context deadline exceeded"}]`+"\n", response.Body.String())
		})
	})
}

func TestHealth_ServeHTTP_Metrics(t *testing.T) {
	t.Run("records the result of each check with its duration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			health := New(&recordingLogger{}, time.Second, metrics,
				CheckFunction{Name: "database", Function: func(context.Context) error {
					time.Sleep(200 * time.Millisecond)
					return nil
				}},
				CheckFunction{Name: "queue", Function: func(context.Context) error {
					time.Sleep(300 * time.Millisecond)
					return errors.New("connection refused")
				}},
			)
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			response := httptest.NewRecorder()

			health.ServeHTTP(response, request)

			assert.Equal(t, []recordedCheck{{name: "database", duration: 200 * time.Millisecond}}, metrics.passedChecks)
			assert.Equal(t, []recordedCheck{{name: "queue", duration: 300 * time.Millisecond}}, metrics.failedChecks)
		})
	})
}

func TestHealth_ServeHTTP_Logs(t *testing.T) {
	t.Run("logs an error for each check that fails", func(t *testing.T) {
		logger := &recordingLogger{}
		health := New(logger, time.Second, discardMetrics{},
			stubHealthCheck{name: "database"},
			stubHealthCheck{name: "queue", err: errors.New("connection refused")},
		)
		request := httptest.NewRequest(http.MethodGet, "/", nil)

		health.ServeHTTP(httptest.NewRecorder(), request)

		assert.Equal(t, []string{"health check failed check=queue error=connection refused"}, logger.errors)
	})
}
