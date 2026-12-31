package main

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// The desktop app's release builds link the Wails overlay so the linker
// can still drop the exported methods nothing calls.
func TestEveryBuildIsLean(t *testing.T) {
	b, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	mk := string(b)
	main := regexp.MustCompile(`go (build|install) .* \.( |$|;)`)
	// The desktop app's release builds (packedassets, not nogui) link
	// build/leandeps.sh's Wails (TestNothingKeepsEveryMethod).
	apps := 0
	for _, l := range strings.Split(mk, "\n") {
		if !main.MatchString(l) || !strings.Contains(l, "packedassets") || strings.Contains(l, "nogui") {
			continue
		}
		apps++
		if !strings.Contains(l, "go build $$M ") {
			t.Errorf("a release build of the desktop app without build/leandeps.sh's -modfile:\n%s", strings.TrimSpace(l))
		}
	}
	if apps < 3 {
		t.Errorf("found %d release builds of the desktop app in the Makefile, want 3 (build-release, release-windows, release-linux)", apps)
	}
	if !regexp.MustCompile(`(?m)^LEANDEPS\s*=.*sh build/leandeps\.sh`).MatchString(mk) {
		t.Error("the Makefile's LEANDEPS doesn't run build/leandeps.sh")
	}
}

// Retiring the application updater removed gRPC and its request tracing.
func TestReleaseDoesNotLinkGRPCTracing(t *testing.T) {
	for _, c := range []struct{ goos, tags string }{
		// packedassets and comlauncher embed files a release makes first,
		// and change nothing gRPC links.
		{"linux", "nogui"},
		{"windows", "production"},
		{"darwin", "production"},
	} {
		cmd := exec.Command("go", "list", "-deps", "-tags", c.tags, ".")
		// go list runs no compiler, so the darwin app's cgo files are
		// listed on any system; GOPROXY off keeps it off the network.
		cgo := "0"
		if c.goos == "darwin" {
			cgo = "1"
		}
		cmd.Env = append(os.Environ(), "GOOS="+c.goos, "GOARCH=amd64", "CGO_ENABLED="+cgo, "GOPROXY=off", "GOFLAGS=-mod=readonly")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			skipOffline(t, stderr.String())
			t.Fatalf("go list %s %s: %v\n%s", c.goos, c.tags, err, stderr.String())
		}
		deps := "\n" + string(out)
		if strings.Contains(deps, "\ngolang.org/x/net/trace\n") {
			t.Errorf("%s with -tags %s links golang.org/x/net/trace", c.goos, c.tags)
		}
		if strings.Contains(deps, "\ngoogle.golang.org/grpc\n") {
			t.Errorf("%s with -tags %s links gRPC", c.goos, c.tags)
		}
	}
}

// The linker drops a method nothing calls unless a reachable function
// calls reflect's Method, or MethodByName with a name it can't know: then
// it keeps every exported method of every reachable type. One such call
// cost magpie about 7MB (shittosurunano on X): html/template's, through
// gRPC's tracing (LEAN above), and Go 1.26's reflect.Value.Methods,
// kept by protobuf's MethodByName("Methods") before v1.36.12. In the
// desktop app Wails' service binding and go-toast's text/template were
// two more, ~9MB on Windows and macOS: its release builds link
// build/leandeps.sh's Wails, which leaves the first out, and every build
// third_party/go-toast, which has no template. This links the
// Windows CLI and app as a release does, and the Mac app on a Mac, and
// fails on any reachable one. The Linux app isn't held to it: godbus
// exports Wails' tray menu through reflect.
func TestNothingKeepsEveryMethod(t *testing.T) {
	if testing.Short() {
		t.Skip("links the whole binary")
	}
	t.Run("cli-windows", func(t *testing.T) {
		t.Parallel()
		noReflectMethod(t, "", "windows", "nogui")
	})
	modfile := leanModfile(t)
	t.Run("app-windows", func(t *testing.T) {
		t.Parallel()
		noReflectMethod(t, modfile, "windows", "production")
	})
	if runtime.GOOS == "darwin" {
		t.Run("app-darwin", func(t *testing.T) {
			t.Parallel()
			noReflectMethod(t, modfile, "darwin", "production")
		})
	}
}

