package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

type Check interface {
	ComponentName() string
	Check(ctx context.Context) error
}

type CheckFunction struct {
	Name     string
	Function func(ctx context.Context) error
}

func (check CheckFunction) ComponentName() string {
	return check.Name
}

func (check CheckFunction) Check(ctx context.Context) error {
	return check.Function(ctx)
}

type Logger interface {
	Error(msg string, args ...any)
}

type Metrics interface {
	CheckPassed(name string, duration time.Duration)
	CheckFailed(name string, duration time.Duration)
}

type Health struct {
	logger       Logger
	checks       []Check
	checkTimeout time.Duration
	metrics      Metrics
}

func New(logger Logger, checkTimeout time.Duration, metrics Metrics, checks ...Check) *Health {
	return &Health{
		checks:       checks,
		checkTimeout: checkTimeout,
		logger:       logger,
		metrics:      metrics,
	}
}

type status struct {
	Component string `json:"component"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
}

func (health *Health) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	ctx, cancel := context.WithTimeout(request.Context(), health.checkTimeout)
	defer cancel()

	statuses := make([]status, len(health.checks))
	var checks sync.WaitGroup
	for index, healthCheck := range health.checks {
		checks.Go(func() {
			statuses[index] = health.run(ctx, healthCheck)
		})
	}
	checks.Wait()

	response.Header().Set("Content-Type", "application/json")
	for _, checkStatus := range statuses {
		if checkStatus.Error != "" {
			response.WriteHeader(http.StatusServiceUnavailable)
			break
		}
	}

	_ = json.NewEncoder(response).Encode(statuses)
}

func (health *Health) run(ctx context.Context, healthCheck Check) status {
	name := healthCheck.ComponentName()

	start := time.Now()
	err := healthCheck.Check(ctx)
	duration := time.Since(start)

	if err != nil {
		health.metrics.CheckFailed(name, duration)
		health.logger.Error("health check failed", "check", name, "error", err)

		return status{Component: name, Status: "unhealthy", Error: err.Error()}
	}

	health.metrics.CheckPassed(name, duration)

	return status{Component: name, Status: "healthy"}
}
