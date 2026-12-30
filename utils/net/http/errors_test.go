package httputils_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap/zaptest"

	httputils "github.com/foomo/keel/utils/net/http"
)

func TestServerError(t *testing.T) {
	t.Parallel()

	t.Run("hides the error from the client", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)

		httputils.ServerError(zaptest.NewLogger(t), w, r, http.StatusBadGateway, nil, errors.New("secret"))

		assert.Equal(t, http.StatusBadGateway, w.Code)
		assert.Equal(t, "Bad Gateway\n", w.Body.String())
	})

	t.Run("without logger", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)

		httputils.ServerError(nil, w, r, http.StatusNotFound, errors.New("secret"))

		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("nil errors leave the response to the caller", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)

		httputils.ServerError(zaptest.NewLogger(t), w, r, http.StatusInternalServerError)
		httputils.ServerError(zaptest.NewLogger(t), w, r, http.StatusInternalServerError, nil, nil)
		w.WriteHeader(http.StatusAccepted)

		assert.Equal(t, http.StatusAccepted, w.Code)
		assert.Empty(t, w.Header())
		assert.Empty(t, w.Body.String())
	})
}
