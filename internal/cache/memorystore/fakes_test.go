package memorystore

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

type requestIDKey struct{}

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
	mutex       sync.Mutex
	evictions   int
	entryCounts []int
}

func (metrics *recordingMetrics) EntryEvicted(string) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.evictions++
}

func (metrics *recordingMetrics) EntryCountChanged(_ string, count int) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.entryCounts = append(metrics.entryCounts, count)
}

func (metrics *recordingMetrics) evictionCount() int {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	return metrics.evictions
}

func (metrics *recordingMetrics) recordedEntryCounts() []int {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	return append([]int(nil), metrics.entryCounts...)
}

func formatLine(msg string, args []any) string {
	var line strings.Builder
	line.WriteString(msg)
	for index := 0; index+1 < len(args); index += 2 {
		fmt.Fprintf(&line, " %v=%v", args[index], args[index+1])
	}

	return line.String()
}
