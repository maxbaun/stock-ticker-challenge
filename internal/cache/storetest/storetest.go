package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/cache"
)

func Run(t *testing.T, newStore func(t *testing.T) cache.Store[string]) {
	t.Helper()

	t.Run("returns not found for a key that was never set", func(t *testing.T) {
		store := newStore(t)

		value, found, err := store.Get(context.Background(), "MSFT")

		require.NoError(t, err)
		assert.False(t, found)
		assert.Equal(t, "", value)
	})

	t.Run("returns the value after Set", func(t *testing.T) {
		store := newStore(t)
		require.NoError(t, store.Set(context.Background(), "MSFT", "MSFT closes", time.Minute))

		value, found, err := store.Get(context.Background(), "MSFT")

		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, "MSFT closes", value)
	})

	t.Run("returns the last value after two calls to Set for one key", func(t *testing.T) {
		store := newStore(t)
		require.NoError(t, store.Set(context.Background(), "MSFT", "first", time.Minute))
		require.NoError(t, store.Set(context.Background(), "MSFT", "second", time.Minute))

		value, found, err := store.Get(context.Background(), "MSFT")

		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, "second", value)
	})

	t.Run("keeps the values of different keys separate", func(t *testing.T) {
		store := newStore(t)
		require.NoError(t, store.Set(context.Background(), "MSFT", "MSFT closes", time.Minute))
		require.NoError(t, store.Set(context.Background(), "IBM", "IBM closes", time.Minute))

		msftValue, msftFound, err := store.Get(context.Background(), "MSFT")
		require.NoError(t, err)
		ibmValue, ibmFound, err := store.Get(context.Background(), "IBM")
		require.NoError(t, err)

		assert.True(t, msftFound)
		assert.Equal(t, "MSFT closes", msftValue)
		assert.True(t, ibmFound)
		assert.Equal(t, "IBM closes", ibmValue)
	})
}
