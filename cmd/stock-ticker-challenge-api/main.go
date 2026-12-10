package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"stock-ticker-challenge/internal/config"
	"stock-ticker-challenge/internal/health"
	"stock-ticker-challenge/internal/httpserver"
	"stock-ticker-challenge/internal/lifecycle"
	"stock-ticker-challenge/internal/logging"
	"stock-ticker-challenge/internal/metrics"
	"stock-ticker-challenge/internal/requestid"
)

type Config struct {
	ServiceName string `default:"stock-ticker-challenge-api" env:"SERVICE_NAME"`

	APIPort     string `default:"5000" env:"API_PORT"`
	HealthPort  string `default:"5001" env:"HEALTH_PORT"`
	MetricsPort string `default:"5002" env:"METRICS_PORT"`

	EndpointRemovalDelay     time.Duration `default:"5s" env:"ENDPOINT_REMOVAL_DELAY"`
	HealthCheckTimeout       time.Duration `default:"1s" env:"HEALTH_CHECK_TIMEOUT"`
	RequestCompletionTimeout time.Duration `default:"15s" env:"REQUEST_COMPLETION_TIMEOUT"`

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

	runCtx, cancel := lifecycle.WithDelayedCancel(ctx, cfg.EndpointRemovalDelay)
	defer cancel()

	logger, err := logging.New(os.Stdout, cfg.Log, requestid.LogAttributes)
	if err != nil {
		return err
	}

	metrics := metrics.New(logger.With("component", "metrics"))

	api := http.NewServeMux()
	registerRoutes(api, cfg)

	liveness := health.New(logger.With("component", "livez"), cfg.HealthCheckTimeout, metrics.Health())
	readiness := health.New(logger.With("component", "readyz"), cfg.HealthCheckTimeout, metrics.Health())

	apiHandler := httpserver.WithRecovery(api, logger.With("component", "api"), metrics.HTTPServer())
	apiHandler = httpserver.WithMetrics(apiHandler, metrics.HTTPServer())
	apiHandler = httpserver.WithRequestLog(apiHandler, logger.With("component", "api"))
	apiHandler = requestid.Handler(apiHandler)

	apiServer := &httpserver.Server{
		Address:         ":" + cfg.APIPort,
		Handler:         apiHandler,
		Logger:          logger.With("component", "api"),
		ShutdownTimeout: cfg.RequestCompletionTimeout,
		Settings:        cfg.HTTPServer,
	}

	healthServer := &httpserver.Server{
		Address:         ":" + cfg.HealthPort,
		Handler:         health.Probes(liveness, health.UnavailableAfter(ctx, readiness)),
		Logger:          logger.With("component", "health"),
		ShutdownTimeout: cfg.RequestCompletionTimeout,
		Settings:        cfg.HTTPServer,
	}

	metricsServer := &httpserver.Server{
		Address:         ":" + cfg.MetricsPort,
		Handler:         metrics.Server(),
		Logger:          logger.With("component", "metrics"),
		ShutdownTimeout: cfg.RequestCompletionTimeout,
		Settings:        cfg.HTTPServer,
	}

	return lifecycle.Run(runCtx, logger,
		lifecycle.Component{Name: "api", Run: apiServer.Run},
		lifecycle.Component{Name: "health", Run: healthServer.Run},
		lifecycle.Component{Name: "metrics", Run: metricsServer.Run},
	)
}
