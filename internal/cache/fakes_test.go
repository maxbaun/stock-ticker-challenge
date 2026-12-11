package cache

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/stockticker"
)

type requestIDKey struct{}

type loadResult struct {
	closes []stockticker.DailyClose
	err    error
}

type scriptedReader struct {
	mutex   sync.Mutex
	results []loadResult
	loads   int
}

func (reader *scriptedReader) DailyCloses(context.Context, stockticker.Symbol) ([]stockticker.DailyClose, error) {
	reader.mutex.Lock()
	defer reader.mutex.Unlock()

	result := reader.results[min(reader.loads, len(reader.results)-1)]
	reader.loads++

	return result.closes, result.err
}

func (reader *scriptedReader) loadCount() int {
	reader.mutex.Lock()
	defer reader.mutex.Unlock()

	return reader.loads
}

type gatedReader struct {
	release chan struct{}
	result  loadResult
	mutex   sync.Mutex
	loads   int
}

func (reader *gatedReader) DailyCloses(context.Context, stockticker.Symbol) ([]stockticker.DailyClose, error) {
	reader.mutex.Lock()
	reader.loads++
	reader.mutex.Unlock()

	<-reader.release

	return reader.result.closes, reader.result.err
}

func (reader *gatedReader) loadCount() int {
	reader.mutex.Lock()
	defer reader.mutex.Unlock()

	return reader.loads
}

type readerFunc func(ctx context.Context, symbol stockticker.Symbol) ([]stockticker.DailyClose, error)

func (function readerFunc) DailyCloses(ctx context.Context, symbol stockticker.Symbol) ([]stockticker.DailyClose, error) {
	return function(ctx, symbol)
}

type mapStore struct {
	mutex   sync.Mutex
	entries map[stockticker.Symbol]Entry
}

func newMapStore() *mapStore {
	return &mapStore{entries: make(map[stockticker.Symbol]Entry)}
}

func (store *mapStore) Get(symbol stockticker.Symbol) (Entry, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	entry, found := store.entries[symbol]

	return entry, found
}

func (store *mapStore) Set(symbol stockticker.Symbol, entry Entry) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.entries[symbol] = entry
}

type recordingLogger struct {
	mutex    sync.Mutex
	debugs   []string
	contexts []context.Context
}

func (logger *recordingLogger) DebugContext(ctx context.Context, msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	logger.debugs = append(logger.debugs, formatLine(msg, args))
	logger.contexts = append(logger.contexts, ctx)
}

func (logger *recordingLogger) debugMessages() []string {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	return append([]string(nil), logger.debugs...)
}

func (logger *recordingLogger) recordedContexts() []context.Context {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	return append([]context.Context(nil), logger.contexts...)
}

type recordingMetrics struct {
	mutex          sync.Mutex
	hits           int
	stales         int
	misses         int
	skips          int
	succeededLoads []time.Duration
	failedLoads    []time.Duration
}

func (metrics *recordingMetrics) Hit(string) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.hits++
}

func (metrics *recordingMetrics) Stale(string) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.stales++
}

func (metrics *recordingMetrics) Miss(string) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.misses++
}

func (metrics *recordingMetrics) RefreshSkipped(string) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.skips++
}

func (metrics *recordingMetrics) LoadSucceeded(_ string, duration time.Duration) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.succeededLoads = append(metrics.succeededLoads, duration)
}

func (metrics *recordingMetrics) LoadFailed(_ string, duration time.Duration) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.failedLoads = append(metrics.failedLoads, duration)
}

func (metrics *recordingMetrics) counts() (hits int, stales int, misses int, skips int) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	return metrics.hits, metrics.stales, metrics.misses, metrics.skips
}

func (metrics *recordingMetrics) loadDurations() (succeeded []time.Duration, failed []time.Duration) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	return append([]time.Duration(nil), metrics.succeededLoads...), append([]time.Duration(nil), metrics.failedLoads...)
}

func formatLine(msg string, args []any) string {
	var line strings.Builder
	line.WriteString(msg)
	for index := 0; index+1 < len(args); index += 2 {
		fmt.Fprintf(&line, " %v=%v", args[index], args[index+1])
	}

	return line.String()
}

func testSymbol(t *testing.T) stockticker.Symbol {
	t.Helper()

	symbol, err := stockticker.ParseSymbol("MSFT")
	require.NoError(t, err)

	return symbol
}

func testCloses(price float64) []stockticker.DailyClose {
	return []stockticker.DailyClose{{Date: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: price}}
}

var testSettings = Settings{
	LoadTimeout:     time.Second,
	RefreshInterval: time.Hour,
	TimeToLive:      2 * time.Hour,
}

func newTestCache(reader stockticker.PriceReader) (*ReadThrough, *recordingLogger, *recordingMetrics) {
	logger := &recordingLogger{}
	metrics := &recordingMetrics{}
	cache := NewReadThrough(Config{
		Logger:   logger,
		Metrics:  metrics,
		Name:     "daily-closes",
		Settings: testSettings,
	}, newMapStore(), reader)

	return cache, logger, metrics
}
