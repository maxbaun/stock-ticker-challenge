package cache

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/config"
)

func TestNewReadThrough(t *testing.T) {
	t.Run("returns all the problems of an empty configuration, a nil store and a nil load", func(t *testing.T) {
		cache, err := NewReadThrough[string](Config{}, nil, nil)

		assert.Nil(t, cache)
		assert.EqualError(t, err, "cache config: Name is empty\n"+
			"TimeToLive must be more than 0\n"+
			"LoadTimeout must be more than 0\n"+
			"StoreTimeout must be more than 0\n"+
			"Logger is nil\n"+
			"Metrics is nil\n"+
			"store is nil\n"+
			"load is nil")
	})

	t.Run("returns a read-through cache for a valid configuration", func(t *testing.T) {
		loader := &scriptedLoader{}
		cache, err := NewReadThrough(Config{
			Name:     "users",
			Settings: Settings{TimeToLive: time.Minute, LoadTimeout: time.Second, StoreTimeout: time.Second},
			Logger:   &recordingLogger{},
			Metrics:  &recordingMetrics{},
		}, newTestMemoryStore(t), loader.load)

		assert.NoError(t, err)
		assert.NotNil(t, cache)
	})
}

func TestReadThrough_Get(t *testing.T) {
	t.Run("loads the value on the first read of a key and counts a miss", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "user 1 profile"}}}}
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			value, err := cache.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, "user 1 profile", value)
			assert.Equal(t, 1, loader.loadCount("user-1"))
			assert.Equal(t, 1, metrics.missCount())
		})
	})
	t.Run("returns the stored value with no load until the time to live ends and counts a hit", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "first"}, {value: "second"}}}}
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")
			require.NoError(t, err)

			time.Sleep(time.Minute - time.Nanosecond)
			value, err := cache.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, "first", value)
			assert.Equal(t, 1, loader.loadCount("user-1"))
			assert.Equal(t, 1, metrics.hitCount())
		})
	})
	t.Run("loads the value again when the time to live ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "first"}, {value: "second"}}}}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")
			require.NoError(t, err)

			time.Sleep(time.Minute)
			value, err := cache.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, "second", value)
			assert.Equal(t, 2, loader.loadCount("user-1"))
		})
	})
	t.Run("gives the key to the load and keeps a separate value for each key", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "user 1 profile"}}, "user-2": {{value: "user 2 profile"}}}}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")
			require.NoError(t, err)
			_, err = cache.Get(context.Background(), "user-2")
			require.NoError(t, err)

			user1Value, err := cache.Get(context.Background(), "user-1")
			require.NoError(t, err)
			user2Value, err := cache.Get(context.Background(), "user-2")
			require.NoError(t, err)

			assert.Equal(t, "user 1 profile", user1Value)
			assert.Equal(t, "user 2 profile", user2Value)
			assert.Equal(t, 1, loader.loadCount("user-1"))
			assert.Equal(t, 1, loader.loadCount("user-2"))
		})
	})
	t.Run("returns the error of a failed load and does not keep it, so the next read loads again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{err: errors.New("upstream unavailable")}, {value: "user 1 profile"}}}}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")
			require.EqualError(t, err, "upstream unavailable")

			value, err := cache.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, "user 1 profile", value)
			assert.Equal(t, 2, loader.loadCount("user-1"))
		})
	})
	t.Run("returns the error, not the expired value, when the load after the time to live fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "first"}, {err: errors.New("upstream unavailable")}}}}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")
			require.NoError(t, err)

			time.Sleep(time.Minute)
			value, err := cache.Get(context.Background(), "user-1")

			assert.EqualError(t, err, "upstream unavailable")
			assert.Equal(t, "", value)
		})
	})
}

func TestReadThrough_Get_SharedLoad(t *testing.T) {
	t.Run("reads of the same key at the same time share one load", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &gatedLoader{release: make(chan struct{}), result: loadResult{value: "user 1 profile"}}
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			values := make(chan string, 3)
			for range 3 {
				go func() {
					value, _ := cache.Get(context.Background(), "user-1")
					values <- value
				}()
			}
			synctest.Wait()
			close(loader.release)

			assert.Equal(t, "user 1 profile", <-values)
			assert.Equal(t, "user 1 profile", <-values)
			assert.Equal(t, "user 1 profile", <-values)
			assert.Equal(t, 1, loader.loadCount())
			assert.Equal(t, 3, metrics.missCount())
		})
	})
}

