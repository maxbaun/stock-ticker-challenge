package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRegisterRoutes(t *testing.T) {
	t.Run("returns the service name for GET /", func(t *testing.T) {
		api := http.NewServeMux()
		registerRoutes(api, Config{ServiceName: "stock-ticker-challenge-api"})
		response := httptest.NewRecorder()

		api.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "stock-ticker-challenge-api\n", response.Body.String())
	})

	t.Run("returns 404 for a path under /", func(t *testing.T) {
		api := http.NewServeMux()
		registerRoutes(api, Config{ServiceName: "stock-ticker-challenge-api"})
		response := httptest.NewRecorder()

		api.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/path-under-slash", nil))

		assert.Equal(t, http.StatusNotFound, response.Code)
	})

	t.Run("returns 405 for a POST to /", func(t *testing.T) {
		api := http.NewServeMux()
		registerRoutes(api, Config{ServiceName: "stock-ticker-challenge-api"})
		response := httptest.NewRecorder()

		api.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/", nil))

		assert.Equal(t, http.StatusMethodNotAllowed, response.Code)
	})
}
