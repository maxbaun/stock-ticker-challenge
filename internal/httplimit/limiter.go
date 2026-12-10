package httplimit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/time/rate"
)

type Metrics interface {
	RateLimitWaited(name string, duration time.Duration)
}

type Settings struct {
	Burst             int     `default:"1" env:"BURST"`
	RequestsPerSecond float64 `default:"1" env:"REQUESTS_PER_SECOND"`
}

type Config struct {
	Metrics  Metrics
	Name     string
	Settings Settings
}

type Limiter struct {
	config  Config
	limiter *rate.Limiter
}

func NewLimiter(config Config) (*Limiter, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}

	return &Limiter{
		config:  config,
		limiter: rate.NewLimiter(rate.Limit(config.Settings.RequestsPerSecond), config.Settings.Burst),
	}, nil
}

func (limiter *Limiter) Wait(ctx context.Context) error {
	start := time.Now()
	if err := limiter.limiter.Wait(ctx); err != nil {
		return fmt.Errorf("wait for the rate limit: %w", err)
	}

	limiter.config.Metrics.RateLimitWaited(limiter.config.Name, time.Since(start))

	return nil
}

func (config Config) validate() error {
	var problems []error

	if config.Name == "" {
		problems = append(problems, errors.New("Name is empty"))
	}

	if config.Settings.RequestsPerSecond <= 0 {
		problems = append(problems, errors.New("RequestsPerSecond must be more than 0"))
	}

	if config.Settings.Burst < 1 {
		problems = append(problems, errors.New("Burst must be 1 or more"))
	}

	if config.Metrics == nil {
		problems = append(problems, errors.New("Metrics is nil"))
	}

	if len(problems) > 0 {
		return fmt.Errorf("httplimit config: %w", errors.Join(problems...))
	}

	return nil
}
