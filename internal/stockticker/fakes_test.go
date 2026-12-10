package stockticker

import (
	"context"
	"fmt"
	"strings"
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
	debugs []string
	errors []string
}

func (logger *recordingLogger) DebugContext(_ context.Context, msg string, args ...any) {
	logger.debugs = append(logger.debugs, formatLine(msg, args))
}

func (logger *recordingLogger) ErrorContext(_ context.Context, msg string, args ...any) {
	logger.errors = append(logger.errors, formatLine(msg, args))
}

func formatLine(msg string, args []any) string {
	var line strings.Builder
	line.WriteString(msg)
	for index := 0; index+1 < len(args); index += 2 {
		fmt.Fprintf(&line, " %v=%v", args[index], args[index+1])
	}

	return line.String()
}
