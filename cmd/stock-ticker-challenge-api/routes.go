package main

import (
	"fmt"
	"net/http"
)

func registerRoutes(api *http.ServeMux, cfg Config, stockTicker http.Handler) {
	api.HandleFunc("GET /{$}", func(response http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(response, "%s\n", cfg.ServiceName)
	})

	api.Handle("GET /stock-ticker", stockTicker)
}
