package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestAlternateLocalDashboardOnlyAllowsItsOwnOrigin(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewLocalPreviewRouter(logger, &postgres.DB{}, 13000)
	for _, spec := range []struct {
		origin string
		want   string
	}{
		{"http://127.0.0.1:13000", "http://127.0.0.1:13000"},
		{"http://localhost:3000", ""},
		{"http://127.0.0.1:3000", ""},
		{"http://127.0.0.1:13001", ""},
		{"https://127.0.0.1:13000", ""},
		{"http://example.test:13000", ""},
		{"null", ""},
	} {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/tracker", nil)
		req.Header.Set("Origin", spec.origin)
		req.Header.Set("Access-Control-Request-Headers", "authorization")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != spec.want ||
			w.Code != http.StatusNoContent || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: allowed %q (wanted %q), status %d, headers %v", spec.origin, got, spec.want, w.Code, w.Header())
		}
	}
}
