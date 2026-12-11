package main

import (
	"log/slog"
	"net/http"
	"time"

	"stock-ticker-challenge/internal/alphavantage"
	"stock-ticker-challenge/internal/cache"
	"stock-ticker-challenge/internal/cache/memorystore"
	"stock-ticker-challenge/internal/httpretry"
	"stock-ticker-challenge/internal/metrics"
)

const (
	cacheLoadTimeout                  = 12 * time.Second
	dailyClosesCacheName              = "alpha-vantage-daily-closes"
	refreshIntervalsInCacheTimeToLive = 2
)

type alphaVantageConfig struct {
	Cache  cache.Settings
	Client alphavantage.Settings
	Retry  httpretry.Settings
}

func newAlphaVantageConfig(client alphavantage.Settings, refreshInterval time.Duration) alphaVantageConfig {
	return alphaVantageConfig{
		Cache: cache.Settings{
			LoadTimeout:     cacheLoadTimeout,
			RefreshInterval: refreshInterval,
			TimeToLive:      refreshIntervalsInCacheTimeToLive * refreshInterval,
		},
		Client: client,
		Retry: httpretry.Settings{
			AttemptTimeout:          3 * time.Second,
			InitialBackoff:          200 * time.Millisecond,
			Jitter:                  0.2,
			MaximumAttempts:         3,
			MaximumBackoff:          2 * time.Second,
			MaximumDrainedBodyBytes: 64 << 10,
		},
	}
}

func newAlphaVantageClient(cfg alphaVantageConfig, logger *slog.Logger, metrics *metrics.Metrics) *alphavantage.Client {
	httpClient := httpretry.NewClient(httpretry.Config{
		Logger:    logger.With("component", "alpha-vantage"),
		Metrics:   metrics.Upstream(),
		Name:      alphavantage.UpstreamName,
		Settings:  cfg.Retry,
		Transport: alphavantage.NewRateLimitTransport(http.DefaultTransport),
	})

	return alphavantage.NewClient(httpClient, cfg.Client.BaseURL, cfg.Client.APIKey, metrics.Upstream())
}

func newCachedClient(cfg alphaVantageConfig, client *alphavantage.Client, logger *slog.Logger, metrics *metrics.Metrics) *cache.ReadThrough {
	return cache.NewReadThrough(cache.Config{
		Logger:   logger.With("component", "cache"),
		Metrics:  metrics.Cache(),
		Name:     dailyClosesCacheName,
		Settings: cfg.Cache,
	}, memorystore.New(), client)
}
