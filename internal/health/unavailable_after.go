package health

import (
	"context"
	"net/http"
)

func UnavailableAfter(ctx context.Context, next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if ctx.Err() != nil {
			http.Error(response, "the process is terminating", http.StatusServiceUnavailable)
			return
		}

		next.ServeHTTP(response, request)
	})
}
