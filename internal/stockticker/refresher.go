package stockticker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	FIRST_LOAD_INITIAL_RETRY = 5 * time.Second
	FIRST_LOAD_MAXIMUM_RETRY = 5 * time.Minute
)

type PriceRefresher interface {
	Refresh(ctx context.Context, symbol Symbol) error
}

type RefreshMetrics interface {
	RefreshSucceeded()
	RefreshFailed()
	RefreshPassCompleted(completedAt time.Time)
}

type RefresherConfig struct {
	Interval  time.Duration
	Logger    Logger
	Metrics   RefreshMetrics
	Refresher PriceRefresher
	Symbols   []Symbol
}

type Refresher struct {
	config       RefresherConfig
	mutex        sync.Mutex
	lastPassEnd  time.Time
	pricesLoaded bool
}

func NewRefresher(config RefresherConfig) (*Refresher, error) {
	if config.Interval <= 0 {
		return nil, errors.New("the refresh interval must be more than 0")
	}

	if len(config.Symbols) == 0 {
		return nil, errors.New("the refresher has no symbols")
	}

	return &Refresher{config: config, lastPassEnd: time.Now()}, nil
}

func (refresher *Refresher) Run(ctx context.Context) error {
	firstLoadRetry := FIRST_LOAD_INITIAL_RETRY

	for {
		refresher.refreshAll(ctx)
		if ctx.Err() != nil {
			return nil
		}

		wait := refresher.config.Interval
		if refresher.PricesLoaded(ctx) != nil {
			wait = min(firstLoadRetry, refresher.config.Interval)
			firstLoadRetry = min(2*firstLoadRetry, FIRST_LOAD_MAXIMUM_RETRY)
			refresher.config.Logger.WarnContext(ctx, "first refresh failed, retries", "retry_in", wait)
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

func (refresher *Refresher) PricesLoaded(context.Context) error {
	refresher.mutex.Lock()
	defer refresher.mutex.Unlock()

	if !refresher.pricesLoaded {
		return errors.New("no refresh pass has loaded prices yet")
	}

	return nil
}

func (refresher *Refresher) LastPassIsRecent(context.Context) error {
	refresher.mutex.Lock()
	defer refresher.mutex.Unlock()

	sinceLastPass := time.Since(refresher.lastPassEnd)
	if sinceLastPass > 2*refresher.config.Interval {
		return fmt.Errorf("the last refresh pass ended %s ago", sinceLastPass.Round(time.Second))
	}

	return nil
}

func (refresher *Refresher) refreshAll(ctx context.Context) {
	loaded := 0
	for _, symbol := range refresher.config.Symbols {
		err := refresher.config.Refresher.Refresh(ctx, symbol)
		if ctx.Err() != nil {
			return
		}

		if err != nil {
			refresher.config.Metrics.RefreshFailed()
			refresher.config.Logger.ErrorContext(ctx, "refresh failed", "symbol", symbol.String(), "error", err)
			continue
		}

		refresher.config.Metrics.RefreshSucceeded()
		loaded++
	}

	completedAt := time.Now()

	refresher.mutex.Lock()
	refresher.lastPassEnd = completedAt
	if loaded > 0 {
		refresher.pricesLoaded = true
	}
	refresher.mutex.Unlock()

	refresher.config.Metrics.RefreshPassCompleted(completedAt)
}
