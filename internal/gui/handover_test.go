package gui

import "testing"

func TestHandsOverOnlyWhereItCan(t *testing.T) {
	if handoverHost.Load() || served.Load() != nil {
		t.Skip("another test's gateway")
	}
	if handsOver() {
		t.Fatal("hands over outside the app")
	}
	oldExe := startExe
	t.Cleanup(func() { startExe = oldExe; handoverHost.Store(false) })
	startExe = "/apps/magpie"
	handoverHost.Store(true)
	if handsOver() {
		t.Fatal("hands over a gateway this magpie doesn't serve")
	}
	if beginHandover("", "/apps/magpie", false, "", false) || pending.Load() != nil {
		t.Fatal("began a handover it can't make")
	}
}
