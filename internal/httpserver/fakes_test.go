package httpserver

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

type traceKey struct{}

type recordingLogger struct {
	mutex         sync.Mutex
	messages      []string
	errors        []string
	contextErrors []string
}

func (logger *recordingLogger) Info(msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.messages = append(logger.messages, formatLine(msg, args))
}

func (logger *recordingLogger) Error(msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.errors = append(logger.errors, formatLine(msg, args))
}

func (logger *recordingLogger) ErrorContext(_ context.Context, msg string, args ...any) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.contextErrors = append(logger.contextErrors, formatLine(msg, args))
}

func (logger *recordingLogger) recordedContextErrors() []string {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	return append([]string(nil), logger.contextErrors...)
}

type recordingRecoveryLogger struct {
	messages []string
	contexts []context.Context
}

func (logger *recordingRecoveryLogger) ErrorContext(ctx context.Context, msg string, args ...any) {
	logger.messages = append(logger.messages, formatLine(msg, args))
	logger.contexts = append(logger.contexts, ctx)
}

type recordingRecoveryMetrics struct {
	panickedRoutes []string
}

func (metrics *recordingRecoveryMetrics) HandlerPanicked(route string) {
	metrics.panickedRoutes = append(metrics.panickedRoutes, route)
}

type recordingRequestLogger struct {
	messages []string
	contexts []context.Context
}

func (logger *recordingRequestLogger) DebugContext(ctx context.Context, msg string, args ...any) {
	logger.messages = append(logger.messages, formatLine(msg, args))
	logger.contexts = append(logger.contexts, ctx)
}

type pipeListener struct {
	connections chan net.Conn
	closed      chan struct{}
	closeOnce   sync.Once
}

func (listener *pipeListener) Accept() (net.Conn, error) {
	select {
	case connection := <-listener.connections:
		return connection, nil
	case <-listener.closed:
		return nil, net.ErrClosed
	}
}

func (listener *pipeListener) Close() error {
	listener.closeOnce.Do(func() { close(listener.closed) })
	return nil
}

func (listener *pipeListener) Addr() net.Addr {
	return pipeAddress{}
}

func (listener *pipeListener) dial() net.Conn {
	client, server := net.Pipe()
	listener.connections <- server

	return client
}

type pipeAddress struct{}

func (pipeAddress) Network() string { return "pipe" }
func (pipeAddress) String() string  { return "pipe" }

type recordedRequest struct {
	method   string
	route    string
	status   int
	duration time.Duration
}

type recordingMetrics struct {
	requests []recordedRequest
}

func (metrics *recordingMetrics) RequestCompleted(method string, route string, status int, duration time.Duration) {
	metrics.requests = append(metrics.requests, recordedRequest{method: method, route: route, status: status, duration: duration})
}

func formatLine(msg string, args []any) string {
	var line strings.Builder
	line.WriteString(msg)
	for index := 0; index+1 < len(args); index += 2 {
		fmt.Fprintf(&line, " %v=%v", args[index], args[index+1])
	}

	return line.String()
}
