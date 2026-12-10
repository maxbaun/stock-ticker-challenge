package alphavantage

import (
	"context"

	"stock-ticker-challenge/internal/stockticker"
)

type DailyClosesCache interface {
	Get(ctx context.Context, key string) ([]stockticker.DailyClose, error)
	Refresh(ctx context.Context, key string) error
}

type CachedClient struct {
	cache DailyClosesCache
}

func NewCachedClient(cache DailyClosesCache) *CachedClient {
	return &CachedClient{cache: cache}
}

func (cached *CachedClient) DailyCloses(ctx context.Context, symbol stockticker.Symbol) ([]stockticker.DailyClose, error) {
	return cached.cache.Get(ctx, symbol.String())
}

func (cached *CachedClient) Refresh(ctx context.Context, symbol stockticker.Symbol) error {
	return cached.cache.Refresh(ctx, symbol.String())
}

func LoadDailyCloses(client *Client) func(ctx context.Context, key string) ([]stockticker.DailyClose, error) {
	return func(ctx context.Context, key string) ([]stockticker.DailyClose, error) {
		symbol, err := stockticker.ParseSymbol(key)
		if err != nil {
			return nil, err
		}

		return client.DailyCloses(ctx, symbol)
	}
}
