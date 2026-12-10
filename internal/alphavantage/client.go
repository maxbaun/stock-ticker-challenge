package alphavantage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"stock-ticker-challenge/internal/stockticker"
)

const (
	MAXIMUM_DAILY_DAYS     = 100
	MAXIMUM_RESPONSE_BYTES = 1 << 20
	UPSTREAM_NAME          = "alpha-vantage"
)

var ErrRequestRejected = errors.New("Alpha Vantage rejected the request")

type Metrics interface {
	ResponseSucceeded(upstream string)
	ResponseRejected(upstream string)
	SymbolNotFound(upstream string)
	ResponseNotValid(upstream string)
}

type Client struct {
	httpClient *http.Client
	baseURL    string
	apiKey     string
	metrics    Metrics
}

type dailyTimeSeriesResponse struct {
	Information  string `json:"Information"`
	Note         string `json:"Note"`
	ErrorMessage string `json:"Error Message"`
	TimeSeries   map[string]struct {
		Close string `json:"4. close"`
	} `json:"Time Series (Daily)"`
}

func NewClient(httpClient *http.Client, baseURL string, apiKey string, metrics Metrics) *Client {
	return &Client{httpClient: httpClient, baseURL: baseURL, apiKey: apiKey, metrics: metrics}
}

func (client *Client) DailyCloses(ctx context.Context, symbol stockticker.Symbol) ([]stockticker.DailyClose, error) {
	query := url.Values{
		"apikey":     {client.apiKey},
		"function":   {"TIME_SERIES_DAILY"},
		"outputsize": {"compact"},
		"symbol":     {symbol.String()},
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+"/query?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	response, err := client.httpClient.Do(request)
	if err != nil {
		if urlError, ok := errors.AsType[*url.Error](err); ok {
			err = urlError.Err
		}

		return nil, fmt.Errorf("send request to Alpha Vantage: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Alpha Vantage returned status %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, MAXIMUM_RESPONSE_BYTES+1))
	if err != nil {
		return nil, fmt.Errorf("read the Alpha Vantage response: %w", err)
	}

	closes, err := dailyClosesFromBody(body)
	client.countResponse(err)

	return closes, err
}

func (client *Client) countResponse(err error) {
	switch {
	case err == nil:
		client.metrics.ResponseSucceeded(UPSTREAM_NAME)
	case errors.Is(err, ErrRequestRejected):
		client.metrics.ResponseRejected(UPSTREAM_NAME)
	case errors.Is(err, stockticker.ErrSymbolNotFound):
		client.metrics.SymbolNotFound(UPSTREAM_NAME)
	default:
		client.metrics.ResponseNotValid(UPSTREAM_NAME)
	}
}

func dailyClosesFromBody(body []byte) ([]stockticker.DailyClose, error) {
	if len(body) > MAXIMUM_RESPONSE_BYTES {
		return nil, fmt.Errorf("the Alpha Vantage response is more than %d bytes", MAXIMUM_RESPONSE_BYTES)
	}

	var decoded dailyTimeSeriesResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("decode the Alpha Vantage response: %w", err)
	}

	return dailyClosesFrom(decoded)
}

func dailyClosesFrom(decoded dailyTimeSeriesResponse) ([]stockticker.DailyClose, error) {
	switch {
	case decoded.Information != "", decoded.Note != "":
		return nil, ErrRequestRejected
	case decoded.ErrorMessage != "", len(decoded.TimeSeries) == 0:
		return nil, stockticker.ErrSymbolNotFound
	}

	closes := make([]stockticker.DailyClose, 0, len(decoded.TimeSeries))
	for day, prices := range decoded.TimeSeries {
		date, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return nil, fmt.Errorf("decode the Alpha Vantage response: date %q: %w", day, err)
		}

		closingPrice, err := strconv.ParseFloat(prices.Close, 64)
		if err != nil {
			return nil, fmt.Errorf("decode the Alpha Vantage response: close of %s: %w", day, err)
		}

		closes = append(closes, stockticker.DailyClose{Date: date, ClosingPrice: closingPrice})
	}

	return closes, nil
}
