package health

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type Logger interface {
	Error(msg string, args ...any)
}

type Health struct {
	logger       Logger
	name         string
	check        func(ctx context.Context) error
	checkTimeout time.Duration
	metrics      Metrics
}

func New(logger Logger, checkTimeout time.Duration, metrics Metrics, name string, check func(ctx context.Context) error) *Health {
	return &Health{
		logger:       logger,
		name:         name,
		check:        check,
		checkTimeout: checkTimeout,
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

	checkStatus := health.runCheck(ctx)

	response.Header().Set("Content-Type", "application/json")
	if checkStatus.Error != "" {
		response.WriteHeader(http.StatusServiceUnavailable)
	}

	_ = json.NewEncoder(response).Encode(checkStatus)
}

func (health *Health) runCheck(ctx context.Context) status {
	start := time.Now()
	err := health.check(ctx)
	duration := time.Since(start)

	if err != nil {
		health.metrics.CheckFailed(health.name, duration)
		health.logger.Error("health check failed", "check", health.name, "error", err)

		return status{Component: health.name, Status: "unhealthy", Error: err.Error()}
	}

	health.metrics.CheckPassed(health.name, duration)

	return status{Component: health.name, Status: "healthy"}
}
