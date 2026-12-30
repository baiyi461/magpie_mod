package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

func TestLocalProviderImportRequiresOpeningThePicker(t *testing.T) {
	home := sandboxHome(t)
	codex := filepath.Join(home, ".codex")
	t.Setenv("CODEX_HOME", codex)
	if err := os.MkdirAll(codex, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codex, "config.toml"), []byte(`model_provider = "relay"
[model_providers.relay]
name = "Relay"
base_url = "https://relay.example/v1"
wire_api = "responses"
`), 0o600); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	importAppsRoutes(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/importapps/discovery", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("automatic discovery = %d, want 404", w.Code)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/importapps", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "https://relay.example/v1") {
		t.Fatalf("manual import = %d %s", w.Code, w.Body)
	}
}

func TestOpenCodeWaitsForThePicker(t *testing.T) {
	home := sandboxHome(t)
	data := filepath.Join(home, "data")
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	auth := filepath.Join(data, "opencode", "auth.json")
	body := "{\n  \"opencode-go\": {\n    \"type\": \"api\",\n    \"key\": \"secret-go\"\n  }\n}"
	if err := os.MkdirAll(filepath.Dir(auth), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auth, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	importAppsRoutes(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/importapps/discovery", nil))
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("discovery read OpenCode: %s", w.Body)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/importapps", nil))
	if strings.Contains(w.Body.String(), "secret-go") {
		t.Fatal("the picker was sent OpenCode's key")
	}
	var sources []provider.AppSource
	if err := json.Unmarshal(w.Body.Bytes(), &sources); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range sources {
		for _, it := range s.Items {
			found = found || s.ID == "opencode" && it.Ref == "opencode-go" && it.Skip == "" && it.Provider.Preset == "opencode-go"
		}
	}
	if !found {
		t.Fatalf("the picker has no OpenCode Go: %s", w.Body)
	}
}
