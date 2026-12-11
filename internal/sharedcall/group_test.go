package sharedcall

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type requestIDKey struct{}

type gatedCall struct {
	release chan struct{}
	value   string
	err     error

	mutex sync.Mutex
	calls int
}

func (gated *gatedCall) run(context.Context) (string, error) {
	gated.mutex.Lock()
	gated.calls++
	gated.mutex.Unlock()

	<-gated.release

	return gated.value, gated.err
}

func (gated *gatedCall) callCount() int {
	gated.mutex.Lock()
	defer gated.mutex.Unlock()

	return gated.calls
}

func TestGroup_Do(t *testing.T) {
	t.Run("returns the result of the call", func(t *testing.T) {
		var group Group[string, string]

		value, err := group.Do(context.Background(), "user-1", func(context.Context) (string, error) {
			return "user 1 profile", nil
		})

		require.NoError(t, err)
		assert.Equal(t, "user 1 profile", value)
	})

	t.Run("callers of the same key at the same time share one call", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var group Group[string, string]
			gated := &gatedCall{release: make(chan struct{}), value: "user 1 profile"}

			values := make(chan string, 3)
			for range 3 {
				go func() {
					value, _ := group.Do(context.Background(), "user-1", gated.run)
					values <- value
				}()
			}
			synctest.Wait()
			close(gated.release)

			assert.Equal(t, "user 1 profile", <-values)
			assert.Equal(t, "user 1 profile", <-values)
			assert.Equal(t, "user 1 profile", <-values)
			assert.Equal(t, 1, gated.callCount())
		})
	})

	t.Run("callers of different keys at the same time get separate calls", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var group Group[string, string]
			gated := &gatedCall{release: make(chan struct{}), value: "profile"}

			go group.Do(context.Background(), "user-1", gated.run)
			go group.Do(context.Background(), "user-2", gated.run)
			synctest.Wait()

			assert.Equal(t, 2, gated.callCount())

			close(gated.release)
		})
	})

	t.Run("callers that share a failed call all get the error", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var group Group[string, string]
			gated := &gatedCall{release: make(chan struct{}), err: errors.New("upstream unavailable")}

			errs := make(chan error, 2)
			for range 2 {
				go func() {
					_, err := group.Do(context.Background(), "user-1", gated.run)
					errs <- err
				}()
			}
			synctest.Wait()
			close(gated.release)

			assert.EqualError(t, <-errs, "upstream unavailable")
			assert.EqualError(t, <-errs, "upstream unavailable")
			assert.Equal(t, 1, gated.callCount())
		})
	})

	t.Run("starts a new call for a key after the last call for that key ends", func(t *testing.T) {
		var group Group[string, int]
		calls := 0
		count := func(context.Context) (int, error) {
			calls++
			return calls, nil
		}

		first, err := group.Do(context.Background(), "user-1", count)
		require.NoError(t, err)
		second, err := group.Do(context.Background(), "user-1", count)
		require.NoError(t, err)

		assert.Equal(t, 1, first)
		assert.Equal(t, 2, second)
	})

	t.Run("uses a key of any comparable type", func(t *testing.T) {
		type orderID struct{ value string }
		var group Group[orderID, string]

		value, err := group.Do(context.Background(), orderID{value: "42"}, func(context.Context) (string, error) {
			return "order 42", nil
		})

		require.NoError(t, err)
		assert.Equal(t, "order 42", value)
	})
}

func TestGroup_Do_Context(t *testing.T) {
	t.Run("returns the context error when the caller stops waiting", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var group Group[string, string]
			gated := &gatedCall{release: make(chan struct{}), value: "user 1 profile"}

			ctx, cancel := context.WithCancel(context.Background())
			errs := make(chan error, 1)
			go func() {
				_, err := group.Do(ctx, "user-1", gated.run)
				errs <- err
			}()
			synctest.Wait()

			cancel()

			assert.ErrorIs(t, <-errs, context.Canceled)
			close(gated.release)
		})
	})

	t.Run("continues the call after the caller stops waiting, and other callers get its result", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var group Group[string, string]
			gated := &gatedCall{release: make(chan struct{}), value: "user 1 profile"}

			ctx, cancel := context.WithCancel(context.Background())
			go group.Do(ctx, "user-1", gated.run)
			synctest.Wait()
			cancel()

			values := make(chan string, 1)
			go func() {
				value, _ := group.Do(context.Background(), "user-1", gated.run)
				values <- value
			}()
			synctest.Wait()
			close(gated.release)

			assert.Equal(t, "user 1 profile", <-values)
			assert.Equal(t, 1, gated.callCount())
		})
	})

	t.Run("gives the call the values of the context of the caller that started it, with no cancel", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var group Group[string, string]
			ctx, cancel := context.WithCancel(context.WithValue(context.Background(), requestIDKey{}, "request-1"))
			defer cancel()
			var callContext context.Context

			_, err := group.Do(ctx, "user-1", func(ctx context.Context) (string, error) {
				callContext = ctx
				return "user 1 profile", nil
			})
			require.NoError(t, err)
			cancel()

			assert.Equal(t, "request-1", callContext.Value(requestIDKey{}))
			assert.NoError(t, callContext.Err())
		})
	})
}

func TestGroup_Do_Panic(t *testing.T) {
	t.Run("returns a panic in the call as a PanicError with the stack to each caller", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var group Group[string, string]
			release := make(chan struct{})

			errs := make(chan error, 2)
			for range 2 {
				go func() {
					_, err := group.Do(context.Background(), "user-1", func(context.Context) (string, error) {
						<-release
						panic("index out of range")
					})
					errs <- err
				}()
			}
			synctest.Wait()
			close(release)

			for range 2 {
				err := <-errs
				var panicErr *PanicError
				require.ErrorAs(t, err, &panicErr)
				assert.Equal(t, "index out of range", panicErr.Value)
				assert.Contains(t, string(panicErr.Stack), "goroutine ")
				assert.EqualError(t, err, "call panicked: index out of range")
			}
		})
	})
}
