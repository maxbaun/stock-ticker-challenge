package lifecycle

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestWithDelayedCancel(t *testing.T) {
	t.Run("stays active while the parent is active", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			parent, stop := context.WithCancel(context.Background())
			defer stop()

			ctx, cancel := WithDelayedCancel(parent, 5*time.Second)
			defer cancel()

			time.Sleep(time.Hour)
			synctest.Wait()

			assert.NoError(t, ctx.Err())
		})
	})

	t.Run("stays active for the delay after the parent is cancelled", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			parent, stop := context.WithCancel(context.Background())

			ctx, cancel := WithDelayedCancel(parent, 5*time.Second)
			defer cancel()

			stop()

			time.Sleep(5*time.Second - time.Nanosecond)
			synctest.Wait()

			assert.NoError(t, ctx.Err())
		})
	})

	t.Run("is cancelled when the delay ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			parent, stop := context.WithCancel(context.Background())

			ctx, cancel := WithDelayedCancel(parent, 5*time.Second)
			defer cancel()

			stop()

			time.Sleep(5 * time.Second)
			synctest.Wait()

			assert.ErrorIs(t, ctx.Err(), context.Canceled)
		})
	})

	t.Run("the cancel function cancels the context immediately", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			parent, stop := context.WithCancel(context.Background())
			defer stop()

			ctx, cancel := WithDelayedCancel(parent, 5*time.Second)

			cancel()

			assert.ErrorIs(t, ctx.Err(), context.Canceled)
		})
	})
}
