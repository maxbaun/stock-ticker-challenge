package httpserver

import (
	"context"
	"net/http"
	"time"
)

type RequestLogger interface {
	DebugContext(ctx context.Context, msg string, args ...any)
}

func WithRequestLog(logger RequestLogger) Middleware {
	return func(next http.Handler) http.Handler {
		return withRequestLog(next, logger)
	}
}

func withRequestLog(next http.Handler, logger RequestLogger) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: response, status: http.StatusOK}

		logger.DebugContext(request.Context(), "request started", "method", request.Method, "path", request.URL.Path)

		handlerReturned := false
		defer func() {
			message := "request completed"
			if !handlerReturned {
				message = "request aborted"
			}

			logger.DebugContext(request.Context(), message, "method", request.Method, "path", request.URL.Path, "status", recorder.status, "duration", time.Since(start).Round(time.Microsecond))
		}()

		next.ServeHTTP(recorder, request)
		handlerReturned = true
	})
}
