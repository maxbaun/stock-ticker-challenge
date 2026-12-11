package cache

import (
	"time"

	"stock-ticker-challenge/internal/stockticker"
)

type Entry struct {
	DailyCloses []stockticker.DailyClose
	StoredAt    time.Time
}

type Store interface {
	Get(symbol stockticker.Symbol) (Entry, bool)
	Set(symbol stockticker.Symbol, entry Entry)
}
