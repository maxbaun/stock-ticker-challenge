package stockticker

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewNumberOfDays(t *testing.T) {
	t.Run("accepts a value between 1 and the maximum", func(t *testing.T) {
		days, err := NewNumberOfDays(7, 100)

		require.NoError(t, err)
		assert.Equal(t, 7, days.Int())
	})

	t.Run("accepts 1", func(t *testing.T) {
		days, err := NewNumberOfDays(1, 100)

		require.NoError(t, err)
		assert.Equal(t, 1, days.Int())
	})

	t.Run("accepts the maximum", func(t *testing.T) {
		days, err := NewNumberOfDays(100, 100)

		require.NoError(t, err)
		assert.Equal(t, 100, days.Int())
	})

	t.Run("refuses 0", func(t *testing.T) {
		_, err := NewNumberOfDays(0, 100)

		assert.ErrorIs(t, err, ErrInvalidNumberOfDays)
		assert.EqualError(t, err, "the number of days is not valid: it must be from 1 to 100, but it is 0")
	})

	t.Run("refuses a negative value", func(t *testing.T) {
		_, err := NewNumberOfDays(-1, 100)

		assert.ErrorIs(t, err, ErrInvalidNumberOfDays)
		assert.EqualError(t, err, "the number of days is not valid: it must be from 1 to 100, but it is -1")
	})

	t.Run("refuses a value more than the maximum", func(t *testing.T) {
		_, err := NewNumberOfDays(101, 100)

		assert.ErrorIs(t, err, ErrInvalidNumberOfDays)
		assert.EqualError(t, err, "the number of days is not valid: it must be from 1 to 100, but it is 101")
	})
}
