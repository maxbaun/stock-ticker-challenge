package memorystore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"stock-ticker-challenge/internal/cache"
	"stock-ticker-challenge/internal/stockticker"
)

var _ cache.Store = (*Store)(nil)

func TestStore(t *testing.T) {
	msft, err := stockticker.ParseSymbol("MSFT")
	require.NoError(t, err)
	aapl, err := stockticker.ParseSymbol("AAPL")
	require.NoError(t, err)

	t.Run("returns not found for a symbol that was never set", func(t *testing.T) {
		store := New()

		_, found := store.Get(msft)

		assert.False(t, found)
	})

	t.Run("returns the entry that was set for the symbol", func(t *testing.T) {
		store := New()
		entry := cache.Entry{
			DailyCloses: []stockticker.DailyClose{{Date: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55}},
			StoredAt:    time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		}

		store.Set(msft, entry)
		got, found := store.Get(msft)

		assert.True(t, found)
		assert.Equal(t, entry, got)
	})

	t.Run("keeps a separate entry for each symbol", func(t *testing.T) {
		store := New()

		store.Set(msft, cache.Entry{StoredAt: time.Unix(1, 0)})
		store.Set(aapl, cache.Entry{StoredAt: time.Unix(2, 0)})
		got, _ := store.Get(msft)

		assert.Equal(t, time.Unix(1, 0), got.StoredAt)
	})

	t.Run("replaces the entry of a symbol that is set again", func(t *testing.T) {
		store := New()

		store.Set(msft, cache.Entry{StoredAt: time.Unix(1, 0)})
		store.Set(msft, cache.Entry{StoredAt: time.Unix(2, 0)})
		got, _ := store.Get(msft)

		assert.Equal(t, time.Unix(2, 0), got.StoredAt)
	})
}
