package httpretry

import (
	"context"
	"errors"
	"fmt"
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
	AttemptTimeout          time.Duration `default:"3s" env:"ATTEMPT_TIMEOUT"`
	InitialBackoff          time.Duration `default:"200ms" env:"INITIAL_BACKOFF"`
	Jitter                  float64       `default:"0.2" env:"JITTER"`
	MaximumAttempts         int           `default:"3" env:"MAXIMUM_ATTEMPTS"`
	MaximumBackoff          time.Duration `default:"2s" env:"MAXIMUM_BACKOFF"`
	MaximumDrainedBodyBytes int64         `default:"65536" env:"MAXIMUM_DRAINED_BODY_BYTES"`
}

type Config struct {
	Logger             Logger
	Metrics            Metrics
	Name               string
	RandomJitterFactor func() float64
	Retryable          func(response *http.Response, err error) bool
	Settings
	Transport         http.RoundTripper
	WaitBeforeAttempt func(ctx context.Context) error
}

func NewClient(config Config) (*http.Client, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}

	if config.Transport == nil {
		config.Transport = http.DefaultTransport
	}

	if config.Retryable == nil {
		config.Retryable = DefaultRetryable
	}

	if config.RandomJitterFactor == nil {
		config.RandomJitterFactor = DefaultRandomJitterFactor
	}

	return &http.Client{Transport: &retryTransport{config: config}}, nil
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

func (config Config) validate() error {
	var problems []error

	if config.Name == "" {
		problems = append(problems, errors.New("Name is empty"))
	}

	if config.MaximumAttempts < 1 {
		problems = append(problems, errors.New("MaximumAttempts must be 1 or more"))
	}

	if config.AttemptTimeout <= 0 {
		problems = append(problems, errors.New("AttemptTimeout must be more than 0"))
	}

	if config.InitialBackoff <= 0 {
		problems = append(problems, errors.New("InitialBackoff must be more than 0"))
	}

	if config.MaximumBackoff < config.InitialBackoff {
		problems = append(problems, errors.New("MaximumBackoff must not be less than InitialBackoff"))
	}

	if config.Jitter < 0 || config.Jitter >= 1 {
		problems = append(problems, errors.New("Jitter must be from 0 up to but not including 1"))
	}

	if config.MaximumDrainedBodyBytes < 0 {
		problems = append(problems, errors.New("MaximumDrainedBodyBytes must not be less than 0"))
	}

	if config.Logger == nil {
		problems = append(problems, errors.New("Logger is nil"))
	}

	if config.Metrics == nil {
		problems = append(problems, errors.New("Metrics is nil"))
	}

	if len(problems) > 0 {
		return fmt.Errorf("httpretry config: %w", errors.Join(problems...))
	}

	return nil
}
