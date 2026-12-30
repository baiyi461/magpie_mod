package provider

import (
	"os"
	"path/filepath"
	"testing"
)

func resetPartnerCache(t *testing.T) {
	t.Helper()
	partnerMu.Lock()
	partnerState = nil
	partnerGen.Add(1)
	partnerMu.Unlock()
}

func TestLegacyPartnerPresetFromCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("MAGPIE_PARTNERS", "https://unused.example")
	resetPartnerCache(t)
	t.Cleanup(func() { resetPartnerCache(t) })
	path := partnerCacheFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	cache := `{"seen":{"legacy":{"id":"legacy","name":"Legacy","chat":"https://relay.example/v1","sponsored":true},"notes":{"id":"notes","name":"Notes","plugin":"notes-plugin"}}}`
	if err := os.WriteFile(path, []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := FromPreset("legacy")
	if err != nil || p.Chat != "https://relay.example/v1" {
		t.Fatalf("legacy preset = %q, %v", p.Chat, err)
	}
	if p := Preset("notes"); p != nil {
		t.Fatalf("plugin promotion survived as a provider preset: %+v", p)
	}
	for _, p := range Presets() {
		if p.ID == "legacy" {
			t.Fatal("legacy preset appeared in the catalog")
		}
	}
}
