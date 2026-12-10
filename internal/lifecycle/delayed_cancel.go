package lifecycle

import (
	"context"
	"time"
)

func WithDelayedCancel(parent context.Context, delay time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))

	go func() {
		select {
		case <-parent.Done():
		case <-ctx.Done():
			return
		}

		select {
		case <-time.After(delay):
			cancel()
		case <-ctx.Done():
		}
	}()

	return ctx, cancel
}
