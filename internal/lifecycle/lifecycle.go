package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

type Logger interface {
	Info(msg string, args ...any)
	Error(msg string, args ...any)
}

type Component struct {
	Name string
	Run  func(ctx context.Context) error
}

func Run(ctx context.Context, logger Logger, components ...Component) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	errs := make([]error, len(components))

	var wg sync.WaitGroup
	for i, component := range components {
		wg.Go(func() {
			defer cancel()

			logger.Info("component started", "component", component.Name)

			err := component.Run(ctx)
			if err != nil && !errors.Is(err, context.Canceled) {
				logger.Error("component failed", "component", component.Name, "error", err)
				errs[i] = fmt.Errorf("%s: %w", component.Name, err)
				return
			}

			logger.Info("component stopped", "component", component.Name)
		})
	}
	wg.Wait()

	return errors.Join(errs...)
}
