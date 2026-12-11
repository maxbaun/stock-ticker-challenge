package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRun(t *testing.T) {
	t.Run("returns nil with no components", func(t *testing.T) {
		err := Run(context.Background(), discardLogger{})

		assert.NoError(t, err)
	})

	t.Run("returns nil when the context is cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		api := Component{Name: "api", Run: func(ctx context.Context) error {
			<-ctx.Done()
			return nil
		}}
		worker := Component{Name: "worker", Run: func(ctx context.Context) error {
			<-ctx.Done()
			return nil
		}}

		err := Run(ctx, discardLogger{}, api, worker)

		assert.NoError(t, err)
	})

	t.Run("stops the other components when one fails", func(t *testing.T) {
		failure := errors.New("port in use")

		apiStopped := false
		api := Component{Name: "api", Run: func(ctx context.Context) error {
			<-ctx.Done()
			apiStopped = true
			return nil
		}}
		metrics := Component{Name: "metrics", Run: func(context.Context) error {
			return failure
		}}

		err := Run(context.Background(), discardLogger{}, api, metrics)

		require.Error(t, err)
		assert.ErrorIs(t, err, failure)
		assert.ErrorContains(t, err, "metrics: port in use")
		assert.True(t, apiStopped)
	})

	t.Run("stops the other components when one returns early without an error", func(t *testing.T) {
		apiStopped := false
		api := Component{Name: "api", Run: func(ctx context.Context) error {
			<-ctx.Done()
			apiStopped = true
			return nil
		}}
		oneShot := Component{Name: "one-shot", Run: func(context.Context) error {
			return nil
		}}

		err := Run(context.Background(), discardLogger{}, api, oneShot)

		assert.NoError(t, err)
		assert.True(t, apiStopped)
	})

	t.Run("treats context.Canceled as a clean stop", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		worker := Component{Name: "worker", Run: func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}}

		err := Run(ctx, discardLogger{}, worker)

		assert.NoError(t, err)
	})

	t.Run("returns every failure", func(t *testing.T) {
		first := errors.New("first")
		second := errors.New("second")

		a := Component{Name: "a", Run: func(context.Context) error {
			return first
		}}
		b := Component{Name: "b", Run: func(ctx context.Context) error {
			<-ctx.Done()
			return second
		}}

		err := Run(context.Background(), discardLogger{}, a, b)

		assert.ErrorIs(t, err, first)
		assert.ErrorIs(t, err, second)
	})
}
