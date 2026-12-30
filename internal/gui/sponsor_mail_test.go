package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The URL opener accepts web links and refuses mailto links.
func TestOpenRefusesMailto(t *testing.T) {
	sandboxHome(t)
	win := &importWindows{}
	mux := http.NewServeMux()
	providerRoutes(mux, win)
	for _, link := range []string{"https://example.com", "mailto:someone@example.com?subject=Sponsoring%20magpie"} {
		win.opened = ""
		body, _ := json.Marshal(map[string]string{"url": link})
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/open", strings.NewReader(string(body))))
		if got, want := win.opened == link, strings.HasPrefix(link, "https://"); got != want {
			t.Errorf("%s: opened %q", link, win.opened)
		}
	}
}
