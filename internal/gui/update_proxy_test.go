package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

func TestApplicationUpdateRoutesAreNotServed(t *testing.T) {
	sandboxHome(t)
	mux := Handler(nil, nil)
	for _, req := range []struct{ method, path string }{
		{"GET", "/api/update?fresh=1"},
		{"GET", "/api/update/notes"},
		{"POST", "/api/update/check"},
		{"POST", "/api/update/install"},
		{"GET", "/api/whatsnew?all=1"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(req.method, req.path, strings.NewReader(`{}`)))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: got %d, want 404", req.method, req.path, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/restart", nil))
	var run struct{ Run string }
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil || rec.Code != http.StatusOK || run.Run != strconv.FormatInt(runStarted, 10) || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("restart state: %d %q %v", rec.Code, rec.Body.String(), err)
	}
}

func TestSettingsProxyDoesNotRecheckReleases(t *testing.T) {
	sandboxHome(t)
	if err := settings.Save(settings.Settings{Proxy: "direct"}); err != nil {
		t.Fatal(err)
	}
	old := updates
	updates = &updater{state: "error"}
	t.Cleanup(func() { updates = old })
	rec := httptest.NewRecorder()
	Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"proxy":"http://127.0.0.1:1"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("settings save: %d %s", rec.Code, rec.Body)
	}
	if got := updates.json().State; got != "error" {
		t.Fatalf("settings save changed the inactive updater to %q", got)
	}
}
