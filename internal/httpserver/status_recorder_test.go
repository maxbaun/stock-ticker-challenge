package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatusRecorder_WriteHeader(t *testing.T) {
	t.Run("records the status and sends it to the wrapped writer", func(t *testing.T) {
		response := httptest.NewRecorder()
		recorder := &statusRecorder{ResponseWriter: response, status: http.StatusOK}

		recorder.WriteHeader(http.StatusNotFound)

		assert.Equal(t, http.StatusNotFound, recorder.status)
		assert.Equal(t, http.StatusNotFound, response.Code)
	})

	t.Run("keeps the first status when the status is written again", func(t *testing.T) {
		recorder := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}

		recorder.WriteHeader(http.StatusNotFound)
		recorder.WriteHeader(http.StatusInternalServerError)

		assert.Equal(t, http.StatusNotFound, recorder.status)
	})

	t.Run("does not record an informational status", func(t *testing.T) {
		recorder := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}

		recorder.WriteHeader(http.StatusEarlyHints)

		assert.Equal(t, http.StatusOK, recorder.status)
		assert.False(t, recorder.statusSent)
	})

	t.Run("records the final status after an informational status", func(t *testing.T) {
		recorder := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}

		recorder.WriteHeader(http.StatusEarlyHints)
		recorder.WriteHeader(http.StatusAccepted)

		assert.Equal(t, http.StatusAccepted, recorder.status)
	})

	t.Run("keeps 200 when the status is written after the body", func(t *testing.T) {
		recorder := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}

		_, err := recorder.Write([]byte("orders"))
		require.NoError(t, err)
		recorder.WriteHeader(http.StatusInternalServerError)

		assert.Equal(t, http.StatusOK, recorder.status)
	})
}

func TestStatusRecorder_Write(t *testing.T) {
	t.Run("writes the body to the wrapped writer and returns the number of bytes", func(t *testing.T) {
		response := httptest.NewRecorder()
		recorder := &statusRecorder{ResponseWriter: response, status: http.StatusOK}

		written, err := recorder.Write([]byte("orders"))

		require.NoError(t, err)
		assert.Equal(t, 6, written)
		assert.Equal(t, "orders", response.Body.String())
	})

	t.Run("marks the status as sent", func(t *testing.T) {
		recorder := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}

		_, err := recorder.Write([]byte("orders"))

		require.NoError(t, err)
		assert.True(t, recorder.statusSent)
	})
}

func TestStatusRecorder_Unwrap(t *testing.T) {
	t.Run("returns the wrapped writer", func(t *testing.T) {
		response := httptest.NewRecorder()
		recorder := &statusRecorder{ResponseWriter: response, status: http.StatusOK}

		assert.Same(t, response, recorder.Unwrap())
	})
}
