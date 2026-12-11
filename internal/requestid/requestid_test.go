package requestid

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNew(t *testing.T) {
	t.Run("returns 16 hexadecimal characters", func(t *testing.T) {
		id := New()

		assert.Regexp(t, `^[0-9a-f]{16}$`, id)
	})

	t.Run("returns a different identifier on each call", func(t *testing.T) {
		assert.NotEqual(t, New(), New())
	})
}

func TestIsValid(t *testing.T) {
	t.Run("returns true for letters, digits, dots, hyphens and underscores", func(t *testing.T) {
		assert.True(t, IsValid("Abc-123_x.y"))
	})

	t.Run("returns true for 64 characters", func(t *testing.T) {
		assert.True(t, IsValid(strings.Repeat("a", 64)))
	})

	t.Run("returns false for an empty identifier", func(t *testing.T) {
		assert.False(t, IsValid(""))
	})

	t.Run("returns false for more than 64 characters", func(t *testing.T) {
		assert.False(t, IsValid(strings.Repeat("a", 65)))
	})

	t.Run("returns false for a space or a line break", func(t *testing.T) {
		assert.False(t, IsValid("abc def"))
		assert.False(t, IsValid("abc\nERROR: false line"))
	})
}

func TestFromContext(t *testing.T) {
	t.Run("returns the identifier that WithID put in the context", func(t *testing.T) {
		ctx := WithID(context.Background(), "abc123")

		assert.Equal(t, "abc123", FromContext(ctx))
	})

	t.Run("returns an empty string when the context has no identifier", func(t *testing.T) {
		assert.Equal(t, "", FromContext(context.Background()))
	})
}

func TestLogAttributes(t *testing.T) {
	t.Run("returns the request_id attribute for the identifier in the context", func(t *testing.T) {
		ctx := WithID(context.Background(), "abc123")

		attributes := LogAttributes(ctx)

		assert.Equal(t, []slog.Attr{slog.String("request_id", "abc123")}, attributes)
	})

	t.Run("returns nil when the context has no identifier", func(t *testing.T) {
		attributes := LogAttributes(context.Background())

		assert.Nil(t, attributes)
	})
}

func TestHandler(t *testing.T) {
	t.Run("puts a new identifier in the context and the response header when the request has none", func(t *testing.T) {
		var contextID string
		handler := Handler(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
			contextID = FromContext(request.Context())
		}))
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

		assert.Regexp(t, `^[0-9a-f]{16}$`, contextID)
		assert.Equal(t, contextID, response.Header().Get("X-Request-ID"))
	})

	t.Run("uses a valid identifier from the request header", func(t *testing.T) {
		var contextID string
		handler := Handler(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
			contextID = FromContext(request.Context())
		}))
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("X-Request-ID", "from-proxy-1")
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		assert.Equal(t, "from-proxy-1", contextID)
		assert.Equal(t, "from-proxy-1", response.Header().Get("X-Request-ID"))
	})

	t.Run("makes a new identifier when the request header is not valid", func(t *testing.T) {
		var contextID string
		handler := Handler(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
			contextID = FromContext(request.Context())
		}))
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("X-Request-ID", "bad id with spaces")
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		assert.Regexp(t, `^[0-9a-f]{16}$`, contextID)
		assert.Equal(t, contextID, response.Header().Get("X-Request-ID"))
	})
}