// noReflectMethod links package main for goos with tags (and the
// -modfile flag modfile, when there is one) and fails on each reachable
// function the linker marks as calling reflect's Method.
func noReflectMethod(t *testing.T, modfile, goos, tags string) {
	args := []string{"build", "-tags", tags, "-ldflags=-dumpdep", "-o", filepath.Join(t.TempDir(), "magpie.bin")}
	if modfile != "" {
		args = append(args, modfile)
	}
	cmd := exec.Command("go", append(args, ".")...)
	// The Mac app links AppKit through cgo, so it is built for this Mac.
	arch, cgo := "amd64", "0"
	if goos == "darwin" {
		arch, cgo = runtime.GOARCH, "1"
	}
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+arch, "CGO_ENABLED="+cgo, "GOPROXY=off", "GOWORK=off", "GOFLAGS=-mod=readonly")
	dump, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// -dumpdep writes "from -> to" for every edge the linker marks, a
	// symbol that calls reflect so flagged <ReflectMethod>.
	seen := map[string]bool{}
	var other []string
	sc := bufio.NewScanner(dump)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		from, _, ok := strings.Cut(l, " -> ")
		if !ok {
			if len(other) < 20 {
				other = append(other, l)
			}
			continue
		}
		if name, ok := strings.CutSuffix(from, " <ReflectMethod>"); ok {
			seen[name] = true
		}
	}
	if err := cmd.Wait(); err != nil {
		skipOffline(t, strings.Join(other, "\n"))
		t.Fatalf("go build: %v\n%s", err, strings.Join(other, "\n"))
	}
	var names []string
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) > 0 {
		t.Errorf("reachable calls of reflect's Method or MethodByName keep every exported method (find who reaches each with go build -ldflags=-dumpdep):\n%s", strings.Join(names, "\n"))
	}
}

// leanModfile runs build/leandeps.sh into a temporary folder, as the
// desktop app's release builds do, and gives the -modfile flag it printed.
func leanModfile(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("build/leandeps.sh needs sh")
	}
	cmd := exec.Command("sh", "build/leandeps.sh", t.TempDir())
	cmd.Env = append(os.Environ(), "GOPROXY=off")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		skipOffline(t, stderr.String())
		t.Fatalf("build/leandeps.sh: %v\n%s", err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// The desktop app's release builds bind no Wails services: the copy of
// Wails they link (build/leandeps.sh) can't, and App.Run would fail on
// the first one. This fails on a service given to Wails anywhere.
func TestGUIBindsNoServices(t *testing.T) {
	const wails = `"github.com/wailsapp/wails/v3/pkg/application"`
	var found []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "third_party" || d.Name() == "testdata" || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		app := ""
		for _, im := range f.Imports {
			if im.Path.Value == wails {
				app = "application"
				if im.Name != nil {
					app = im.Name.Name
				}
			}
		}
		if app == "" {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				switch n.Sel.Name {
				case "RegisterService", "NewService", "NewServiceWithOptions":
					found = append(found, fset.Position(n.Pos()).String()+": "+n.Sel.Name)
				}
			case *ast.CompositeLit:
				if sel, ok := n.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Options" {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == app {
						for _, e := range n.Elts {
							if kv, ok := e.(*ast.KeyValueExpr); ok {
								if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Services" {
									found = append(found, fset.Position(kv.Pos()).String()+": Options.Services")
								}
							}
						}
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Errorf("a Wails service, which the release builds' Wails can't bind (build/leandeps.sh):\n%s", strings.Join(found, "\n"))
	}
}

// go-toast wrote a notification's words into a PowerShell script and ran
// it when Windows refused the toast, so a folder or an account named
// $(calc) was run. Every build links third_party/go-toast, which starts no
// program (TestDesktopNotificationToastRunsNothing runs it on Windows).
func TestToastStartsNoProgram(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "-f", `{{with .Module}}{{if eq .Path "git.sr.ht/~jackmordaunt/go-toast/v2"}}{{.Replace.Path}} {{$.ImportPath}} {{join $.Imports ","}}{{end}}{{end}}`, "./internal/gui")
	cmd.Env = append(os.Environ(), "GOOS=windows", "CGO_ENABLED=0", "GOPROXY=off", "GOWORK=off", "GOFLAGS=-mod=readonly")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		skipOffline(t, stderr.String())
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	n := 0
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		n++
		if f[0] != "./third_party/go-toast" {
			t.Errorf("%s is built from %s, not third_party/go-toast", f[1], f[0])
		}
		for _, imp := range strings.Split(strings.Join(f[2:], ""), ",") {
			if imp == "os/exec" || imp == "text/template" || imp == "os" {
				t.Errorf("%s imports %s: magpie's copy starts no program and writes no script (third_party/go-toast/MAGPIE.md)", f[1], imp)
			}
		}
	}
	if n == 0 {
		t.Error("the Windows app links no go-toast: this test looks at nothing")
	}
}

// These build for other systems with GOPROXY off, so a module only another
// system needs may be missing from this machine's cache. CI runs go mod
// download first (test.yml), which fetches every module go.mod lists.
func skipOffline(t *testing.T, out string) {
	t.Helper()
	if strings.Contains(out, "GOPROXY=off") || strings.Contains(out, "module lookup disabled") {
		t.Skipf("a module isn't in the cache (go mod download fetches it):\n%s", out)
	}
}
