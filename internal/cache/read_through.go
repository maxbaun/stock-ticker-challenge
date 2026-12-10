package cache

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"stock-ticker-challenge/internal/sharedcall"
)

type Logger interface {
	DebugContext(ctx context.Context, msg string, args ...any)
	ErrorContext(ctx context.Context, msg string, args ...any)
}

type Metrics interface {
	Hit(name string)

	Miss(name string)
	LoadSucceeded(name string, duration time.Duration)

	LoadFailed(name string, duration time.Duration)

	StoreReadFailed(name string, reason string)
	StoreWriteFailed(name string, reason string)
}

const (
	STORE_FAILURE_REASON_ERROR   = "error"
	STORE_FAILURE_REASON_TIMEOUT = "timeout"
)

type Settings struct {
	LoadTimeout  time.Duration `default:"12s" env:"LOAD_TIMEOUT"`
	StoreTimeout time.Duration `default:"1s" env:"STORE_TIMEOUT"`
	TimeToLive   time.Duration `default:"1h" env:"TIME_TO_LIVE"`
}

type Config struct {
	Logger  Logger
	Metrics Metrics
	Name    string
	Settings
}

type LoadFunc[V any] func(ctx context.Context, key string) (V, error)

type ReadThrough[V any] struct {
	config      Config
	store       Store[V]
	load        LoadFunc[V]
	sharedLoads sharedcall.Group[string, V]
}

func NewReadThrough[V any](config Config, store Store[V], load LoadFunc[V]) (*ReadThrough[V], error) {
	cache := &ReadThrough[V]{
		config: config,
		store:  store,
		load:   load,
	}

	if err := cache.validate(); err != nil {
		return nil, err
	}

	return cache, nil
}

func (cache *ReadThrough[V]) Get(ctx context.Context, key string) (V, error) {
	if value, found := cache.readStore(ctx, key); found {
		cache.config.Metrics.Hit(cache.config.Name)
		cache.config.Logger.DebugContext(ctx, "cache hit", "key", key)

		return value, nil
	}

	cache.config.Metrics.Miss(cache.config.Name)
	cache.config.Logger.DebugContext(ctx, "cache miss, waits for the load", "key", key)

	return cache.sharedLoads.Do(ctx, key, func(detachedContext context.Context) (V, error) {
		return cache.loadAndStore(detachedContext, key)
	})
}

func (cache *ReadThrough[V]) Refresh(ctx context.Context, key string) error {
	_, err := cache.sharedLoads.Do(ctx, key, func(detachedContext context.Context) (V, error) {
		return cache.loadAndStore(detachedContext, key)
	})

	return err
}

func (cache *ReadThrough[V]) readStore(ctx context.Context, key string) (value V, found bool) {
	storeContext, cancel := context.WithTimeout(ctx, cache.config.StoreTimeout)
	defer cancel()

	value, found, err := cache.store.Get(storeContext, key)
	if err != nil {
		cache.config.Metrics.StoreReadFailed(cache.config.Name, storeFailureReason(err))
		cache.config.Logger.ErrorContext(ctx, "store read failed, loads the value", "key", key, "error", err)
		return value, false
	}

	return value, found
}

func (cache *ReadThrough[V]) loadAndStore(detachedContext context.Context, key string) (V, error) {
	ctx, cancel := context.WithTimeout(detachedContext, cache.config.LoadTimeout)
	defer cancel()

	start := time.Now()
	value, err := cache.loadWithPanicRecovery(ctx, key)
	duration := time.Since(start)

	if err != nil {
		cache.config.Metrics.LoadFailed(cache.config.Name, duration)
		cache.config.Logger.DebugContext(detachedContext, "load failed", "key", key, "duration", duration, "error", err)

		return value, err
	}

	cache.config.Metrics.LoadSucceeded(cache.config.Name, duration)
	cache.config.Logger.DebugContext(detachedContext, "load succeeded", "key", key, "duration", duration)

	cache.writeStore(detachedContext, key, value)

	return value, nil
}

func (cache *ReadThrough[V]) writeStore(ctx context.Context, key string, value V) {
	storeContext, cancel := context.WithTimeout(ctx, cache.config.StoreTimeout)
	defer cancel()

	if err := cache.store.Set(storeContext, key, value, cache.config.TimeToLive); err != nil {
		cache.config.Metrics.StoreWriteFailed(cache.config.Name, storeFailureReason(err))
		cache.config.Logger.ErrorContext(ctx, "store write failed", "key", key, "error", err)
	}
}

func storeFailureReason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return STORE_FAILURE_REASON_TIMEOUT
	}

	return STORE_FAILURE_REASON_ERROR
}

func (cache *ReadThrough[V]) loadWithPanicRecovery(ctx context.Context, key string) (value V, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			cache.config.Logger.ErrorContext(ctx, "load panicked", "key", key, "panic", fmt.Sprint(recovered), "stack", string(debug.Stack()))
			err = fmt.Errorf("load for %s panicked: %v", key, recovered)
		}
	}()

	return cache.load(ctx, key)
}

func (cache *ReadThrough[V]) validate() error {
	config := cache.config
	var problems []error

	if config.Name == "" {
		problems = append(problems, errors.New("Name is empty"))
	}

	if config.TimeToLive <= 0 {
		problems = append(problems, errors.New("TimeToLive must be more than 0"))
	}

	if config.LoadTimeout <= 0 {
		problems = append(problems, errors.New("LoadTimeout must be more than 0"))
	}

	if config.StoreTimeout <= 0 {
		problems = append(problems, errors.New("StoreTimeout must be more than 0"))
	}

	if config.Logger == nil {
		problems = append(problems, errors.New("Logger is nil"))
	}

	if config.Metrics == nil {
		problems = append(problems, errors.New("Metrics is nil"))
	}

	if cache.store == nil {
		problems = append(problems, errors.New("store is nil"))
	}

	if cache.load == nil {
		problems = append(problems, errors.New("load is nil"))
	}

	if len(problems) > 0 {
		return fmt.Errorf("cache config: %w", errors.Join(problems...))
	}

	return nil
}