func TestReadThrough_Refresh(t *testing.T) {
	t.Run("loads and stores the value without a read of the store", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "user 1 profile"}}}}
			store := &recordingStore{Store: newTestMemoryStore(t)}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, store, loader.load)
			require.NoError(t, err)

			err = cache.Refresh(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, 1, loader.loadCount("user-1"))
			assert.Equal(t, 0, store.readCount())
			value, found, err := store.Store.Get(context.Background(), "user-1")
			require.NoError(t, err)
			assert.True(t, found)
			assert.Equal(t, "user 1 profile", value)
		})
	})

	t.Run("loads again when the key is already in the store", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "first"}, {value: "second"}}}}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)
			_, err = cache.Get(context.Background(), "user-1")
			require.NoError(t, err)

			err = cache.Refresh(context.Background(), "user-1")
			require.NoError(t, err)
			value, err := cache.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, "second", value)
			assert.Equal(t, 2, loader.loadCount("user-1"))
		})
	})

	t.Run("shares one load with a read miss of the same key", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &gatedLoader{release: make(chan struct{}), result: loadResult{value: "user 1 profile"}}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			refreshErr := make(chan error, 1)
			values := make(chan string, 1)
			go func() { refreshErr <- cache.Refresh(context.Background(), "user-1") }()
			go func() {
				value, _ := cache.Get(context.Background(), "user-1")
				values <- value
			}()
			synctest.Wait()
			close(loader.release)

			assert.NoError(t, <-refreshErr)
			assert.Equal(t, "user 1 profile", <-values)
			assert.Equal(t, 1, loader.loadCount())
		})
	})

	t.Run("keeps the old value in the store when the load fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "user 1 profile"}, {err: errors.New("upstream unavailable")}}}}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)
			_, err = cache.Get(context.Background(), "user-1")
			require.NoError(t, err)

			refreshErr := cache.Refresh(context.Background(), "user-1")
			value, err := cache.Get(context.Background(), "user-1")

			assert.EqualError(t, refreshErr, "upstream unavailable")
			require.NoError(t, err)
			assert.Equal(t, "user 1 profile", value)
			assert.Equal(t, 2, loader.loadCount("user-1"))
		})
	})

	t.Run("records the load metrics, and no hit or miss", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "user 1 profile"}, {err: errors.New("upstream unavailable")}}}}
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			require.NoError(t, cache.Refresh(context.Background(), "user-1"))
			require.Error(t, cache.Refresh(context.Background(), "user-1"))

			succeeded, failed := metrics.loadDurations()
			assert.Len(t, succeeded, 1)
			assert.Len(t, failed, 1)
			assert.Equal(t, 0, metrics.hitCount())
			assert.Equal(t, 0, metrics.missCount())
		})
	})
}

