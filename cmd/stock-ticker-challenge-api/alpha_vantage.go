package main

import (
	"errors"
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

const DAILY_CLOSES_CACHE_NAME = "alpha-vantage-daily-closes"

type alphaVantageConfig struct {
	Cache                cache.Settings        `envPrefix:"CACHE_"`
	CacheEnabled         bool                  `default:"true" env:"CACHE_ENABLED"`
	CacheRefreshInterval time.Duration         `env:"CACHE_REFRESH_INTERVAL" optional:"true"`
	CacheStore           memorystore.Settings  `envPrefix:"CACHE_"`
	Client               alphavantage.Settings `envPrefix:""`
	RateLimit            httplimit.Settings    `envPrefix:"RATE_LIMIT_"`
	Retry                httpretry.Settings    `envPrefix:"RETRY_"`
}

func (cfg alphaVantageConfig) validate() error {
	if cfg.CacheRefreshInterval == 0 {
		return nil
	}

	if !cfg.CacheEnabled {
		return errors.New("config: ALPHA_VANTAGE_CACHE_REFRESH_INTERVAL needs ALPHA_VANTAGE_CACHE_ENABLED=true")
	}

	if cfg.CacheRefreshInterval >= cfg.Cache.TimeToLive {
		return errors.New("config: ALPHA_VANTAGE_CACHE_REFRESH_INTERVAL must be less than ALPHA_VANTAGE_CACHE_TIME_TO_LIVE")
	}

	return nil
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
