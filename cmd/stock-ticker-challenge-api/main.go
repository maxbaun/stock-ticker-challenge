package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"stock-ticker-challenge/internal/alphavantage"
	"stock-ticker-challenge/internal/cache"
	"stock-ticker-challenge/internal/cache/memorystore"
	"stock-ticker-challenge/internal/config"
	"stock-ticker-challenge/internal/health"
	"stock-ticker-challenge/internal/httplimit"
	"stock-ticker-challenge/internal/httpretry"
	"stock-ticker-challenge/internal/httpserver"
	"stock-ticker-challenge/internal/lifecycle"
	"stock-ticker-challenge/internal/logging"
	"stock-ticker-challenge/internal/metrics"
	"stock-ticker-challenge/internal/requestid"
	"stock-ticker-challenge/internal/stockticker"
)

const DAILY_CLOSES_CACHE_NAME = "alpha-vantage-daily-closes"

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

type alphaVantageConfig struct {
	Cache        cache.Settings        `envPrefix:"CACHE_"`
	CacheEnabled bool                  `default:"true" env:"CACHE_ENABLED"`
	CacheStore   memorystore.Settings  `envPrefix:"CACHE_"`
	Client       alphavantage.Settings `envPrefix:""`
	RateLimit    httplimit.Settings    `envPrefix:"RATE_LIMIT_"`
	Retry        httpretry.Settings    `envPrefix:"RETRY_"`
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

	priceReader, err := newPriceReader(cfg.AlphaVantage, logger, metrics)
	if err != nil {
		return err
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

	liveness := health.New(logger.With("component", "livez"), cfg.HealthCheckTimeout, metrics.Health())
	readiness := health.New(logger.With("component", "readyz"), cfg.HealthCheckTimeout, metrics.Health())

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

	return lifecycle.Run(runCtx, logger,
		lifecycle.Component{Name: "api", Run: apiServer.Run},
		lifecycle.Component{Name: "health", Run: healthServer.Run},
		lifecycle.Component{Name: "metrics", Run: metricsServer.Run},
	)
}

func newPriceReader(cfg alphaVantageConfig, logger *slog.Logger, metrics *metrics.Metrics) (stockticker.PriceReader, error) {
	limiter, err := httplimit.NewLimiter(httplimit.Config{
		Metrics:  metrics.Upstream(),
		Name:     alphavantage.UPSTREAM_NAME,
		Settings: cfg.RateLimit,
	})
	if err != nil {
		return nil, err
	}

	httpClient, err := httpretry.NewClient(httpretry.Config{
		Logger:            logger.With("component", "alpha-vantage"),
		Metrics:           metrics.Upstream(),
		Name:              alphavantage.UPSTREAM_NAME,
		Settings:          cfg.Retry,
		WaitBeforeAttempt: limiter.Wait,
	})
	if err != nil {
		return nil, err
	}

	client := alphavantage.NewClient(httpClient, cfg.Client.BaseURL, cfg.Client.APIKey, metrics.Upstream())

	if !cfg.CacheEnabled {
		logger.Info("cache off, each request calls Alpha Vantage")
		return client, nil
	}

	store, err := memorystore.New[[]stockticker.DailyClose](memorystore.Config{
		Logger:   logger.With("component", "cache-store"),
		Metrics:  metrics.Cache(),
		Name:     DAILY_CLOSES_CACHE_NAME,
		Settings: cfg.CacheStore,
	})
	if err != nil {
		return nil, err
	}

	readThrough, err := cache.NewReadThrough(cache.Config{
		Logger:   logger.With("component", "cache"),
		Metrics:  metrics.Cache(),
		Name:     DAILY_CLOSES_CACHE_NAME,
		Settings: cfg.Cache,
	}, store, alphavantage.LoadDailyCloses(client))
	if err != nil {
		return nil, err
	}

	return alphavantage.NewCachedClient(readThrough), nil
}
