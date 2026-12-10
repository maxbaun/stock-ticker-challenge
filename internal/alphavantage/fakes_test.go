package alphavantage

import (
	"context"
	"sync"
	"time"

	"stock-ticker-challenge/internal/stockticker"
)

type recordingMetrics struct {
	calls []string
}

func (metrics *recordingMetrics) ResponseSucceeded(upstream string) {
	metrics.calls = append(metrics.calls, "ResponseSucceeded "+upstream)
}

func (metrics *recordingMetrics) ResponseRejected(upstream string) {
	metrics.calls = append(metrics.calls, "ResponseRejected "+upstream)
}

func (metrics *recordingMetrics) SymbolNotFound(upstream string) {
	metrics.calls = append(metrics.calls, "SymbolNotFound "+upstream)
}

func (metrics *recordingMetrics) ResponseNotValid(upstream string) {
	metrics.calls = append(metrics.calls, "ResponseNotValid "+upstream)
}

type fakeDailyCloseLoader struct {
	mutex  sync.Mutex
	closes []stockticker.DailyClose
	err    error
	keys   []string
}

func (loader *fakeDailyCloseLoader) load(_ context.Context, key string) ([]stockticker.DailyClose, error) {
	loader.mutex.Lock()
	defer loader.mutex.Unlock()

	loader.keys = append(loader.keys, key)

	return loader.closes, loader.err
}

func (loader *fakeDailyCloseLoader) loadedKeys() []string {
	loader.mutex.Lock()
	defer loader.mutex.Unlock()

	return append([]string(nil), loader.keys...)
}

type discardLogger struct{}

func (discardLogger) DebugContext(context.Context, string, ...any) {}

func (discardLogger) ErrorContext(context.Context, string, ...any) {}

type discardCacheMetrics struct{}

func (discardCacheMetrics) Hit(string) {}

func (discardCacheMetrics) Miss(string) {}

func (discardCacheMetrics) LoadSucceeded(string, time.Duration) {}

func (discardCacheMetrics) LoadFailed(string, time.Duration) {}

func (discardCacheMetrics) StoreReadFailed(string, string) {}

func (discardCacheMetrics) StoreWriteFailed(string, string) {}

func (discardCacheMetrics) EntryEvicted(string) {}

func (discardCacheMetrics) EntryCountChanged(string, int) {}
