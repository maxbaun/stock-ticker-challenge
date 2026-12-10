package memorystore

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/config"
)

func TestNew(t *testing.T) {
	t.Run("returns all the problems of an empty configuration", func(t *testing.T) {
		store, err := New[string](Config{})

		assert.Nil(t, store)
		assert.EqualError(t, err, "memorystore config: Name is empty\n"+
			"MaximumEntries must be 1 or more\n"+
			"Logger is nil\n"+
			"Metrics is nil")
	})

	t.Run("returns a store for a valid configuration", func(t *testing.T) {
		store, err := New[string](Config{
			Name:     "users",
			Settings: Settings{MaximumEntries: 10},
			Logger:   &recordingLogger{},
			Metrics:  &recordingMetrics{},
		})

		assert.NoError(t, err)
		assert.NotNil(t, store)
	})
}

func TestStore_Get(t *testing.T) {
	t.Run("returns no value for a key that it does not have", func(t *testing.T) {
		store := newTestStore(t)

		value, found, err := store.Get(context.Background(), "user-1")

		require.NoError(t, err)
		assert.False(t, found)
		assert.Equal(t, "", value)
	})

	t.Run("returns the value until the time to live ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store := newTestStore(t)
			require.NoError(t, store.Set(context.Background(), "user-1", "user 1 profile", time.Minute))

			time.Sleep(time.Minute - time.Nanosecond)
			value, found, err := store.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.True(t, found)
			assert.Equal(t, "user 1 profile", value)
		})
	})

	t.Run("returns no value when the time to live ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store := newTestStore(t)
			require.NoError(t, store.Set(context.Background(), "user-1", "user 1 profile", time.Minute))

			time.Sleep(time.Minute)
			_, found, err := store.Get(context.Background(), "user-1")

			require.NoError(t, err)
			assert.False(t, found)
		})
	})
}

func TestStore_Set(t *testing.T) {
	t.Run("keeps a separate value for each key", func(t *testing.T) {
		store := newTestStore(t)
		require.NoError(t, store.Set(context.Background(), "user-1", "user 1 profile", time.Minute))
		require.NoError(t, store.Set(context.Background(), "user-2", "user 2 profile", time.Minute))

		user1Value, _, err := store.Get(context.Background(), "user-1")
		require.NoError(t, err)
		user2Value, _, err := store.Get(context.Background(), "user-2")
		require.NoError(t, err)

		assert.Equal(t, "user 1 profile", user1Value)
		assert.Equal(t, "user 2 profile", user2Value)
	})

	t.Run("records the number of keys after each write", func(t *testing.T) {
		metrics := &recordingMetrics{}
		store := newTestStoreWith(t, 10, &recordingLogger{}, metrics)

		require.NoError(t, store.Set(context.Background(), "user-1", "user 1 profile", time.Minute))
		require.NoError(t, store.Set(context.Background(), "user-2", "user 2 profile", time.Minute))
		require.NoError(t, store.Set(context.Background(), "user-1", "user 1 new profile", time.Minute))

		assert.Equal(t, []int{1, 2, 2}, metrics.recordedEntryCounts())
	})

	t.Run("removes a key when it stores a new key in a full store", func(t *testing.T) {
		metrics := &recordingMetrics{}
		store := newTestStoreWith(t, 1, &recordingLogger{}, metrics)

		require.NoError(t, store.Set(context.Background(), "user-1", "user 1 profile", time.Minute))
		require.NoError(t, store.Set(context.Background(), "user-2", "user 2 profile", time.Minute))

		_, user1Found, err := store.Get(context.Background(), "user-1")
		require.NoError(t, err)
		_, user2Found, err := store.Get(context.Background(), "user-2")
		require.NoError(t, err)

		assert.False(t, user1Found)
		assert.True(t, user2Found)
		assert.Equal(t, 1, metrics.evictionCount())
		assert.Equal(t, []int{1, 1}, metrics.recordedEntryCounts())
	})

	t.Run("does not remove a key when it stores a new value for a key that is in a full store", func(t *testing.T) {
		metrics := &recordingMetrics{}
		store := newTestStoreWith(t, 1, &recordingLogger{}, metrics)

		require.NoError(t, store.Set(context.Background(), "user-1", "first", time.Minute))
		require.NoError(t, store.Set(context.Background(), "user-1", "second", time.Minute))

		value, found, err := store.Get(context.Background(), "user-1")

		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, "second", value)
		assert.Equal(t, 0, metrics.evictionCount())
	})

	t.Run("logs the key that a full store removes, with the context of the write", func(t *testing.T) {
		logger := &recordingLogger{}
		store := newTestStoreWith(t, 1, logger, &recordingMetrics{})
		ctx := context.WithValue(context.Background(), requestIDKey{}, "request-1")

		require.NoError(t, store.Set(ctx, "user-1", "user 1 profile", time.Minute))
		require.NoError(t, store.Set(ctx, "user-2", "user 2 profile", time.Minute))

		assert.Equal(t, []string{"store full, removed a random key key=user-2 removed_key=user-1"}, logger.debugMessages())
		require.Len(t, logger.recordedContexts(), 1)
		assert.Equal(t, "request-1", logger.recordedContexts()[0].Value(requestIDKey{}))
	})
}

func TestSettings(t *testing.T) {
	t.Run("loads the default maximum entries, and the default is valid", func(t *testing.T) {
		var serviceConfig struct {
			UsersCacheStore Settings `envPrefix:"USERS_CACHE_"`
		}

		err := config.LoadFromEnvironment(&serviceConfig)

		require.NoError(t, err)
		assert.Equal(t, Settings{MaximumEntries: 1000}, serviceConfig.UsersCacheStore)
		store, err := New[string](Config{
			Name:     "users",
			Settings: serviceConfig.UsersCacheStore,
			Logger:   &recordingLogger{},
			Metrics:  &recordingMetrics{},
		})
		assert.NoError(t, err)
		assert.NotNil(t, store)
	})

	t.Run("loads the maximum entries from the environment under the prefix of the cache", func(t *testing.T) {
		var serviceConfig struct {
			UsersCacheStore Settings `envPrefix:"USERS_CACHE_"`
		}
		t.Setenv("USERS_CACHE_MAXIMUM_ENTRIES", "50")

		err := config.LoadFromEnvironment(&serviceConfig)

		require.NoError(t, err)
		assert.Equal(t, 50, serviceConfig.UsersCacheStore.MaximumEntries)
	})
}

func newTestStoreWith(t *testing.T, maximumEntries int, logger *recordingLogger, metrics *recordingMetrics) *Store[string] {
	t.Helper()

	store, err := New[string](Config{
		Name:     "users",
		Settings: Settings{MaximumEntries: maximumEntries},
		Logger:   logger,
		Metrics:  metrics,
	})
	require.NoError(t, err)

	return store
}

func newTestStore(t *testing.T) *Store[string] {
	t.Helper()

	return newTestStoreWith(t, 10, &recordingLogger{}, &recordingMetrics{})
}
