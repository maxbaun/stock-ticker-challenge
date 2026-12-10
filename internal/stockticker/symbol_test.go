package stockticker

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSymbol(t *testing.T) {
	t.Run("accepts a symbol of letters", func(t *testing.T) {
		symbol, err := ParseSymbol("MSFT")

		require.NoError(t, err)
		assert.Equal(t, "MSFT", symbol.String())
	})

	t.Run("removes the spaces and makes the symbol uppercase", func(t *testing.T) {
		symbol, err := ParseSymbol("  msft ")

		require.NoError(t, err)
		assert.Equal(t, "MSFT", symbol.String())
	})

	t.Run("accepts a share class after a dot", func(t *testing.T) {
		symbol, err := ParseSymbol("BRK.B")

		require.NoError(t, err)
		assert.Equal(t, "BRK.B", symbol.String())
	})

	t.Run("accepts a share class after a hyphen", func(t *testing.T) {
		symbol, err := ParseSymbol("BRK-B")

		require.NoError(t, err)
		assert.Equal(t, "BRK-B", symbol.String())
	})

	t.Run("accepts an exchange suffix of letters", func(t *testing.T) {
		symbol, err := ParseSymbol("TSCO.LON")

		require.NoError(t, err)
		assert.Equal(t, "TSCO.LON", symbol.String())
	})

	t.Run("accepts a symbol of digits with an exchange suffix", func(t *testing.T) {
		symbol, err := ParseSymbol("600104.SHH")

		require.NoError(t, err)
		assert.Equal(t, "600104.SHH", symbol.String())
	})

	t.Run("accepts a preferred share with two suffixes", func(t *testing.T) {
		symbol, err := ParseSymbol("ABR-P-D")

		require.NoError(t, err)
		assert.Equal(t, "ABR-P-D", symbol.String())
	})

	t.Run("accepts a warrant with two suffixes", func(t *testing.T) {
		symbol, err := ParseSymbol("MIMO-WS-A")

		require.NoError(t, err)
		assert.Equal(t, "MIMO-WS-A", symbol.String())
	})

	t.Run("refuses an empty symbol", func(t *testing.T) {
		_, err := ParseSymbol("")

		assert.ErrorIs(t, err, ErrInvalidSymbol)
	})

	t.Run("refuses a symbol that adds a query parameter", func(t *testing.T) {
		_, err := ParseSymbol("MSFT&apikey=x")

		assert.ErrorIs(t, err, ErrInvalidSymbol)
	})

	t.Run("refuses a symbol with a path", func(t *testing.T) {
		_, err := ParseSymbol("../MSFT")

		assert.ErrorIs(t, err, ErrInvalidSymbol)
	})

	t.Run("refuses a symbol of 11 characters", func(t *testing.T) {
		_, err := ParseSymbol("ABCDEFGHIJK")

		assert.ErrorIs(t, err, ErrInvalidSymbol)
	})

	t.Run("refuses three suffixes", func(t *testing.T) {
		_, err := ParseSymbol("ABR-P-D-X")

		assert.ErrorIs(t, err, ErrInvalidSymbol)
	})

	t.Run("refuses a slash", func(t *testing.T) {
		_, err := ParseSymbol("BC/PB")

		assert.ErrorIs(t, err, ErrInvalidSymbol)
	})

	t.Run("refuses a hyphen at the start", func(t *testing.T) {
		_, err := ParseSymbol("-P-HIZ")

		assert.ErrorIs(t, err, ErrInvalidSymbol)
	})

	t.Run("refuses a dot with no suffix", func(t *testing.T) {
		_, err := ParseSymbol("MSFT.")

		assert.ErrorIs(t, err, ErrInvalidSymbol)
	})
}
