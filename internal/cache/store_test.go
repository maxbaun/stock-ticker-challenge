package cache

import "stock-ticker-challenge/internal/cache/memorystore"

var _ Store[string] = (*memorystore.Store[string])(nil)
