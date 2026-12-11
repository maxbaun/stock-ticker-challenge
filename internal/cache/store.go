package cache

import (
	"context"
	"time"
)

type Store[V any] interface {
	Get(ctx context.Context, key string) (value V, found bool, err error)
	Set(ctx context.Context, key string, value V, timeToLive time.Duration) error
}
