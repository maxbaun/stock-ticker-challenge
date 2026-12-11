package httpretry

import (
	"context"
	"math/rand/v2"
	"net/http"
	"time"
)

type Logger interface {
	DebugContext(ctx context.Context, msg string, args ...any)
	InfoContext(ctx context.Context, msg string, args ...any)
}

type Metrics interface {
	AttemptCanceled(name string, duration time.Duration)
	AttemptCompleted(name string, statusCode int, duration time.Duration)
	AttemptFailed(name string, duration time.Duration)

	RequestCanceled(name string, attempts int, duration time.Duration)
	RequestCompleted(name string, attempts int, duration time.Duration)
	RequestFailed(name string, attempts int, duration time.Duration)
}

type Settings struct {
	AttemptTimeout          time.Duration
	InitialBackoff          time.Duration
	Jitter                  float64
	MaximumAttempts         int
	MaximumBackoff          time.Duration
	MaximumDrainedBodyBytes int64
}

type Config struct {
	Logger             Logger
	Metrics            Metrics
	Name               string
	RandomJitterFactor func() float64
	Retryable          func(response *http.Response, err error) bool
	Settings
	Transport http.RoundTripper
}

func NewClient(config Config) *http.Client {
	if config.Transport == nil {
		config.Transport = http.DefaultTransport
	}

	if config.Retryable == nil {
		config.Retryable = DefaultRetryable
	}

	if config.RandomJitterFactor == nil {
		config.RandomJitterFactor = DefaultRandomJitterFactor
	}

	return &http.Client{Transport: &retryTransport{config: config}}
}

func (settings Settings) WorstCaseDuration() time.Duration {
	worstCase := time.Duration(settings.MaximumAttempts) * settings.AttemptTimeout
	for attempt := 1; attempt < settings.MaximumAttempts; attempt++ {
		worstCase += exponentialBackoff(settings.InitialBackoff, settings.MaximumBackoff, attempt)
	}

	return worstCase
}

func DefaultRetryable(response *http.Response, err error) bool {
	if err != nil {
		return true
	}

	switch response.StatusCode {
	case http.StatusRequestTimeout,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	}

	return false
}

func DefaultRandomJitterFactor() float64 {
	return rand.Float64()
}
