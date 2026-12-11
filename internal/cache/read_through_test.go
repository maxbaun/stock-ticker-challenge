package cache

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/stockticker"
)

func TestReadThrough_DailyCloses(t *testing.T) {
	t.Run("loads the prices on the first read and counts a miss", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reader := &scriptedReader{results: []loadResult{{closes: testCloses(420.55)}}}
			cache, _, metrics := newTestCache(reader)

			closes, err := cache.DailyCloses(context.Background(), testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, testCloses(420.55), closes)
			assert.Equal(t, 1, reader.loadCount())
			_, _, misses, _ := metrics.counts()
			assert.Equal(t, 1, misses)
		})
	})

	t.Run("returns the stored prices with no load until the time to live ends and counts a hit", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reader := &scriptedReader{results: []loadResult{{closes: testCloses(420.55)}}}
			cache, _, metrics := newTestCache(reader)
			_, err := cache.DailyCloses(context.Background(), testSymbol(t))
			require.NoError(t, err)

			time.Sleep(testSettings.TimeToLive - time.Nanosecond)
			closes, err := cache.DailyCloses(context.Background(), testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, testCloses(420.55), closes)
			assert.Equal(t, 1, reader.loadCount())
			hits, _, _, _ := metrics.counts()
			assert.Equal(t, 1, hits)
		})
	})

	t.Run("returns the stored prices with no load after the time to live ends and counts a stale read", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reader := &scriptedReader{results: []loadResult{{closes: testCloses(420.55)}}}
			cache, _, metrics := newTestCache(reader)
			_, err := cache.DailyCloses(context.Background(), testSymbol(t))
			require.NoError(t, err)

			time.Sleep(testSettings.TimeToLive)
			closes, err := cache.DailyCloses(context.Background(), testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, testCloses(420.55), closes)
			assert.Equal(t, 1, reader.loadCount())
			_, stales, _, _ := metrics.counts()
			assert.Equal(t, 1, stales)
		})
	})

	t.Run("returns the error of a failed load and does not store it, so the next read loads again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loadErr := errors.New("upstream down")
			reader := &scriptedReader{results: []loadResult{{err: loadErr}, {closes: testCloses(420.55)}}}
			cache, _, _ := newTestCache(reader)

			_, err := cache.DailyCloses(context.Background(), testSymbol(t))
			require.ErrorIs(t, err, loadErr)
			closes, err := cache.DailyCloses(context.Background(), testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, testCloses(420.55), closes)
			assert.Equal(t, 2, reader.loadCount())
		})
	})

	t.Run("reads at the same time share one load", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reader := &gatedReader{release: make(chan struct{}), result: loadResult{closes: testCloses(420.55)}}
			cache, _, metrics := newTestCache(reader)

			results := make(chan []stockticker.DailyClose, 3)
			for range 3 {
				go func() {
					closes, _ := cache.DailyCloses(context.Background(), testSymbol(t))
					results <- closes
				}()
			}
			synctest.Wait()
			close(reader.release)

			for range 3 {
				assert.Equal(t, testCloses(420.55), <-results)
			}
			assert.Equal(t, 1, reader.loadCount())
			_, _, misses, _ := metrics.counts()
			assert.Equal(t, 3, misses)
		})
	})

	t.Run("continues the load after the read stops waiting and stores the prices for the next read", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reader := &gatedReader{release: make(chan struct{}), result: loadResult{closes: testCloses(420.55)}}
			cache, _, _ := newTestCache(reader)

			ctx, cancel := context.WithCancel(context.Background())
			errs := make(chan error, 1)
			go func() {
				_, err := cache.DailyCloses(ctx, testSymbol(t))
				errs <- err
			}()
			synctest.Wait()
			cancel()
			require.ErrorIs(t, <-errs, context.Canceled)

			close(reader.release)
			synctest.Wait()
			closes, err := cache.DailyCloses(context.Background(), testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, testCloses(420.55), closes)
			assert.Equal(t, 1, reader.loadCount())
		})
	})

	t.Run("cancels a load that is longer than the load timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			cache, _, _ := newTestCache(readerFunc(func(ctx context.Context, _ stockticker.Symbol) ([]stockticker.DailyClose, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			}))

			_, err := cache.DailyCloses(context.Background(), testSymbol(t))

			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Equal(t, testSettings.LoadTimeout, time.Since(start))
		})
	})

	t.Run("gives the load the values of the context of the read", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var gotRequestID any
			cache, _, _ := newTestCache(readerFunc(func(ctx context.Context, _ stockticker.Symbol) ([]stockticker.DailyClose, error) {
				gotRequestID = ctx.Value(requestIDKey{})
				return testCloses(420.55), nil
			}))

			ctx := context.WithValue(context.Background(), requestIDKey{}, "request-1")
			_, err := cache.DailyCloses(ctx, testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, "request-1", gotRequestID)
		})
	})

	t.Run("records each load with its result and duration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			results := []loadResult{{err: errors.New("upstream down")}, {closes: testCloses(420.55)}}
			calls := 0
			cache, _, metrics := newTestCache(readerFunc(func(context.Context, stockticker.Symbol) ([]stockticker.DailyClose, error) {
				result := results[calls]
				calls++
				time.Sleep(200 * time.Millisecond)
				return result.closes, result.err
			}))

			_, _ = cache.DailyCloses(context.Background(), testSymbol(t))
			_, _ = cache.DailyCloses(context.Background(), testSymbol(t))

			succeeded, failed := metrics.loadDurations()
			assert.Equal(t, []time.Duration{200 * time.Millisecond}, succeeded)
			assert.Equal(t, []time.Duration{200 * time.Millisecond}, failed)
		})
	})

	t.Run("logs a miss and the load with the context of the read, then a hit", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cache, logger, _ := newTestCache(&scriptedReader{results: []loadResult{{closes: testCloses(420.55)}}})

			ctx := context.WithValue(context.Background(), requestIDKey{}, "request-1")
			_, err := cache.DailyCloses(ctx, testSymbol(t))
			require.NoError(t, err)
			_, err = cache.DailyCloses(ctx, testSymbol(t))
			require.NoError(t, err)

			assert.Equal(t, []string{
				"cache miss, waits for the load symbol=MSFT",
				"load succeeded symbol=MSFT duration=0s",
				"cache hit symbol=MSFT",
			}, logger.debugMessages())
			for _, loggedContext := range logger.recordedContexts() {
				assert.Equal(t, "request-1", loggedContext.Value(requestIDKey{}))
			}
		})
	})
}

