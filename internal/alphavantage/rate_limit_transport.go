package alphavantage

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

const RATE_LIMIT_TEXT = "rate limit"

type rateLimitTransport struct {
	next http.RoundTripper
}

func NewRateLimitTransport(next http.RoundTripper) http.RoundTripper {
	return rateLimitTransport{next: next}
}

func (transport rateLimitTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := transport.next.RoundTrip(request)
	if err != nil || response.StatusCode != http.StatusOK {
		return response, err
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, MAXIMUM_RESPONSE_BYTES+1))
	response.Body.Close()
	if err != nil {
		return nil, err
	}

	response.Body = io.NopCloser(bytes.NewReader(body))
	response.ContentLength = int64(len(body))

	if isRateLimitBody(body) {
		response.StatusCode = http.StatusTooManyRequests
		response.Status = "429 Too Many Requests"
	}

	return response, nil
}

func isRateLimitBody(body []byte) bool {
	var decoded dailyTimeSeriesResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return false
	}

	return isRateLimit(decoded)
}

func isRateLimit(decoded dailyTimeSeriesResponse) bool {
	return decoded.Note != "" || strings.Contains(strings.ToLower(decoded.Information), RATE_LIMIT_TEXT)
}
