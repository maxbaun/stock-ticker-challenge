package metrics

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	MetricsPath = "/"
)

type Logger interface {
	Error(msg string, args ...any)
}

type Metrics struct {
	logger       Logger
	registry     *prometheus.Registry
	health       *Health
	httpServer   *HTTPServer
	upstream     *Upstream
	cache        *Cache
	stockTicker  *StockTicker
	priceRefresh *PriceRefresh
}

func New(logger Logger) *Metrics {
	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	return &Metrics{
		logger:       logger,
		registry:     registry,
		health:       newHealth(registry),
		httpServer:   newHTTPServer(registry),
		upstream:     newUpstream(registry),
		cache:        newCache(registry),
		stockTicker:  newStockTicker(registry),
		priceRefresh: newPriceRefresh(registry),
	}
}

func (metrics *Metrics) Server() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET "+MetricsPath, promhttp.HandlerFor(metrics.registry, promhttp.HandlerOpts{
		ErrorLog: scrapeErrorLog{logger: metrics.logger},
	}))

	return mux
}

type scrapeErrorLog struct {
	logger Logger
}

func (errorLog scrapeErrorLog) Println(values ...any) {
	errorLog.logger.Error("metrics scrape failed", "error", strings.TrimSuffix(fmt.Sprintln(values...), "\n"))
}