func TestReadThrough_Refresh(t *testing.T) {
	t.Run("loads and stores the prices when the store has none", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reader := &scriptedReader{results: []loadResult{{closes: testCloses(420.55)}}}
			cache, _, metrics := newTestCache(reader)

			err := cache.Refresh(context.Background(), testSymbol(t))
			require.NoError(t, err)
			closes, err := cache.DailyCloses(context.Background(), testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, testCloses(420.55), closes)
			assert.Equal(t, 1, reader.loadCount())
			hits, _, misses, _ := metrics.counts()
			assert.Equal(t, 1, hits)
			assert.Equal(t, 0, misses)
		})
	})

	t.Run("skips the load and counts a skip when the stored prices are from this refresh interval", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reader := &scriptedReader{results: []loadResult{{closes: testCloses(420.55)}}}
			cache, _, metrics := newTestCache(reader)
			require.NoError(t, cache.Refresh(context.Background(), testSymbol(t)))

			time.Sleep(testSettings.RefreshInterval - time.Nanosecond)
			err := cache.Refresh(context.Background(), testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, 1, reader.loadCount())
			_, _, _, skips := metrics.counts()
			assert.Equal(t, 1, skips)
		})
	})

	t.Run("loads again when the stored prices are from an earlier refresh interval", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reader := &scriptedReader{results: []loadResult{{closes: testCloses(420.55)}, {closes: testCloses(421.10)}}}
			cache, _, _ := newTestCache(reader)
			require.NoError(t, cache.Refresh(context.Background(), testSymbol(t)))

			time.Sleep(testSettings.RefreshInterval)
			err := cache.Refresh(context.Background(), testSymbol(t))
			require.NoError(t, err)
			closes, err := cache.DailyCloses(context.Background(), testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, testCloses(421.10), closes)
			assert.Equal(t, 2, reader.loadCount())
		})
	})

	t.Run("keeps the stored prices when the load fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loadErr := errors.New("upstream down")
			reader := &scriptedReader{results: []loadResult{{closes: testCloses(420.55)}, {err: loadErr}}}
			cache, _, _ := newTestCache(reader)
			require.NoError(t, cache.Refresh(context.Background(), testSymbol(t)))

			time.Sleep(testSettings.RefreshInterval)
			err := cache.Refresh(context.Background(), testSymbol(t))
			require.ErrorIs(t, err, loadErr)
			closes, err := cache.DailyCloses(context.Background(), testSymbol(t))

			require.NoError(t, err)
			assert.Equal(t, testCloses(420.55), closes)
		})
	})

	t.Run("shares one load with a read miss", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reader := &gatedReader{release: make(chan struct{}), result: loadResult{closes: testCloses(420.55)}}
			cache, _, _ := newTestCache(reader)

			errs := make(chan error, 2)
			go func() {
				errs <- cache.Refresh(context.Background(), testSymbol(t))
			}()
			go func() {
				_, err := cache.DailyCloses(context.Background(), testSymbol(t))
				errs <- err
			}()
			synctest.Wait()
			close(reader.release)

			require.NoError(t, <-errs)
			require.NoError(t, <-errs)
			assert.Equal(t, 1, reader.loadCount())
		})
	})
}
