package gui

import (
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

// The tray's Restart to Update opens the window on what changed only on
// Before updating, for an update downloaded; After updating and Off
// restart, as does a second click while a restart waits for the gateway
// and a restart that failed.
func TestTrayAsksFirst(t *testing.T) {
	ready := updateJSON{State: "ready", Latest: "0.1.605"}
	for _, c := range []struct {
		name    string
		u       updateJSON
		waiting bool
		when    string
		want    bool
	}{
		{"before, ready", ready, false, settings.WhatsNewBefore, true},
		{"after, ready", ready, false, settings.WhatsNewAfter, false},
		{"off, ready", ready, false, settings.WhatsNewOff, false},
		{"before, waiting for the gateway", ready, true, settings.WhatsNewBefore, false},
		{"before, restart failed", updateJSON{State: "ready", Latest: "0.1.605", Error: "swap failed"}, false, settings.WhatsNewBefore, false},
		{"before, nothing downloaded", updateJSON{State: "latest"}, false, settings.WhatsNewBefore, false},
	} {
		if got := trayAsksFirst(c.u, c.waiting, c.when); got != c.want {
			t.Errorf("%s: trayAsksFirst = %v, want %v", c.name, got, c.want)
		}
	}
	// nothing chosen reads as Before updating
	if got := trayAsksFirst(ready, false, settings.Settings{}.WhatsNewWhen()); !got {
		t.Error("with nothing chosen the tray restarted without asking")
	}
}
