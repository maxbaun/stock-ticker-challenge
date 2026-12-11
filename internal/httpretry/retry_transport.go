package httpretry

import (
	"context"
	"fmt"
	"io"
	"net/http"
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
		response, err = transport.sendAttempt(request, attempt)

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

		wait, reasonToStop := transport.waitBeforeRetry(request, attempt)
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

func (transport *retryTransport) sendAttempt(request *http.Request, number int) (response *http.Response, err error) {
	name := transport.config.Name
	metrics := transport.config.Metrics
	logger := transport.config.Logger
	host := request.URL.Host

	logger.DebugContext(request.Context(), "attempt sent", "method", request.Method, "host", host, "attempt", number, "maximum_attempts", transport.config.MaximumAttempts)

	ctx, cancel := context.WithTimeout(request.Context(), transport.config.AttemptTimeout)

	attemptRequest := request.Clone(ctx)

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

func (transport *retryTransport) waitBeforeRetry(request *http.Request, attempt int) (wait time.Duration, reasonToStop string) {
	if attempt >= transport.config.MaximumAttempts {
		return 0, "no attempts remain"
	}

	backoff := exponentialBackoff(transport.config.InitialBackoff, transport.config.MaximumBackoff, attempt)
	wait = backoff - time.Duration(transport.config.RandomJitterFactor()*transport.config.Jitter*float64(backoff))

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

type cancelOnCloseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (body *cancelOnCloseBody) Close() (err error) {
	err = body.ReadCloser.Close()
	body.cancel()

	return err
}
