package httpretry

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type scriptedResponse struct {
	statusCode int
	retryAfter string
	err        error

	body string

	contentLength int64
}

type trackedBody struct {
	reader    io.Reader
	bytesRead int
	closed    bool
}

func (body *trackedBody) Read(buffer []byte) (int, error) {
	n, err := body.reader.Read(buffer)
	body.bytesRead += n

	return n, err
}

func (body *trackedBody) Close() error {
	body.closed = true
	return nil
}

type scriptedTransport struct {
	responses      []scriptedResponse
	requests       []*http.Request
	sentBodies     []string
	responseBodies []*trackedBody
}

func (transport *scriptedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.requests = append(transport.requests, request)

	sentBody := ""
	if request.Body != nil {
		content, _ := io.ReadAll(request.Body)
		sentBody = string(content)
	}
	transport.sentBodies = append(transport.sentBodies, sentBody)

	scripted := transport.responses[min(len(transport.requests)-1, len(transport.responses)-1)]
	if scripted.err != nil {
		return nil, scripted.err
	}

	header := http.Header{}
	if scripted.retryAfter != "" {
		header.Set("Retry-After", scripted.retryAfter)
	}

	content := scripted.body
	if content == "" {
		content = "response body"
	}

	contentLength := scripted.contentLength
	if contentLength == 0 {
		contentLength = -1
	}

	body := &trackedBody{reader: strings.NewReader(content)}
	transport.responseBodies = append(transport.responseBodies, body)

	return &http.Response{StatusCode: scripted.statusCode, Header: header, Body: body, ContentLength: contentLength, Request: request}, nil
}

type transportFunc func(request *http.Request) (*http.Response, error)

func (send transportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return send(request)
}

type blockingTransport struct{}

func (blockingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	<-request.Context().Done()
	return nil, request.Context().Err()
}

type recordingLogger struct {
	debugs   []string
	infos    []string
	contexts []context.Context
}

func (logger *recordingLogger) DebugContext(ctx context.Context, msg string, args ...any) {
	logger.debugs = append(logger.debugs, formatLine(msg, args))
	logger.contexts = append(logger.contexts, ctx)
}

func (logger *recordingLogger) InfoContext(ctx context.Context, msg string, args ...any) {
	logger.infos = append(logger.infos, formatLine(msg, args))
	logger.contexts = append(logger.contexts, ctx)
}

type recordedAttempt struct {
	outcome    string
	statusCode int
	duration   time.Duration
}

type recordedRequest struct {
	outcome  string
	attempts int
	duration time.Duration
}

type recordingMetrics struct {
	requests []recordedRequest
	attempts []recordedAttempt
}

func (metrics *recordingMetrics) RequestCompleted(_ string, attempts int, duration time.Duration) {
	metrics.requests = append(metrics.requests, recordedRequest{outcome: "completed", attempts: attempts, duration: duration})
}

func (metrics *recordingMetrics) RequestFailed(_ string, attempts int, duration time.Duration) {
	metrics.requests = append(metrics.requests, recordedRequest{outcome: "failed", attempts: attempts, duration: duration})
}

func (metrics *recordingMetrics) RequestCanceled(_ string, attempts int, duration time.Duration) {
	metrics.requests = append(metrics.requests, recordedRequest{outcome: "canceled", attempts: attempts, duration: duration})
}

func (metrics *recordingMetrics) AttemptCompleted(_ string, statusCode int, duration time.Duration) {
	metrics.attempts = append(metrics.attempts, recordedAttempt{outcome: "completed", statusCode: statusCode, duration: duration})
}

func (metrics *recordingMetrics) AttemptFailed(_ string, duration time.Duration) {
	metrics.attempts = append(metrics.attempts, recordedAttempt{outcome: "failed", duration: duration})
}

func (metrics *recordingMetrics) AttemptCanceled(_ string, duration time.Duration) {
	metrics.attempts = append(metrics.attempts, recordedAttempt{outcome: "canceled", duration: duration})
}

func formatLine(msg string, args []any) string {
	var line strings.Builder
	line.WriteString(msg)
	for index := 0; index+1 < len(args); index += 2 {
		fmt.Fprintf(&line, " %v=%v", args[index], args[index+1])
	}

	return line.String()
}
