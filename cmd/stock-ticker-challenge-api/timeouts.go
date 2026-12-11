package main

import (
	"errors"
	"fmt"
)

func (cfg Config) validateTimeouts() error {
	var problems []error

	retries := cfg.AlphaVantage.Retry.WorstCaseDuration()
	load := cfg.AlphaVantage.Cache.LoadTimeout
	write := cfg.HTTPServer.WriteTimeout
	completion := cfg.RequestCompletionTimeout

	if retries >= load {
		problems = append(problems, fmt.Errorf("config: ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT (%s) must be more than the worst case of the retries (%s)", load, retries))
	}

	if load >= write {
		problems = append(problems, fmt.Errorf("config: HTTP_SERVER_WRITE_TIMEOUT (%s) must be more than ALPHA_VANTAGE_CACHE_LOAD_TIMEOUT (%s)", write, load))
	}

	if completion < write {
		problems = append(problems, fmt.Errorf("config: REQUEST_COMPLETION_TIMEOUT (%s) must not be less than HTTP_SERVER_WRITE_TIMEOUT (%s)", completion, write))
	}

	return errors.Join(problems...)
}
