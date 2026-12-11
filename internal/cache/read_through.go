package cache

import (
	"context"
	"time"

	"stock-ticker-challenge/internal/sharedcall"
	"stock-ticker-challenge/internal/stockticker"
)

type Logger interface {
	DebugContext(ctx context.Context, msg string, args ...any)
}

type Metrics interface {
	Hit(name string)
	Stale(name string)
	Miss(name string)

	LoadSucceeded(name string, duration time.Duration)
	LoadFailed(name string, duration time.Duration)

	RefreshSkipped(name string)
}

type Settings struct {
	LoadTimeout     time.Duration
	RefreshInterval time.Duration
	TimeToLive      time.Duration
}

type Config struct {
	Logger  Logger
	Metrics Metrics
	Name    string
	Settings
}

type ReadThrough struct {
	config      Config
	store       Store
	reader      stockticker.PriceReader
	sharedLoads sharedcall.Group[stockticker.Symbol, []stockticker.DailyClose]
}

func NewReadThrough(config Config, store Store, reader stockticker.PriceReader) *ReadThrough {
	return &ReadThrough{
		config: config,
		store:  store,
		reader: reader,
	}
}

func (cache *ReadThrough) DailyCloses(ctx context.Context, symbol stockticker.Symbol) ([]stockticker.DailyClose, error) {
	if entry, found := cache.store.Get(symbol); found {
		if time.Since(entry.StoredAt) < cache.config.TimeToLive {
			cache.config.Metrics.Hit(cache.config.Name)
			cache.config.Logger.DebugContext(ctx, "cache hit", "symbol", symbol.String())
		} else {
			cache.config.Metrics.Stale(cache.config.Name)
			cache.config.Logger.DebugContext(ctx, "cache stale, serves the stored value", "symbol", symbol.String(), "stored_at", entry.StoredAt)
		}

		return entry.DailyCloses, nil
	}

	cache.config.Metrics.Miss(cache.config.Name)
	cache.config.Logger.DebugContext(ctx, "cache miss, waits for the load", "symbol", symbol.String())

	return cache.sharedLoads.Do(ctx, symbol, func(detachedContext context.Context) ([]stockticker.DailyClose, error) {
		return cache.loadAndStore(detachedContext, symbol)
	})
}

func (cache *ReadThrough) Refresh(ctx context.Context, symbol stockticker.Symbol) error {
	if entry, found := cache.store.Get(symbol); found && time.Since(entry.StoredAt) < cache.config.RefreshInterval {
		cache.config.Metrics.RefreshSkipped(cache.config.Name)
		cache.config.Logger.DebugContext(ctx, "refresh skipped, the stored value is from this interval", "symbol", symbol.String(), "stored_at", entry.StoredAt)

		return nil
	}

	_, err := cache.sharedLoads.Do(ctx, symbol, func(detachedContext context.Context) ([]stockticker.DailyClose, error) {
		return cache.loadAndStore(detachedContext, symbol)
	})

	return err
}

func (cache *ReadThrough) loadAndStore(detachedContext context.Context, symbol stockticker.Symbol) ([]stockticker.DailyClose, error) {
	ctx, cancel := context.WithTimeout(detachedContext, cache.config.LoadTimeout)
	defer cancel()

	start := time.Now()
	closes, err := cache.reader.DailyCloses(ctx, symbol)
	duration := time.Since(start)

	if err != nil {
		cache.config.Metrics.LoadFailed(cache.config.Name, duration)
		cache.config.Logger.DebugContext(detachedContext, "load failed", "symbol", symbol.String(), "duration", duration, "error", err)

		return nil, err
	}

	cache.config.Metrics.LoadSucceeded(cache.config.Name, duration)
	cache.config.Logger.DebugContext(detachedContext, "load succeeded", "symbol", symbol.String(), "duration", duration)

	cache.store.Set(symbol, Entry{DailyCloses: closes, StoredAt: time.Now()})

	return closes, nil
}
