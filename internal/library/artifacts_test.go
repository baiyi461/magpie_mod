package library

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

func TestRetiredArtifactsWithdrawsManagedConfig(t *testing.T) {
	h := sandbox(t)
	thisMagpie(t, filepath.Join(h, "bin", "magpie"))
	const name = "magpie-artifacts"
	const userRule = "Read(/private/*)"
	settingsFile := filepath.Join(h, ".claude", "settings.json")
	write(t, settingsFile, `{"permissions":{"deny":["Read(/private/*)","Artifact"]}}`)
	page := filepath.Join(settings.Dir(), "artifacts", "saved", "v1", "index.html")
	write(t, page, "<p>saved page</p>")

	s := Server{Name: name, Transport: "stdio", Command: "magpie", Args: []string{"mcp", "artifacts"}, Agents: []string{"claude", "codex"}}
	ok(t)(SaveServer("", s))
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	l.applied("claude").ToolRules = []string{"Artifact"}
	if err := l.save(); err != nil {
		t.Fatal(err)
	}
	for _, id := range s.Agents {
		entries, err := targetByID(id).MCP.entries()
		if err != nil || entries[name] == nil {
			t.Fatalf("legacy %s entry missing: %v, %v", id, entries, err)
		}
	}

	for range 2 {
		ok(t)(Sync())
	}
	l, err = load()
	if err != nil || l.server(name) != nil {
		t.Fatalf("legacy Library entry stayed: %v", err)
	}
	for _, id := range s.Agents {
		entries, err := targetByID(id).MCP.entries()
		if err != nil || entries[name] != nil {
			t.Errorf("legacy %s entry stayed: %v, %v", id, entries, err)
		}
	}
	if deny, _ := claudeDeny(t, settingsFile); !slices.Equal(deny, []string{userRule}) {
		t.Errorf("deny = %v, want only the user's rule", deny)
	}
	if got := read(t, page); got != "<p>saved page</p>" {
		t.Errorf("saved page changed: %q", got)
	}
}

func TestRetiredArtifactsKeepsCustomServerAndRule(t *testing.T) {
	h := sandbox(t)
	const name = "magpie-artifacts"
	settingsFile := filepath.Join(h, ".claude", "settings.json")
	write(t, settingsFile, `{"permissions":{"deny":["Artifact"]}}`)
	s := Server{Name: name, Transport: "http", URL: "https://example.com/mcp", Agents: []string{"claude"}}
	ok(t)(SaveServer("", s))
	ok(t)(Sync())
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if got := l.server(name); got == nil || got.URL != s.URL {
		t.Errorf("custom server changed: %+v", got)
	}
	if deny, _ := claudeDeny(t, settingsFile); !slices.Equal(deny, []string{"Artifact"}) {
		t.Errorf("user's deny changed: %v", deny)
	}
}
