package metrics

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type HTTPServer struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	panics   *prometheus.CounterVec
}

func (metrics *Metrics) HTTPServer() *HTTPServer {
	return metrics.httpServer
}

func newHTTPServer(registry *prometheus.Registry) *HTTPServer {
	return &HTTPServer{
		requests: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "http_server_requests_total",
			Help: "HTTP requests that the server completed.",
		}, []string{"method", "route", "status"}),
		duration: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name: "http_server_request_duration_seconds",
			Help: "Time to complete an HTTP request.",
		}, []string{"method", "route"}),
		panics: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "http_server_panics_total",
			Help: "Panics in a handler. Each one is a bug.",
		}, []string{"route"}),
	}
}

func (server *HTTPServer) RequestCompleted(method string, route string, status int, duration time.Duration) {
	server.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	server.duration.WithLabelValues(method, route).Observe(duration.Seconds())
}

func (server *HTTPServer) HandlerPanicked(route string) {
	server.panics.WithLabelValues(route).Inc()
}
