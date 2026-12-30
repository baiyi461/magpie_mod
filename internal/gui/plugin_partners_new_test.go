package gui

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPromotionRoutesRemoved(t *testing.T) {
	sandboxHome(t)
	mux := http.NewServeMux()
	providerRoutes(mux, &importWindows{})
	for _, path := range []string{"/api/page", "/api/partner"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", path, w.Code)
		}
	}
}
