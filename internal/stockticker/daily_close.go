package stockticker

import "time"

type DailyClose struct {
	Date         time.Time
	ClosingPrice float64
}
