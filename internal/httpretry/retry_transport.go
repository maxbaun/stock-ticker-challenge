package httpretry

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

type retryTransport struct {
	config Config
}

func (transport *retryTransport) RoundTrip(request *http.Request) (response *http.Response, err error) {
	start := time.Now()
	response, attempts, completed, err := transport.sendWithRetryLoop(request)
	transport.recordRequest(request, completed, attempts, time.Since(start))

	return response, err
}

func (transport *retryTransport) sendWithRetryLoop(request *http.Request) (response *http.Response, attempts int, completed bool, err error) {
	logger := transport.config.Logger
	host := request.URL.Host

	for attempt := 1; ; attempt++ {
		if transport.config.WaitBeforeAttempt != nil {
			if err := transport.config.WaitBeforeAttempt(request.Context()); err != nil {
				return nil, attempt - 1, false, errorWithAttemptCount(err, attempt-1)
			}
		}

		body := request.Body
		if attempt > 1 && request.GetBody != nil {
			var err error
			if body, err = request.GetBody(); err != nil {
				return nil, attempt - 1, false, fmt.Errorf("get the request body again for attempt %d: %w", attempt, err)
			}
		}

		response, err = transport.sendAttempt(request, body, attempt)

		if !transport.config.Retryable(response, err) {
			completed := err == nil
			if completed && attempt > 1 {
				logger.InfoContext(request.Context(), "request completed after a retry", "method", request.Method, "host", host, "attempt", attempt)
			}

			return response, attempt, completed, errorWithAttemptCount(err, attempt)
		}

		if request.Context().Err() != nil {
			return response, attempt, false, errorWithAttemptCount(err, attempt)
		}

		failure := describeResponseFailure(response, err)

		wait, reasonToStop := transport.waitBeforeRetry(request, attempt, response)
		if reasonToStop != "" {
			logger.InfoContext(request.Context(), "attempt failed, no retry", "method", request.Method, "host", host, "attempt", attempt, "reason", reasonToStop, "failure", failure)
			return response, attempt, false, errorWithAttemptCount(err, attempt)
		}

		logger.InfoContext(request.Context(), "attempt failed, retry", "method", request.Method, "host", host, "attempt", attempt, "wait", wait.Round(time.Millisecond), "failure", failure)
		transport.drainAndClose(response)

		timer := time.NewTimer(wait)
		select {
		case <-request.Context().Done():
			timer.Stop()
			return nil, attempt, false, errorWithAttemptCount(request.Context().Err(), attempt)
		case <-timer.C:
		}
	}
}

func (transport *retryTransport) recordRequest(request *http.Request, completed bool, attempts int, duration time.Duration) {
	name := transport.config.Name
	metrics := transport.config.Metrics
	var outcome string

	switch {
	case completed:
		outcome = "completed"
		metrics.RequestCompleted(name, attempts, duration)
	case request.Context().Err() != nil:
		outcome = "canceled"
		metrics.RequestCanceled(name, attempts, duration)
	default:
		outcome = "failed"
		metrics.RequestFailed(name, attempts, duration)
	}

	transport.config.Logger.DebugContext(request.Context(), "request ended", "method", request.Method, "host", request.URL.Host, "result", outcome, "duration", duration.Round(time.Microsecond), "attempts", attempts)
}

func (transport *retryTransport) sendAttempt(request *http.Request, body io.ReadCloser, number int) (response *http.Response, err error) {
	name := transport.config.Name
	metrics := transport.config.Metrics
	logger := transport.config.Logger
	host := request.URL.Host

	logger.DebugContext(request.Context(), "attempt sent", "method", request.Method, "host", host, "attempt", number, "maximum_attempts", transport.config.MaximumAttempts)

	ctx, cancel := context.WithTimeout(request.Context(), transport.config.AttemptTimeout)

	attemptRequest := request.Clone(ctx)
	attemptRequest.Body = body

	roundTripStartTime := time.Now()
	response, err = transport.config.Transport.RoundTrip(attemptRequest)
	roundTripDuration := time.Since(roundTripStartTime)

	if err != nil {
		cancel()

		if request.Context().Err() != nil {
			metrics.AttemptCanceled(name, roundTripDuration)
		} else {
			metrics.AttemptFailed(name, roundTripDuration)
		}

		logger.DebugContext(request.Context(), "attempt got no response", "method", request.Method, "host", host, "attempt", number, "duration", roundTripDuration.Round(time.Microsecond), "error", err)

		return nil, err
	}

	metrics.AttemptCompleted(name, response.StatusCode, roundTripDuration)
	logger.DebugContext(request.Context(), "attempt got a response", "method", request.Method, "host", host, "attempt", number, "status", response.StatusCode, "duration", roundTripDuration.Round(time.Microsecond))

	response.Body = &cancelOnCloseBody{ReadCloser: response.Body, cancel: cancel}

	return response, nil
}

func (transport *retryTransport) waitBeforeRetry(request *http.Request, attempt int, response *http.Response) (wait time.Duration, reasonToStop string) {
	if !canResend(request) {
		return 0, "the request cannot be sent again"
	}

	if attempt >= transport.config.MaximumAttempts {
		return 0, "no attempts remain"
	}

	backoff := exponentialBackoff(transport.config.InitialBackoff, transport.config.MaximumBackoff, attempt)
	wait = backoff - time.Duration(transport.config.RandomJitterFactor()*transport.config.Jitter*float64(backoff))

	if retryAfter := parseRetryAfter(response); retryAfter > 0 {
		if retryAfter > transport.config.MaximumBackoff {
			return 0, fmt.Sprintf("the upstream retry time %s is more than the maximum backoff", retryAfter)
		}

		wait = max(wait, retryAfter)
	}

	if deadline, hasDeadline := request.Context().Deadline(); hasDeadline && time.Until(deadline) <= wait {
		return 0, "the request deadline ends before the next attempt"
	}

	return wait, ""
}

func (transport *retryTransport) drainAndClose(response *http.Response) {
	if response == nil {
		return
	}

	maximum := transport.config.MaximumDrainedBodyBytes

	if response.ContentLength <= maximum {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maximum))
	}

	_ = response.Body.Close()
}

func canResend(request *http.Request) bool {
	if request.Body != nil && request.Body != http.NoBody && request.GetBody == nil {
		return false
	}

	switch request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace, http.MethodPut, http.MethodDelete:
		return true
	}

	return false
}

func describeResponseFailure(response *http.Response, err error) string {
	if err != nil {
		return err.Error()
	}

	return fmt.Sprintf("status %d", response.StatusCode)
}

func errorWithAttemptCount(err error, attempts int) error {
	if err == nil || attempts <= 1 {
		return err
	}

	return fmt.Errorf("after %d attempts: %w", attempts, err)
}

func exponentialBackoff(initial time.Duration, maximum time.Duration, attempt int) time.Duration {
	backoff := initial

	for range attempt - 1 {
		if backoff > maximum/2 {
			return maximum
		}

		backoff *= 2
	}

	return backoff
}

func parseRetryAfter(response *http.Response) time.Duration {
	if response == nil {
		return 0
	}

	value := response.Header.Get("Retry-After")

	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}

	if date, err := http.ParseTime(value); err == nil {
		return max(time.Until(date), 0)
	}

	return 0
}

type cancelOnCloseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (body *cancelOnCloseBody) Close() (err error) {
	err = body.ReadCloser.Close()
	body.cancel()

	return err
}
