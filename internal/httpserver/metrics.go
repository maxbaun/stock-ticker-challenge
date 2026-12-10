package httpserver

import (
	"net/http"
	"time"
)

const (
	REQUEST_METHOD_OTHER = "OTHER"
	UNMACHED_ROUTE       = "unmatched"
)

type RequestMetrics interface {
	RequestCompleted(method string, route string, status int, duration time.Duration)
}

func WithMetrics(metrics RequestMetrics) Middleware {
	return func(next http.Handler) http.Handler {
		return withMetrics(next, metrics)
	}
}

func withMetrics(next http.Handler, metrics RequestMetrics) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: response, status: http.StatusOK}

		defer func() {
			metrics.RequestCompleted(sanitizeRequestMethodForMetrics(request.Method), routeOf(request), recorder.status, time.Since(start))
		}()

		next.ServeHTTP(recorder, request)
	})
}

func routeOf(request *http.Request) string {
	if request.Pattern == "" {
		return UNMACHED_ROUTE
	}

	return request.Pattern
}

func sanitizeRequestMethodForMetrics(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return method
	default:
		return REQUEST_METHOD_OTHER
	}
}
