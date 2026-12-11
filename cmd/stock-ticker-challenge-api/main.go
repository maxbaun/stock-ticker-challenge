package main

import (
	"context"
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

type Config struct {
	ServiceName string `default:"stock-ticker-challenge-api" env:"SERVICE_NAME"`

	APIPort     string `default:"5000" env:"API_PORT"`
	HealthPort  string `default:"5001" env:"HEALTH_PORT"`
	MetricsPort string `default:"5002" env:"METRICS_PORT"`

	EndpointRemovalDelay     time.Duration `default:"5s" env:"ENDPOINT_REMOVAL_DELAY"`
	HealthCheckTimeout       time.Duration `default:"1s" env:"HEALTH_CHECK_TIMEOUT"`
	RequestCompletionTimeout time.Duration `default:"15s" env:"REQUEST_COMPLETION_TIMEOUT"`

	AlphaVantage   alphaVantageConfig `envPrefix:"ALPHA_VANTAGE_"`
	NumberOfDays   int                `env:"NDAYS"`
	ResponseMaxAge time.Duration      `default:"60s" env:"RESPONSE_MAX_AGE"`
	Symbol         string             `env:"SYMBOL"`

	HTTPServer httpserver.Settings `envPrefix:"HTTP_SERVER_"`
	Log        logging.Settings    `envPrefix:"LOG_"`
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

	if err := cfg.validateTimeouts(); err != nil {
		return err
	}

	runCtx, cancel := lifecycle.WithDelayedCancel(ctx, cfg.EndpointRemovalDelay)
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

	if err := cfg.AlphaVantage.validate(); err != nil {
		return err
	}

	alphaVantageClient, err := newAlphaVantageClient(cfg.AlphaVantage, logger, metrics)
	if err != nil {
		return err
	}

	var priceReader stockticker.PriceReader = alphaVantageClient
	components := []lifecycle.Component{}
	var livenessChecks, readinessChecks []health.Check

	if cfg.AlphaVantage.CacheEnabled {
		cachedClient, err := newCachedClient(cfg.AlphaVantage, alphaVantageClient, logger, metrics)
		if err != nil {
			return err
		}
		priceReader = cachedClient

		if cfg.AlphaVantage.CacheRefreshInterval > 0 {
			refresher, err := stockticker.NewRefresher(stockticker.RefresherConfig{
				Interval:  cfg.AlphaVantage.CacheRefreshInterval,
				Logger:    logger.With("component", "price-refresher"),
				Metrics:   metrics.PriceRefresh(),
				Refresher: cachedClient,
				Symbols:   []stockticker.Symbol{symbol},
			})
			if err != nil {
				return err
			}

			components = append(components, lifecycle.Component{Name: "price-refresher", Run: refresher.Run})
			livenessChecks = append(livenessChecks, health.CheckFunction{Name: "price-refresher", Function: refresher.LastPassIsRecent})
			readinessChecks = append(readinessChecks, health.CheckFunction{Name: "price-refresher", Function: refresher.PricesLoaded})
		}
	} else {
		logger.Info("cache off, each request calls Alpha Vantage")
	}

	stockTicker := stockticker.NewHandler(stockticker.HandlerConfig{
		Days:           days,
		Logger:         logger.With("component", "stock-ticker"),
		Metrics:        metrics.StockTicker(),
		ResponseMaxAge: cfg.ResponseMaxAge,
		Service:        stockticker.NewService(priceReader),
		Symbol:         symbol,
	})

	api := http.NewServeMux()
	registerRoutes(api, cfg, stockTicker)

	liveness := health.New(logger.With("component", "livez"), cfg.HealthCheckTimeout, metrics.Health(), livenessChecks...)
	readiness := health.New(logger.With("component", "readyz"), cfg.HealthCheckTimeout, metrics.Health(), readinessChecks...)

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
		ShutdownTimeout: cfg.RequestCompletionTimeout,
		Settings:        cfg.HTTPServer,
	}

	healthServer := &httpserver.Server{
		Address:         ":" + cfg.HealthPort,
		Handler:         health.Probes(liveness, health.UnavailableAfter(ctx, readiness)),
		Logger:          logger.With("component", "health"),
		PanicMetrics:    metrics.HTTPServer(),
		ShutdownTimeout: cfg.RequestCompletionTimeout,
		Settings:        cfg.HTTPServer,
	}

	metricsServer := &httpserver.Server{
		Address:         ":" + cfg.MetricsPort,
		Handler:         metrics.Server(),
		Logger:          logger.With("component", "metrics"),
		PanicMetrics:    metrics.HTTPServer(),
		ShutdownTimeout: cfg.RequestCompletionTimeout,
		Settings:        cfg.HTTPServer,
	}

	components = append(components,
		lifecycle.Component{Name: "api", Run: apiServer.Run},
		lifecycle.Component{Name: "health", Run: healthServer.Run},
		lifecycle.Component{Name: "metrics", Run: metricsServer.Run},
	)

	return lifecycle.Run(runCtx, logger, components...)
}
