package stockticker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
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
	ticker := time.NewTicker(refresher.config.Interval)
	defer ticker.Stop()

	for {
		refresher.refreshAll(ctx)

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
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
