package stockticker

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

var ErrSymbolNotFound = errors.New("the symbol does not exist")

type PriceReader interface {
	DailyCloses(ctx context.Context, symbol Symbol) ([]DailyClose, error)
}

type Summary struct {
	Symbol              Symbol
	AsOf                time.Time
	DailyCloses         []DailyClose
	AverageClosingPrice float64
}

type Service struct {
	reader PriceReader
}

func NewService(reader PriceReader) *Service {
	return &Service{reader: reader}
}

func (service *Service) Summary(ctx context.Context, symbol Symbol, days NumberOfDays) (Summary, error) {
	closes, err := service.reader.DailyCloses(ctx, symbol)
	if err != nil {
		return Summary{}, fmt.Errorf("read daily closes of %s: %w", symbol, err)
	}

	newestFirst := slices.Clone(closes)
	slices.SortFunc(newestFirst, func(first, second DailyClose) int {
		return second.Date.Compare(first.Date)
	})

	lastDays := newestFirst[:min(days.Int(), len(newestFirst))]
	if len(lastDays) == 0 {
		return Summary{}, ErrSymbolNotFound
	}

	return Summary{
		Symbol:              symbol,
		AsOf:                lastDays[0].Date,
		DailyCloses:         lastDays,
		AverageClosingPrice: averageClosingPrice(lastDays),
	}, nil
}

func averageClosingPrice(closes []DailyClose) float64 {
	var sum float64
	for _, dailyClose := range closes {
		sum += dailyClose.ClosingPrice
	}

	return math.Round(sum/float64(len(closes))*10000) / 10000
}
