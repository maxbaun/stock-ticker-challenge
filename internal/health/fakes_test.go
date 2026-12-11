package health

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

type recordingLogger struct {
	mutex  sync.Mutex
	errors []string
}

func (logger *recordingLogger) Error(msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()

	logger.errors = append(logger.errors, formatLine(msg, args))
}

type stubHealthCheck struct {
	name string
	err  error
}

func (check stubHealthCheck) ComponentName() string { return check.name }

func (check stubHealthCheck) Check(context.Context) error { return check.err }

type discardMetrics struct{}

func (discardMetrics) CheckPassed(string, time.Duration) {}

func (discardMetrics) CheckFailed(string, time.Duration) {}

type recordedCheck struct {
	name     string
	duration time.Duration
}

type recordingMetrics struct {
	mutex        sync.Mutex
	passedChecks []recordedCheck
	failedChecks []recordedCheck
}

func (metrics *recordingMetrics) CheckPassed(name string, duration time.Duration) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.passedChecks = append(metrics.passedChecks, recordedCheck{name: name, duration: duration})
}

func (metrics *recordingMetrics) CheckFailed(name string, duration time.Duration) {
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()

	metrics.failedChecks = append(metrics.failedChecks, recordedCheck{name: name, duration: duration})
}

func formatLine(msg string, args []any) string {
	var line strings.Builder
	line.WriteString(msg)
	for index := 0; index+1 < len(args); index += 2 {
		fmt.Fprintf(&line, " %v=%v", args[index], args[index+1])
	}

	return line.String()
}
