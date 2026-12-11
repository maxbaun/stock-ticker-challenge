package main

import (
	"fmt"
	"net/http"
)

func registerRoutes(api *http.ServeMux, stockTicker http.Handler) {
	api.HandleFunc("GET /{$}", func(response http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(response, "%s\n", SERVICE_NAME)
	})

	api.Handle("GET /stock-ticker", stockTicker)
}
