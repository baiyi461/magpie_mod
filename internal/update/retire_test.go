//go:build !windows

package update

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	helperEnv = "MAGPIE_TEST_RETIRED_RUNNING"
	helperUp  = "running from the old app"
)

func TestRetiredHelper(t *testing.T) {
	if os.Getenv(helperEnv) == "" {
		t.Skip("the process TestRetiredKeptWhileRunFrom runs from the old app")
	}
	fmt.Println(helperUp)
	time.Sleep(time.Minute)
}

// The copy an update replaced is removed once nothing runs from it, and
// not before: a `magpie web` started from the app runs on as the old
// version after the app updated (#4983's reporter runs one under launchd),
// and it starts agents and plugin hosts as long as it lives.
func TestRetiredKeptWhileRunFrom(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("lsof, and an app bundle")
	}
	apps := filepath.Join(t.TempDir(), "Applications")
	bundle := filepath.Join(apps, "magpie.app")
	app(t, bundle, "old")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(bundle, "Contents", "MacOS", "magpie")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	if b, err := exec.Command("cp", self, exe).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v %s", err, b)
	}
	web := exec.Command(exe, "-test.run=^TestRetiredHelper$")
	web.Env = append(os.Environ(), helperEnv+"=1")
	said, err := web.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := web.Start(); err != nil {
		t.Fatal(err)
	}
	defer web.Process.Kill()
	// Start returns before macOS has checked the program, and it kills one
	// whose file is moved meanwhile: nothing then ran from the old app, and
	// it was rightly removed (#8046)
	if line, err := bufio.NewReader(said).ReadString('\n'); strings.TrimSpace(line) != helperUp {
		t.Fatalf("the process to run from the old app said %q: %v", line, err)
	}
	retired := filepath.Join(retiredDir(bundle), "old")
	if err := os.MkdirAll(filepath.Dir(retired), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(bundle, retired); err != nil {
		t.Fatal(err)
	}
	app(t, bundle, "new")

	RemoveRetired(bundle)
	if kept, _ := os.ReadDir(retiredDir(bundle)); len(kept) != 1 {
		t.Fatalf("the app a running magpie runs from was removed (%d kept)", len(kept))
	}
	web.Process.Kill()
	web.Wait()
	RemoveRetired(bundle)
	if _, err := os.Stat(retiredDir(bundle)); !os.IsNotExist(err) {
		t.Errorf("the old copy outlived the last process running it: %v", err)
	}
	if version(t, bundle) != "new" {
		t.Error("cleaning up touched the installed app")
	}
}

// A copy whose use can't be told (lsof failed or timed out) is kept.
func TestRetiredKeptWhenUnknown(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("lsof")
	}
	apps := filepath.Join(t.TempDir(), "Applications")
	bundle := filepath.Join(apps, "magpie.app")
	old := filepath.Join(retiredDir(bundle), "1-x")
	os.MkdirAll(filepath.Join(old, "Contents", "MacOS"), 0o755)
	os.WriteFile(filepath.Join(old, "Contents", "MacOS", "magpie"), []byte("x"), 0o755)
	was := runFrom
	runFrom = func(string) bool { return true }
	defer func() { runFrom = was }()
	RemoveRetired(bundle)
	if _, err := os.Stat(old); err != nil {
		t.Errorf("a copy whose use couldn't be told was removed: %v", err)
	}
}

// diesFirst is a shell that is ended before it runs a line of its script,
// as macOS 13 ends every process a magpie whose app was deleted starts.
func diesFirst(t *testing.T) {
	t.Helper()
	sh := filepath.Join(t.TempDir(), "sh")
	if err := os.WriteFile(sh, []byte("#!/bin/sh\nkill -9 $$\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	was := shellPath
	shellPath = sh
	t.Cleanup(func() { shellPath = was })
}

// #4983: the handover's open and the relaunch's shell were started, and
// ended before they ran; Start said nil, so magpie waited for a new
// version no one opened and then quit with nothing to bring it back. A
// shell that never ran is an error, which the restart turns into staying
// up and saying so.
func TestRelaunchShellThatNeverRanIsAnError(t *testing.T) {
	diesFirst(t)
	bundle := filepath.Join(t.TempDir(), "magpie.app")
	start := time.Now()
	if err := Relaunch(bundle, false, false); err == nil {
		t.Error("Relaunch said its shell started, though it never ran")
	}
	if err := OpenBeside(bundle, false, false); err == nil {
		t.Error("OpenBeside said its shell started, though it never ran")
	}
	// the end of the shell is seen as it happens, not after shellReady
	if d := time.Since(start); d > shellReady {
		t.Errorf("took %s to see the shells gone", d)
	}
}

// A shell that runs says so at once, and goes on with its script.
func TestStartShellRuns(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	if err := startShell("echo ran > '" + marker + "'"); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b, _ := os.ReadFile(marker); string(b) == "ran\n" {
			return
		}
	}
	t.Fatal("the script never ran")
}