func TestReadThrough_Get_Store(t *testing.T) {
	t.Run("does not write the value of a failed load to the store", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"unknown-1": {{err: errors.New("the user does not exist")}}}}
			store := newTestMemoryStore(t)
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, store, loader.load)
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "unknown-1")
			require.Error(t, err)

			_, found, err := store.Get(context.Background(), "unknown-1")

			require.NoError(t, err)
			assert.False(t, found)
		})
	})
	t.Run("loads the value and logs an error when the store read fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "user 1 profile"}}}}
			logger := &recordingLogger{}
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  logger,
				Metrics: metrics,
			}, &failingStore{readErr: errors.New("store unavailable")}, loader.load)
			require.NoError(t, err)

			value, err := cache.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, "user 1 profile", value)
			assert.Equal(t, 1, loader.loadCount("user-1"))
			assert.Equal(t, 1, metrics.missCount())
			assert.Equal(t, []string{"store read failed, loads the value key=user-1 error=store unavailable"}, logger.errorMessages())
			assert.Equal(t, []string{"read error"}, metrics.recordedStoreFailures())
		})
	})
	t.Run("returns the loaded value and logs an error when the store write fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "user 1 profile"}}}}
			logger := &recordingLogger{}
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  logger,
				Metrics: metrics,
			}, &failingStore{writeErr: errors.New("store unavailable")}, loader.load)
			require.NoError(t, err)

			value, err := cache.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, "user 1 profile", value)
			assert.Equal(t, []string{"store write failed key=user-1 error=store unavailable"}, logger.errorMessages())
			assert.Equal(t, []string{"write error"}, metrics.recordedStoreFailures())
		})
	})
	t.Run("loads the value and logs an error when a store read is longer than the store timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "user 1 profile"}}}}
			logger := &recordingLogger{}
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  logger,
				Metrics: metrics,
			}, &blockingStore{blockReads: true}, loader.load)
			require.NoError(t, err)

			start := time.Now()
			value, err := cache.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, "user 1 profile", value)
			assert.Equal(t, time.Second, time.Since(start))
			assert.Equal(t, []string{"store read failed, loads the value key=user-1 error=context deadline exceeded"}, logger.errorMessages())
			assert.Equal(t, []string{"read timeout"}, metrics.recordedStoreFailures())
		})
	})
	t.Run("returns the loaded value and ends the shared load when a store write is longer than the store timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "first"}, {value: "second"}}}}
			logger := &recordingLogger{}
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  logger,
				Metrics: metrics,
			}, &blockingStore{blockWrites: true}, loader.load)
			require.NoError(t, err)

			start := time.Now()
			first, err := cache.Get(context.Background(), "user-1")
			require.NoError(t, err)
			second, err := cache.Get(context.Background(), "user-1")
			require.NoError(t, err)

			assert.Equal(t, "first", first)
			assert.Equal(t, "second", second)
			assert.Equal(t, 2*time.Second, time.Since(start))
			assert.Equal(t, []string{
				"store write failed key=user-1 error=context deadline exceeded",
				"store write failed key=user-1 error=context deadline exceeded",
			}, logger.errorMessages())
			assert.Equal(t, []string{"write timeout", "write timeout"}, metrics.recordedStoreFailures())
		})
	})
}

func TestReadThrough_Get_Cancellation(t *testing.T) {
	t.Run("continues the load after the read stops waiting and stores the value for the next read", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &gatedLoader{release: make(chan struct{}), result: loadResult{value: "user 1 profile"}}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			ctx, cancel := context.WithCancel(context.Background())
			errs := make(chan error, 1)
			go func() {
				_, err := cache.Get(ctx, "user-1")
				errs <- err
			}()
			synctest.Wait()
			cancel()
			require.ErrorIs(t, <-errs, context.Canceled)

			close(loader.release)
			synctest.Wait()
			value, err := cache.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.Equal(t, "user 1 profile", value)
			assert.Equal(t, 1, loader.loadCount())
		})
	})
	t.Run("cancels a load that is longer than the load timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), func(ctx context.Context, _ string) (string, error) {
				<-ctx.Done()
				return "", ctx.Err()
			})
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")

			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Equal(t, time.Second, time.Since(start))
		})
	})
}

func TestReadThrough_Get_Load(t *testing.T) {
	t.Run("gives the load the values of the context of the read", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var gotRequestID any
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), func(ctx context.Context, _ string) (string, error) {
				gotRequestID = ctx.Value(requestIDKey{})
				return "user 1 profile", nil
			})
			require.NoError(t, err)

			ctx := context.WithValue(context.Background(), requestIDKey{}, "request-1")
			_, err = cache.Get(ctx, "user-1")

			require.NoError(t, err)
			assert.Equal(t, "request-1", gotRequestID)
		})
	})
	t.Run("returns a panic in the load as an error to each read, logs it with the stack and counts a failed load", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			release := make(chan struct{})
			logger := &recordingLogger{}
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  logger,
				Metrics: metrics,
			}, newTestMemoryStore(t), func(context.Context, string) (string, error) {
				<-release
				panic("index out of range")
			})
			require.NoError(t, err)

			errs := make(chan error, 2)
			for range 2 {
				go func() {
					_, err := cache.Get(context.Background(), "user-1")
					errs <- err
				}()
			}
			synctest.Wait()
			close(release)

			assert.EqualError(t, <-errs, "load for user-1 panicked: index out of range")
			assert.EqualError(t, <-errs, "load for user-1 panicked: index out of range")
			require.Len(t, logger.errorMessages(), 1)
			assert.Contains(t, logger.errorMessages()[0], "load panicked key=user-1 panic=index out of range stack=goroutine ")
			_, failed := metrics.loadDurations()
			assert.Len(t, failed, 1)
		})
	})
	t.Run("records each load that succeeds with its duration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			}, newTestMemoryStore(t), func(context.Context, string) (string, error) {
				time.Sleep(200 * time.Millisecond)
				return "user 1 profile", nil
			})
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")
			require.NoError(t, err)

			succeeded, failed := metrics.loadDurations()
			assert.Equal(t, []time.Duration{200 * time.Millisecond}, succeeded)
			assert.Empty(t, failed)
		})
	})
	t.Run("records each load that fails with its duration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			metrics := &recordingMetrics{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  &recordingLogger{},
				Metrics: metrics,
			}, newTestMemoryStore(t), func(context.Context, string) (string, error) {
				time.Sleep(300 * time.Millisecond)
				return "", errors.New("upstream unavailable")
			})
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")
			require.Error(t, err)

			succeeded, failed := metrics.loadDurations()
			assert.Empty(t, succeeded)
			assert.Equal(t, []time.Duration{300 * time.Millisecond}, failed)
		})
	})
}

