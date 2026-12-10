package sharedcall

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
)

type Group[K comparable, V any] struct {
	mutex sync.Mutex
	calls map[K]*call[V]
}

type call[V any] struct {
	done  chan struct{}
	value V
	err   error
}

type PanicError struct {
	Value any
	Stack []byte
}

func (err *PanicError) Error() string {
	return fmt.Sprintf("call panicked: %v", err.Value)
}

func (group *Group[K, V]) Do(ctx context.Context, key K, fn func(ctx context.Context) (V, error)) (V, error) {
	inProgress := group.findOrRun(ctx, key, fn)

	select {
	case <-ctx.Done():
		var noValue V
		return noValue, ctx.Err()
	case <-inProgress.done:
		return inProgress.value, inProgress.err
	}
}

func (group *Group[K, V]) findOrRun(ctx context.Context, key K, fn func(ctx context.Context) (V, error)) *call[V] {
	group.mutex.Lock()
	defer group.mutex.Unlock()

	if existing, found := group.calls[key]; found {
		return existing
	}

	if group.calls == nil {
		group.calls = make(map[K]*call[V])
	}

	inProgress := &call[V]{done: make(chan struct{})}
	group.calls[key] = inProgress

	go group.run(context.WithoutCancel(ctx), key, inProgress, fn)

	return inProgress
}

func (group *Group[K, V]) run(detachedContext context.Context, key K, inProgress *call[V], fn func(ctx context.Context) (V, error)) {
	defer close(inProgress.done)

	inProgress.value, inProgress.err = callRecoveringPanic(detachedContext, fn)

	group.mutex.Lock()
	delete(group.calls, key)
	group.mutex.Unlock()
}

func callRecoveringPanic[V any](ctx context.Context, fn func(ctx context.Context) (V, error)) (value V, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &PanicError{Value: recovered, Stack: debug.Stack()}
		}
	}()

	return fn(ctx)
}
