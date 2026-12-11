package main

import (
	"log/slog"
	"net/http"
	"time"

	"stock-ticker-challenge/internal/alphavantage"
	"stock-ticker-challenge/internal/cache"
	"stock-ticker-challenge/internal/cache/memorystore"
	"stock-ticker-challenge/internal/httplimit"
	"stock-ticker-challenge/internal/httpretry"
	"stock-ticker-challenge/internal/metrics"
	"stock-ticker-challenge/internal/stockticker"
)

const (
	CACHE_LOAD_TIMEOUT                      = 12 * time.Second
	CACHE_MAXIMUM_ENTRIES                   = 1
	CACHE_STORE_TIMEOUT                     = time.Second
	DAILY_CLOSES_CACHE_NAME                 = "alpha-vantage-daily-closes"
	REFRESH_INTERVALS_IN_CACHE_TIME_TO_LIVE = 2
)

type alphaVantageConfig struct {
	Cache      cache.Settings
	CacheStore memorystore.Settings
	Client     alphavantage.Settings
	RateLimit  httplimit.Settings
	Retry      httpretry.Settings
}

func newAlphaVantageConfig(client alphavantage.Settings, refreshInterval time.Duration) alphaVantageConfig {
	return alphaVantageConfig{
		Cache: cache.Settings{
			LoadTimeout:  CACHE_LOAD_TIMEOUT,
			StoreTimeout: CACHE_STORE_TIMEOUT,
			TimeToLive:   REFRESH_INTERVALS_IN_CACHE_TIME_TO_LIVE * refreshInterval,
		},
		CacheStore: memorystore.Settings{MaximumEntries: CACHE_MAXIMUM_ENTRIES},
		Client:     client,
		RateLimit:  httplimit.Settings{Burst: 1, RequestsPerSecond: 1},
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

func newAlphaVantageClient(cfg alphaVantageConfig, logger *slog.Logger, metrics *metrics.Metrics) (*alphavantage.Client, error) {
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
		Transport:         alphavantage.NewRateLimitTransport(http.DefaultTransport),
		WaitBeforeAttempt: limiter.Wait,
	})
	if err != nil {
		return nil, err
	}

	return alphavantage.NewClient(httpClient, cfg.Client.BaseURL, cfg.Client.APIKey, metrics.Upstream()), nil
}

func newCachedClient(cfg alphaVantageConfig, client *alphavantage.Client, logger *slog.Logger, metrics *metrics.Metrics) (*alphavantage.CachedClient, error) {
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
