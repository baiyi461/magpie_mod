package update

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// app makes a stand-in .app holding the text v.
func app(t *testing.T, path, v string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(path, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "Contents", "v"), []byte(v), 0o644); err != nil {
		t.Fatal(err)
	}
}

func version(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path, "Contents", "v"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The shared elevation path preserves the script and reports a denied prompt.
func TestAsAdmin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("osascript")
	}
	defer func(r func(string, ...string) ([]byte, error)) { run = r }(run)
	var got []string
	run = func(name string, args ...string) ([]byte, error) {
		got = append([]string{name}, args...)
		return []byte("execution error: User canceled. (-128)"), errors.New("exit status 1")
	}
	script := `printf '%s\n' '/a "b"/x\y'`
	if err := AsAdmin("Test elevation", script); !errors.Is(err, ErrCanceled) {
		t.Errorf("AsAdmin = %v, want ErrCanceled", err)
	}
	if len(got) != 3 || got[0] != "osascript" || !strings.Contains(got[2], `"`+appleString(script)+`"`) || !strings.HasSuffix(got[2], "with administrator privileges") {
		t.Errorf("ran %q", got)
	}
	// AppleScript unescapes it back to the script
	out, err := exec.Command("osascript", "-e", `"`+appleString(script)+`"`).Output()
	if err != nil || strings.TrimSuffix(string(out), "\n") != script {
		t.Errorf("AppleScript read %q (%v), want %q", out, err, script)
	}
}

func TestStuck(t *testing.T) {
	if Stuck("/private/var/folders/xy/T/AppTranslocation/1234/d/magpie.app") != "translocated" {
		t.Error("a translocated app isn't stuck")
	}
	if Stuck(t.TempDir()) != "" {
		t.Error("a writable folder is stuck")
	}
}
