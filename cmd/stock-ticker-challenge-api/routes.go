package main

import (
	"net/http"
)

func registerRoutes(api *http.ServeMux, stockTicker http.Handler) {
	api.Handle("GET /stock-ticker", stockTicker)
}
