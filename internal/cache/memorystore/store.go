package memorystore

import (
	"sync"

	"stock-ticker-challenge/internal/cache"
	"stock-ticker-challenge/internal/stockticker"
)

type Store struct {
	mutex   sync.Mutex
	entries map[stockticker.Symbol]cache.Entry
}

func New() *Store {
	return &Store{entries: make(map[stockticker.Symbol]cache.Entry)}
}

func (store *Store) Get(symbol stockticker.Symbol) (cache.Entry, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	entry, found := store.entries[symbol]

	return entry, found
}

func (store *Store) Set(symbol stockticker.Symbol, entry cache.Entry) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.entries[symbol] = entry
}
