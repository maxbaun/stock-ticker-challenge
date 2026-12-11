package httpserver

import (
	"context"
	"fmt"
	"net/http"
	"runtime/debug"
)

type RecoveryLogger interface {
	ErrorContext(ctx context.Context, msg string, args ...any)
}

type PanicMetrics interface {
	HandlerPanicked(route string)
}

func withRecovery(next http.Handler, logger RecoveryLogger, metrics PanicMetrics) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		recorder := &responseStartRecorder{ResponseWriter: response}

		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			if recovered == http.ErrAbortHandler {
				panic(recovered)
			}

			metrics.HandlerPanicked(routeOf(request))
			logger.ErrorContext(request.Context(), "handler panicked", "method", request.Method, "path", request.URL.Path, "panic", fmt.Sprint(recovered), "stack", string(debug.Stack()))

			if recorder.started {
				panic(http.ErrAbortHandler)
			}

			http.Error(response, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}()

		next.ServeHTTP(recorder, request)
	})
}

type responseStartRecorder struct {
	http.ResponseWriter
	started bool
}

func (recorder *responseStartRecorder) WriteHeader(status int) {
	if status >= http.StatusOK {
		recorder.started = true
	}

	recorder.ResponseWriter.WriteHeader(status)
}

func (recorder *responseStartRecorder) Write(body []byte) (int, error) {
	recorder.started = true
	return recorder.ResponseWriter.Write(body)
}

func (recorder *responseStartRecorder) FlushError() error {
	recorder.started = true
	return http.NewResponseController(recorder.ResponseWriter).Flush()
}

func (recorder *responseStartRecorder) Unwrap() http.ResponseWriter {
	return recorder.ResponseWriter
}
