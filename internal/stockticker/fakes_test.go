package stockticker

import "context"

type fakePriceReader struct {
	closes  []DailyClose
	err     error
	symbols []Symbol
}

func (reader *fakePriceReader) DailyCloses(_ context.Context, symbol Symbol) ([]DailyClose, error) {
	reader.symbols = append(reader.symbols, symbol)

	return reader.closes, reader.err
}
