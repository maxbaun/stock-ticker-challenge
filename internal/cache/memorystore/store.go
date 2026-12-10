package memorystore

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type Logger interface {
	DebugContext(ctx context.Context, msg string, args ...any)
}

type Metrics interface {
	EntryEvicted(name string)
	EntryCountChanged(name string, count int)
}

type Settings struct {
	MaximumEntries int `default:"1000" env:"MAXIMUM_ENTRIES"`
}

type Config struct {
	Logger  Logger
	Metrics Metrics
	Name    string
	Settings
}

type Store[V any] struct {
	config Config

	mutex   sync.Mutex
	entries map[string]entry[V]
}

type entry[V any] struct {
	value     V
	expiresAt time.Time
}

func New[V any](config Config) (*Store[V], error) {
	if err := config.validate(); err != nil {
		return nil, err
	}

	return &Store[V]{
		config:  config,
		entries: make(map[string]entry[V]),
	}, nil
}

func (store *Store[V]) Get(_ context.Context, key string) (value V, found bool, err error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	stored, found := store.entries[key]
	if !found || !time.Now().Before(stored.expiresAt) {
		return value, false, nil
	}

	return stored.value, true, nil
}

func (store *Store[V]) Set(ctx context.Context, key string, value V, timeToLive time.Duration) error {
	store.mutex.Lock()
	evictedKey, evicted := store.evictWhenFull(key)
	store.entries[key] = entry[V]{value: value, expiresAt: time.Now().Add(timeToLive)}
	entryCount := len(store.entries)
	store.mutex.Unlock()

	if evicted {
		store.config.Metrics.EntryEvicted(store.config.Name)
		store.config.Logger.DebugContext(ctx, "store full, removed a random key", "key", key, "removed_key", evictedKey)
	}

	store.config.Metrics.EntryCountChanged(store.config.Name, entryCount)

	return nil
}

func (store *Store[V]) evictWhenFull(newKey string) (evictedKey string, evicted bool) {
	if _, found := store.entries[newKey]; found || len(store.entries) < store.config.MaximumEntries {
		return evictedKey, false
	}

	for evictedKey = range store.entries {
		break
	}

	delete(store.entries, evictedKey)

	return evictedKey, true
}

func (config Config) validate() error {
	var problems []error

	if config.Name == "" {
		problems = append(problems, errors.New("Name is empty"))
	}

	if config.MaximumEntries < 1 {
		problems = append(problems, errors.New("MaximumEntries must be 1 or more"))
	}

	if config.Logger == nil {
		problems = append(problems, errors.New("Logger is nil"))
	}

	if config.Metrics == nil {
		problems = append(problems, errors.New("Metrics is nil"))
	}

	if len(problems) > 0 {
		return fmt.Errorf("memorystore config: %w", errors.Join(problems...))
	}

	return nil
}
