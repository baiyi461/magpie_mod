package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/agent"
)

// Every built-in agent's website (with magpie's referral params) and
// description is returned both by /api/state (installed) and by
// /api/agents/install (uninstalled CLIs in agents and uninstalled desktop/IDE
// apps in catalog), and every built-in description is translated in all five
// non-English languages in i18n.js.
func TestAgentsStateAndInstallIncludeAboutAndCatalog(t *testing.T) {
	home := sandboxHome(t)
	// Install Codex on disk so it appears in /api/state, leaving others in
	// /api/agents/install (agents + catalog).
	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte("model = \"gpt-5\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := webPageHandler(t, webHost{}, nil)

	codexIn := func(method, path string) *agentJSON {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		var st stateJSON
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		for i := range st.Agents {
			if st.Agents[i].ID == "codex" {
				return &st.Agents[i]
			}
		}
		return nil
	}
	if codexIn("GET", "/api/state") != nil {
		t.Fatal("Codex appeared before the user scanned for agents")
	}
	if codexIn("POST", "/api/agents/rescan") == nil {
		t.Fatal("Codex missing from rescan response")
	}
	foundCodex := codexIn("GET", "/api/state")
	if foundCodex == nil {
		t.Fatal("Codex missing from state after rescan")
	}
	if !strings.Contains(foundCodex.Website, "openai.com/codex") || !strings.Contains(foundCodex.Website, "utm_source=magpie") || !strings.Contains(foundCodex.Website, "utm_medium=app") || !strings.Contains(foundCodex.Website, "utm_campaign=agents") {
		t.Errorf("codex website = %q, want openai.com/codex with utm params", foundCodex.Website)
	}
	if foundCodex.Description == "" {
		t.Errorf("codex description is empty")
	}

	// 2. /api/agents/install returns website + description on both agents and catalog
	inRec := httptest.NewRecorder()
	h.ServeHTTP(inRec, httptest.NewRequest("GET", "/api/agents/install", nil))
	if inRec.Code != http.StatusOK {
		t.Fatalf("/api/agents/install: %d %s", inRec.Code, inRec.Body)
	}
	var inst agent.InstallSet
	if err := json.Unmarshal(inRec.Body.Bytes(), &inst); err != nil {
		t.Fatal(err)
	}
	if len(inst.Agents) == 0 {
		t.Fatalf("expected uninstalled CLI agents in /api/agents/install")
	}
	if len(inst.Catalog) == 0 {
		t.Fatalf("expected uninstalled non-CLI agents in /api/agents/install catalog")
	}
	seenInstall := map[string]bool{}
	for _, a := range inst.Agents {
		seenInstall[a.ID] = true
		if !strings.Contains(a.Website, "utm_source=magpie") || a.Description == "" {
			t.Errorf("install agent %s missing website/description: %+v", a.ID, a)
		}
	}
	seenCatalog := map[string]bool{}
	for _, c := range inst.Catalog {
		if c.ID == "codex" {
			t.Errorf("installed agent codex should not appear in catalog")
		}
		if seenInstall[c.ID] {
			t.Errorf("agent %s appears in both install agents and catalog", c.ID)
		}
		seenCatalog[c.ID] = true
		if !strings.Contains(c.Website, "utm_source=magpie") || c.Description == "" {
			t.Errorf("catalog agent %s missing website/description: %+v", c.ID, c)
		}
	}
	for _, want := range []string{"zed", "alma", "claude-desktop"} {
		if !seenCatalog[want] && !seenInstall[want] {
			t.Errorf("expected %q in uninstalled agents or catalog", want)
		}
	}
}

func TestEveryBuiltinAgentDescriptionTranslatedInAllLanguages(t *testing.T) {
	sandboxHome(t)
	words, err := os.ReadFile("assets/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	text := string(words)
	seen := map[string]bool{}
	for _, a := range agent.All() {
		if a.WSL != "" || a.Plugin != "" || strings.Contains(a.ID, "#") {
			continue
		}
		desc := a.About().Description
		if desc == "" {
			t.Errorf("agent %s has empty description", a.ID)
			continue
		}
		if seen[desc] {
			continue
		}
		seen[desc] = true
		raw, _ := json.Marshal(desc)
		needle := string(raw) + ":"
		if n := strings.Count(text, needle); n != 5 {
			t.Errorf("agent %s description %q appears %d times in i18n.js, want 5 (zh, zh-TW, ja, de, ko)", a.ID, desc, n)
		}
	}
	if len(seen) < 90 {
		t.Fatalf("expected >=90 distinct built-in agent descriptions, checked %d", len(seen))
	}
}
