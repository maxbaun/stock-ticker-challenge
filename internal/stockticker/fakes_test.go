package stockticker

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

type fakePriceReader struct {
	closes  []DailyClose
	err     error
	symbols []Symbol
}

func (reader *fakePriceReader) DailyCloses(_ context.Context, symbol Symbol) ([]DailyClose, error) {
	reader.symbols = append(reader.symbols, symbol)

	return reader.closes, reader.err
}

type recordedPrice struct {
	symbol string
	age    time.Duration
}

type recordingHandlerMetrics struct {
	prices []recordedPrice
}

func (metrics *recordingHandlerMetrics) PriceServed(symbol string, age time.Duration) {
	metrics.prices = append(metrics.prices, recordedPrice{symbol: symbol, age: age})
}

type recordingLogger struct {
	mutex  sync.Mutex
	debugs []string
	warns  []string
	errors []string
}

func (logger *recordingLogger) DebugContext(_ context.Context, msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.debugs = append(logger.debugs, formatLine(msg, args))
}

func (logger *recordingLogger) WarnContext(_ context.Context, msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.warns = append(logger.warns, formatLine(msg, args))
}

func (logger *recordingLogger) warnLines() []string {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	return slices.Clone(logger.warns)
}

func (logger *recordingLogger) ErrorContext(_ context.Context, msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.errors = append(logger.errors, formatLine(msg, args))
}

func (logger *recordingLogger) errorLines() []string {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	return slices.Clone(logger.errors)
}

func formatLine(msg string, args []any) string {
	var line strings.Builder
	line.WriteString(msg)
	for index := 0; index+1 < len(args); index += 2 {
		fmt.Fprintf(&line, " %v=%v", args[index], args[index+1])
	}

	return line.String()
}

type recordingPriceRefresher struct {
	mutex     sync.Mutex
	errs      map[string]error
	refreshed []string
}

func (refresher *recordingPriceRefresher) Refresh(_ context.Context, symbol Symbol) error {
	refresher.mutex.Lock()
	defer refresher.mutex.Unlock()

	refresher.refreshed = append(refresher.refreshed, symbol.String())

	return refresher.errs[symbol.String()]
}

func (refresher *recordingPriceRefresher) setErrors(errs map[string]error) {
	refresher.mutex.Lock()
	defer refresher.mutex.Unlock()

	refresher.errs = errs
}

func (refresher *recordingPriceRefresher) refreshedSymbols() []string {
	refresher.mutex.Lock()
	defer refresher.mutex.Unlock()

	return slices.Clone(refresher.refreshed)
}

type recordingRefreshMetrics struct {
	mutex         sync.Mutex
	succeeded     int
	failed        int
	passCompleted []time.Time
}

func (metrics *recordingRefreshMetrics) RefreshSucceeded() {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()
	metrics.succeeded++
}

func (metrics *recordingRefreshMetrics) RefreshFailed() {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()
	metrics.failed++
}

func (metrics *recordingRefreshMetrics) RefreshPassCompleted(completedAt time.Time) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()
	metrics.passCompleted = append(metrics.passCompleted, completedAt)
}

func (metrics *recordingRefreshMetrics) passes() int {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	return len(metrics.passCompleted)
}
