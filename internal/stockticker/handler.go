package stockticker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

type Logger interface {
	DebugContext(ctx context.Context, msg string, args ...any)
	WarnContext(ctx context.Context, msg string, args ...any)
	ErrorContext(ctx context.Context, msg string, args ...any)
}

type HandlerMetrics interface {
	PriceServed(symbol string, age time.Duration)
}

type HandlerConfig struct {
	Days           NumberOfDays
	Logger         Logger
	Metrics        HandlerMetrics
	ResponseMaxAge time.Duration
	Service        *Service
	Symbol         Symbol
}

type handler struct {
	config HandlerConfig
}

type summariesResponse struct {
	Results []summaryResponse `json:"results"`
}

type summaryResponse struct {
	Symbol              string               `json:"symbol"`
	AsOf                string               `json:"as_of"`
	NumberOfDays        int                  `json:"number_of_days"`
	AverageClosingPrice float64              `json:"average_closing_price"`
	DailyCloses         []dailyCloseResponse `json:"daily_closes"`
}

type dailyCloseResponse struct {
	Date         string  `json:"date"`
	ClosingPrice float64 `json:"closing_price"`
}

func NewHandler(config HandlerConfig) http.Handler {
	return &handler{config: config}
}

func (handler *handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()

	summary, err := handler.config.Service.Summary(ctx, handler.config.Symbol, handler.config.Days)
	switch {
	case errors.Is(err, ErrSymbolNotFound):
		handler.config.Logger.DebugContext(ctx, "symbol not found", "symbol", handler.config.Symbol.String())
		writeError(response, http.StatusNotFound, "the symbol does not exist")
		return
	case err != nil:
		handler.config.Logger.ErrorContext(ctx, "stock prices not available", "symbol", handler.config.Symbol.String(), "error", err)
		writeError(response, http.StatusServiceUnavailable, "the stock prices are not available")
		return
	}

	handler.config.Metrics.PriceServed(summary.Symbol.String(), time.Since(summary.AsOf))

	response.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", int(handler.config.ResponseMaxAge.Seconds())))
	response.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(response).Encode(summariesResponse{Results: []summaryResponse{toSummaryResponse(summary)}}); err != nil {
		handler.config.Logger.DebugContext(ctx, "response write failed", "error", err)
	}
}

func writeError(response http.ResponseWriter, status int, message string) {
	response.Header().Set("Cache-Control", "no-store")
	http.Error(response, message, status)
}

func toSummaryResponse(summary Summary) summaryResponse {
	dailyCloses := make([]dailyCloseResponse, 0, len(summary.DailyCloses))
	for _, dailyClose := range summary.DailyCloses {
		dailyCloses = append(dailyCloses, dailyCloseResponse{
			Date:         dailyClose.Date.Format(time.DateOnly),
			ClosingPrice: dailyClose.ClosingPrice,
		})
	}

	return summaryResponse{
		Symbol:              summary.Symbol.String(),
		AsOf:                summary.AsOf.Format(time.DateOnly),
		NumberOfDays:        len(dailyCloses),
		AverageClosingPrice: summary.AverageClosingPrice,
		DailyCloses:         dailyCloses,
	}
}
