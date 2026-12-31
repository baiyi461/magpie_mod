package update

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReplaced(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "magpie.exe")
	os.WriteFile(exe, []byte("v1"), 0o755)
	started, _ := os.Stat(exe)
	if Replaced(exe, started) {
		t.Fatal("replaced before anything happened")
	}
	// another magpie moves it aside and puts the new one in
	os.Rename(exe, exe+".old")
	os.WriteFile(exe, []byte("v2 build"), 0o755)
	if !Replaced(exe, started) {
		t.Fatal("not seen as replaced")
	}
	// the same size, a later time
	os.WriteFile(exe, []byte("v1"), 0o755)
	os.Chtimes(exe, time.Now(), started.ModTime().Add(time.Minute))
	if !Replaced(exe, started) {
		t.Fatal("a same-size update not seen")
	}
}
