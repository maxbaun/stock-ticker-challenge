package requestid

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"
)

const (
	Header = "X-Request-ID"
	Key    = contextKey("request_id")
)

var validPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type contextKey string

func New() string {
	random := make([]byte, 8)
	_, _ = rand.Read(random)

	return hex.EncodeToString(random)
}

func IsValid(id string) bool {
	return validPattern.MatchString(id)
}

func WithID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, Key, id)
}

func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(Key).(string)
	return id
}

func Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		id := request.Header.Get(Header)
		if !IsValid(id) {
			id = New()
		}

		response.Header().Set(Header, id)
		next.ServeHTTP(response, request.WithContext(WithID(request.Context(), id)))
	})
}

func LogAttributes(ctx context.Context) []slog.Attr {
	id := FromContext(ctx)
	if id == "" {
		return nil
	}

	return []slog.Attr{slog.String("request_id", id)}
}