func TestReadThrough_Get_DebugLogs(t *testing.T) {
	t.Run("logs a miss and the load that succeeded, then a hit", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			logger := &recordingLogger{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), func(context.Context, string) (string, error) {
				time.Sleep(200 * time.Millisecond)
				return "user 1 profile", nil
			})
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")
			require.NoError(t, err)
			_, err = cache.Get(context.Background(), "user-1")
			require.NoError(t, err)

			assert.Equal(t, []string{
				"cache miss, waits for the load key=user-1",
				"load succeeded key=user-1 duration=200ms",
				"cache hit key=user-1",
			}, logger.debugMessages())
		})
	})
	t.Run("logs a load that failed with its error, and writes no error line", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			logger := &recordingLogger{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), func(context.Context, string) (string, error) {
				return "", errors.New("upstream unavailable")
			})
			require.NoError(t, err)

			_, err = cache.Get(context.Background(), "user-1")
			require.Error(t, err)

			assert.Equal(t, []string{
				"cache miss, waits for the load key=user-1",
				"load failed key=user-1 duration=0s error=upstream unavailable",
			}, logger.debugMessages())
			assert.Empty(t, logger.errorMessages())
		})
	})
	t.Run("logs the load with the context of the read that started it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			loader := &scriptedLoader{results: map[string][]loadResult{"user-1": {{value: "user 1 profile"}}}}
			logger := &recordingLogger{}
			cache, err := NewReadThrough(Config{
				Name: "users",
				Settings: Settings{
					TimeToLive:   time.Minute,
					LoadTimeout:  time.Second,
					StoreTimeout: time.Second,
				},
				Logger:  logger,
				Metrics: &recordingMetrics{},
			}, newTestMemoryStore(t), loader.load)
			require.NoError(t, err)

			ctx := context.WithValue(context.Background(), requestIDKey{}, "request-1")
			_, err = cache.Get(ctx, "user-1")
			require.NoError(t, err)

			contexts := logger.recordedContexts()
			require.Len(t, contexts, 2)
			assert.Equal(t, "request-1", contexts[0].Value(requestIDKey{}))
			assert.Equal(t, "request-1", contexts[1].Value(requestIDKey{}))
		})
	})

}

func TestSettings(t *testing.T) {
	t.Run("returns an error that names the time to live when it is not set", func(t *testing.T) {
		var serviceConfig struct {
			UsersCache Settings `envPrefix:"USERS_CACHE_"`
		}

		err := config.LoadFromEnvironment(&serviceConfig)

		assert.EqualError(t, err, "USERS_CACHE_TIME_TO_LIVE is not set in the environment")
	})

	t.Run("loads the time to live and the defaults, and they are valid", func(t *testing.T) {
		var serviceConfig struct {
			UsersCache Settings `envPrefix:"USERS_CACHE_"`
		}
		t.Setenv("USERS_CACHE_TIME_TO_LIVE", "5m")

		err := config.LoadFromEnvironment(&serviceConfig)

		require.NoError(t, err)
		assert.Equal(t, Settings{
			TimeToLive:   5 * time.Minute,
			LoadTimeout:  12 * time.Second,
			StoreTimeout: time.Second,
		}, serviceConfig.UsersCache)
		loader := &scriptedLoader{}
		cache, err := NewReadThrough(Config{Name: "users", Settings: serviceConfig.UsersCache, Logger: &recordingLogger{}, Metrics: &recordingMetrics{}}, newTestMemoryStore(t), loader.load)
		assert.NoError(t, err)
		assert.NotNil(t, cache)
	})
}
