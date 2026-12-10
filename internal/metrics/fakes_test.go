package metrics

import (
	"errors"
	"fmt"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
)

type discardLogger struct{}

func (discardLogger) Error(string, ...any) {}

type recordingLogger struct {
	errors []string
}

func (logger *recordingLogger) Error(msg string, args ...any) {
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

type failingCollector struct {
	description *prometheus.Desc
}

func (collector failingCollector) Describe(descriptions chan<- *prometheus.Desc) {
	descriptions <- collector.description
}

func (collector failingCollector) Collect(metrics chan<- prometheus.Metric) {
	metrics <- prometheus.NewInvalidMetric(collector.description, errors.New("the database is not available"))
}
