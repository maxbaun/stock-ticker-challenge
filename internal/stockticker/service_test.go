package stockticker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Summary(t *testing.T) {
	t.Run("returns the newest 7 closes, newest first, when the reader has 8", func(t *testing.T) {
		reader := &fakePriceReader{closes: []DailyClose{
			{Date: time.Date(2026, time.December, 2, 0, 0, 0, 0, time.UTC), ClosingPrice: 417.85},
			{Date: time.Date(2026, time.November, 28, 0, 0, 0, 0, time.UTC), ClosingPrice: 415.00},
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
			{Date: time.Date(2026, time.December, 4, 0, 0, 0, 0, time.UTC), ClosingPrice: 419.75},
			{Date: time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC), ClosingPrice: 416.40},
			{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
			{Date: time.Date(2026, time.December, 3, 0, 0, 0, 0, time.UTC), ClosingPrice: 422.00},
			{Date: time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC), ClosingPrice: 421.30},
		}}
		symbol, err := ParseSymbol("MSFT")
		require.NoError(t, err)
		days, err := NewNumberOfDays(7, 100)
		require.NoError(t, err)

		summary, err := NewService(reader).Summary(context.Background(), symbol, days)

		require.NoError(t, err)
		assert.Equal(t, []DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
			{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
			{Date: time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC), ClosingPrice: 421.30},
			{Date: time.Date(2026, time.December, 4, 0, 0, 0, 0, time.UTC), ClosingPrice: 419.75},
			{Date: time.Date(2026, time.December, 3, 0, 0, 0, 0, time.UTC), ClosingPrice: 422.00},
			{Date: time.Date(2026, time.December, 2, 0, 0, 0, 0, time.UTC), ClosingPrice: 417.85},
			{Date: time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC), ClosingPrice: 416.40},
		}, summary.DailyCloses)
		assert.Equal(t, symbol, summary.Symbol)
		assert.Equal(t, time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), summary.AsOf)
	})

	t.Run("returns the average of the newest 7 closes, rounded to 4 decimal places", func(t *testing.T) {
		reader := &fakePriceReader{closes: []DailyClose{
			{Date: time.Date(2026, time.December, 2, 0, 0, 0, 0, time.UTC), ClosingPrice: 417.85},
			{Date: time.Date(2026, time.November, 28, 0, 0, 0, 0, time.UTC), ClosingPrice: 415.00},
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
			{Date: time.Date(2026, time.December, 4, 0, 0, 0, 0, time.UTC), ClosingPrice: 419.75},
			{Date: time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC), ClosingPrice: 416.40},
			{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
			{Date: time.Date(2026, time.December, 3, 0, 0, 0, 0, time.UTC), ClosingPrice: 422.00},
			{Date: time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC), ClosingPrice: 421.30},
		}}
		symbol, err := ParseSymbol("MSFT")
		require.NoError(t, err)
		days, err := NewNumberOfDays(7, 100)
		require.NoError(t, err)

		summary, err := NewService(reader).Summary(context.Background(), symbol, days)

		require.NoError(t, err)
		assert.Equal(t, 419.4214, summary.AverageClosingPrice)
	})

	t.Run("returns all closes and their average when the reader has fewer than the number of days", func(t *testing.T) {
		reader := &fakePriceReader{closes: []DailyClose{
			{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}}
		symbol, err := ParseSymbol("MSFT")
		require.NoError(t, err)
		days, err := NewNumberOfDays(7, 100)
		require.NoError(t, err)

		summary, err := NewService(reader).Summary(context.Background(), symbol, days)

		require.NoError(t, err)
		assert.Equal(t, []DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
			{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
		}, summary.DailyCloses)
		assert.Equal(t, 419.325, summary.AverageClosingPrice)
	})

	t.Run("does not change the order of the slice that the reader returns", func(t *testing.T) {
		readerCloses := []DailyClose{
			{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}
		reader := &fakePriceReader{closes: readerCloses}
		symbol, err := ParseSymbol("MSFT")
		require.NoError(t, err)
		days, err := NewNumberOfDays(7, 100)
		require.NoError(t, err)

		_, err = NewService(reader).Summary(context.Background(), symbol, days)

		require.NoError(t, err)
		assert.Equal(t, []DailyClose{
			{Date: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC), ClosingPrice: 418.10},
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}, readerCloses)
	})

	t.Run("reads the closes of the symbol", func(t *testing.T) {
		reader := &fakePriceReader{closes: []DailyClose{
			{Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC), ClosingPrice: 420.55},
		}}
		symbol, err := ParseSymbol("MSFT")
		require.NoError(t, err)
		days, err := NewNumberOfDays(7, 100)
		require.NoError(t, err)

		_, err = NewService(reader).Summary(context.Background(), symbol, days)

		require.NoError(t, err)
		assert.Equal(t, []Symbol{symbol}, reader.symbols)
	})

	t.Run("returns ErrSymbolNotFound when the reader returns no closes", func(t *testing.T) {
		reader := &fakePriceReader{closes: []DailyClose{}}
		symbol, err := ParseSymbol("MSFT")
		require.NoError(t, err)
		days, err := NewNumberOfDays(7, 100)
		require.NoError(t, err)

		_, err = NewService(reader).Summary(context.Background(), symbol, days)

		assert.ErrorIs(t, err, ErrSymbolNotFound)
	})

	t.Run("returns the reader error, wrapped, when the reader fails", func(t *testing.T) {
		readerErr := errors.New("connection refused")
		reader := &fakePriceReader{err: readerErr}
		symbol, err := ParseSymbol("MSFT")
		require.NoError(t, err)
		days, err := NewNumberOfDays(7, 100)
		require.NoError(t, err)

		_, err = NewService(reader).Summary(context.Background(), symbol, days)

		assert.ErrorIs(t, err, readerErr)
		assert.EqualError(t, err, "read daily closes of MSFT: connection refused")
	})
}
