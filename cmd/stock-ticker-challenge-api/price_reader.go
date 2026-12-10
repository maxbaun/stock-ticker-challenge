package main

import (
	"log/slog"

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
	Cache        cache.Settings        `envPrefix:"CACHE_"`
	CacheEnabled bool                  `default:"true" env:"CACHE_ENABLED"`
	CacheStore   memorystore.Settings  `envPrefix:"CACHE_"`
	Client       alphavantage.Settings `envPrefix:""`
	RateLimit    httplimit.Settings    `envPrefix:"RATE_LIMIT_"`
	Retry        httpretry.Settings    `envPrefix:"RETRY_"`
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
