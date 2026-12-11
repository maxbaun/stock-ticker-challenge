package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"stock-ticker-challenge/internal/alphavantage"
	"stock-ticker-challenge/internal/config"
	"stock-ticker-challenge/internal/health"
	"stock-ticker-challenge/internal/httpserver"
	"stock-ticker-challenge/internal/lifecycle"
	"stock-ticker-challenge/internal/logging"
	"stock-ticker-challenge/internal/metrics"
	"stock-ticker-challenge/internal/requestid"
	"stock-ticker-challenge/internal/stockticker"
)

const (
	HEALTH_CHECK_TIMEOUT       = time.Second
	REQUEST_COMPLETION_TIMEOUT = 15 * time.Second
	RESPONSE_MAX_AGE           = time.Minute
	SERVICE_NAME               = "stock-ticker-challenge-api"
)

var httpServerSettings = httpserver.Settings{
	IdleTimeout:       120 * time.Second,
	MaximumBodyBytes:  1 << 20,
	ReadHeaderTimeout: 5 * time.Second,
	ReadTimeout:       10 * time.Second,
	WriteTimeout:      15 * time.Second,
}

type Config struct {
	APIPort     string `default:"5000" env:"API_PORT"`
	HealthPort  string `default:"5001" env:"HEALTH_PORT"`
	MetricsPort string `default:"5002" env:"METRICS_PORT"`

	ShutdownDelay time.Duration `default:"5s" env:"SHUTDOWN_DELAY"`

	AlphaVantage         alphavantage.Settings `envPrefix:"ALPHA_VANTAGE_"`
	NumberOfDays         int                   `default:"7" env:"NDAYS"`
	PriceRefreshInterval time.Duration         `default:"2h" env:"PRICE_REFRESH_INTERVAL"`
	Symbol               string                `default:"MSFT" env:"SYMBOL"`

	Log logging.Settings `envPrefix:"LOG_"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %s\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	var cfg Config
	if err := config.LoadFromEnvironment(&cfg); err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	runCtx, cancel := lifecycle.WithDelayedCancel(ctx, cfg.ShutdownDelay)
	defer cancel()

	logger, err := logging.New(os.Stdout, cfg.Log, requestid.LogAttributes)
	if err != nil {
		return err
	}

	metrics := metrics.New(logger.With("component", "metrics"))

	symbol, err := stockticker.ParseSymbol(cfg.Symbol)
	if err != nil {
		return fmt.Errorf("config: SYMBOL: %w", err)
	}

	days, err := stockticker.NewNumberOfDays(cfg.NumberOfDays, alphavantage.MAXIMUM_DAILY_DAYS)
	if err != nil {
		return fmt.Errorf("config: NDAYS: %w", err)
	}

	if cfg.PriceRefreshInterval <= 0 {
		return errors.New("config: PRICE_REFRESH_INTERVAL must be more than 0")
	}

	alphaVantage := newAlphaVantageConfig(cfg.AlphaVantage, cfg.PriceRefreshInterval)

	alphaVantageClient, err := newAlphaVantageClient(alphaVantage, logger, metrics)
	if err != nil {
		return err
	}

	cachedClient, err := newCachedClient(alphaVantage, alphaVantageClient, logger, metrics)
	if err != nil {
		return err
	}

	refresher, err := stockticker.NewRefresher(stockticker.RefresherConfig{
		Interval:  cfg.PriceRefreshInterval,
		Logger:    logger.With("component", "price-refresher"),
		Metrics:   metrics.PriceRefresh(),
		Refresher: cachedClient,
		Symbol:    symbol,
	})
	if err != nil {
		return err
	}

	stockTicker := stockticker.NewHandler(stockticker.HandlerConfig{
		Days:           days,
		Logger:         logger.With("component", "stock-ticker"),
		Metrics:        metrics.StockTicker(),
		ResponseMaxAge: RESPONSE_MAX_AGE,
		Service:        stockticker.NewService(cachedClient),
		Symbol:         symbol,
	})

	api := http.NewServeMux()
	registerRoutes(api, stockTicker)

	liveness := health.New(logger.With("component", "livez"), HEALTH_CHECK_TIMEOUT, metrics.Health(),
		health.CheckFunction{Name: "price-refresher", Function: refresher.LastPassIsRecent})
	readiness := health.New(logger.With("component", "readyz"), HEALTH_CHECK_TIMEOUT, metrics.Health(),
		health.CheckFunction{Name: "price-refresher", Function: refresher.PricesLoaded})

	apiLogger := logger.With("component", "api")

	apiServer := &httpserver.Server{
		Address: ":" + cfg.APIPort,
		Handler: api,
		Middleware: []httpserver.Middleware{
			requestid.Handler,
			httpserver.WithRequestLog(apiLogger),
			httpserver.WithMetrics(metrics.HTTPServer()),
		},
		Logger:          apiLogger,
		PanicMetrics:    metrics.HTTPServer(),
		ShutdownTimeout: REQUEST_COMPLETION_TIMEOUT,
		Settings:        httpServerSettings,
	}

	healthServer := &httpserver.Server{
		Address:         ":" + cfg.HealthPort,
		Handler:         health.Probes(liveness, health.UnavailableAfter(ctx, readiness)),
		Logger:          logger.With("component", "health"),
		PanicMetrics:    metrics.HTTPServer(),
		ShutdownTimeout: REQUEST_COMPLETION_TIMEOUT,
		Settings:        httpServerSettings,
	}

	metricsServer := &httpserver.Server{
		Address:         ":" + cfg.MetricsPort,
		Handler:         metrics.Server(),
		Logger:          logger.With("component", "metrics"),
		PanicMetrics:    metrics.HTTPServer(),
		ShutdownTimeout: REQUEST_COMPLETION_TIMEOUT,
		Settings:        httpServerSettings,
	}

	return lifecycle.Run(runCtx, logger,
		lifecycle.Component{Name: "price-refresher", Run: refresher.Run},
		lifecycle.Component{Name: "api", Run: apiServer.Run},
		lifecycle.Component{Name: "health", Run: healthServer.Run},
		lifecycle.Component{Name: "metrics", Run: metricsServer.Run},
	)
}
