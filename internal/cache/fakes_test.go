package cache

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/cache/memorystore"
)

type requestIDKey struct{}

type loadResult struct {
	value string
	err   error
}

type scriptedLoader struct {
	mutex   sync.Mutex
	results map[string][]loadResult
	loads   map[string]int
}

func (loader *scriptedLoader) load(_ context.Context, key string) (string, error) {
	loader.mutex.Lock()
	defer loader.mutex.Unlock()

	if loader.loads == nil {
		loader.loads = make(map[string]int)
	}

	results := loader.results[key]
	result := results[min(loader.loads[key], len(results)-1)]
	loader.loads[key]++

	return result.value, result.err
}

func (loader *scriptedLoader) loadCount(key string) int {
	loader.mutex.Lock()
	defer loader.mutex.Unlock()

	return loader.loads[key]
}

type gatedLoader struct {
	release chan struct{}
	result  loadResult
	mutex   sync.Mutex
	loads   int
}

func (loader *gatedLoader) load(context.Context, string) (string, error) {
	loader.mutex.Lock()
	loader.loads++
	loader.mutex.Unlock()

	<-loader.release

	return loader.result.value, loader.result.err
}

func (loader *gatedLoader) loadCount() int {
	loader.mutex.Lock()
	defer loader.mutex.Unlock()

	return loader.loads
}

func newTestMemoryStore(t *testing.T) *memorystore.Store[string] {
	t.Helper()

	store, err := memorystore.New[string](memorystore.Config{
		Name:     "users",
		Settings: memorystore.Settings{MaximumEntries: 10},
		Logger:   &recordingLogger{},
		Metrics:  discardStoreMetrics{},
	})
	require.NoError(t, err)

	return store
}

type discardStoreMetrics struct{}

func (discardStoreMetrics) EntryEvicted(string) {}

func (discardStoreMetrics) EntryCountChanged(string, int) {}

type failingStore struct {
	readErr  error
	writeErr error
}

func (store *failingStore) Get(context.Context, string) (string, bool, error) {
	return "", false, store.readErr
}

func (store *failingStore) Set(context.Context, string, string, time.Duration) error {
	return store.writeErr
}

type recordingStore struct {
	Store[string]
	mutex sync.Mutex
	reads int
}

func (store *recordingStore) Get(ctx context.Context, key string) (string, bool, error) {
	store.mutex.Lock()
	store.reads++
	store.mutex.Unlock()

	return store.Store.Get(ctx, key)
}

func (store *recordingStore) readCount() int {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return store.reads
}

type blockingStore struct {
	blockReads  bool
	blockWrites bool
}

func (store *blockingStore) Get(ctx context.Context, _ string) (string, bool, error) {
	if store.blockReads {
		<-ctx.Done()
		return "", false, ctx.Err()
	}

	return "", false, nil
}

func (store *blockingStore) Set(ctx context.Context, _ string, _ string, _ time.Duration) error {
	if store.blockWrites {
		<-ctx.Done()
		return ctx.Err()
	}

	return nil
}

type recordingLogger struct {
	mutex    sync.Mutex
	debugs   []string
	errors   []string
	contexts []context.Context
}

func (logger *recordingLogger) DebugContext(ctx context.Context, msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	logger.debugs = append(logger.debugs, formatLine(msg, args))
	logger.contexts = append(logger.contexts, ctx)
}

func (logger *recordingLogger) ErrorContext(ctx context.Context, msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	logger.errors = append(logger.errors, formatLine(msg, args))
	logger.contexts = append(logger.contexts, ctx)
}

func (logger *recordingLogger) debugMessages() []string {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	return append([]string(nil), logger.debugs...)
}

func (logger *recordingLogger) errorMessages() []string {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	return append([]string(nil), logger.errors...)
}

func (logger *recordingLogger) recordedContexts() []context.Context {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	return append([]context.Context(nil), logger.contexts...)
}

type recordingMetrics struct {
	mutex          sync.Mutex
	hits           int
	misses         int
	succeededLoads []time.Duration
	failedLoads    []time.Duration
	storeFailures  []string
}

func (metrics *recordingMetrics) Hit(string) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.hits++
}

func (metrics *recordingMetrics) Miss(string) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.misses++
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

func (metrics *recordingMetrics) hitCount() int {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	return metrics.hits
}

func (metrics *recordingMetrics) missCount() int {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	return metrics.misses
}

func (metrics *recordingMetrics) StoreReadFailed(_ string, reason string) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.storeFailures = append(metrics.storeFailures, "read "+reason)
}

func (metrics *recordingMetrics) StoreWriteFailed(_ string, reason string) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.storeFailures = append(metrics.storeFailures, "write "+reason)
}

func (metrics *recordingMetrics) recordedStoreFailures() []string {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	return append([]string(nil), metrics.storeFailures...)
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
