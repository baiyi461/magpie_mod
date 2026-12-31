package main

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// The image is built from the tree without what .dockerignore leaves out.
// internal/artifact came to import site, which was left out whole, and every
// image failed for a run of releases while every other build passed.
func TestDockerImageHasWhatItBuildsFrom(t *testing.T) {
	b, err := os.ReadFile(".dockerignore")
	if err != nil {
		t.Fatal(err)
	}
	ignore := string(b)
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "list", "-deps", "-tags", "nogui", "-f",
		`{{if not .Standard}}{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}`+
			`{{range .SFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{end}}`, ".")
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOPROXY=off", "GOFLAGS=-mod=readonly")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		skipOffline(t, stderr.String())
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}

	files := []string{"go.mod", "go.sum"}
	for f := range strings.Lines(string(out)) {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		// A module's own files are in the module cache, not in the tree.
		for _, base := range []string{root, realRoot} {
			if rel, err := filepath.Rel(base, f); err == nil && filepath.IsLocal(rel) {
				files = append(files, filepath.ToSlash(rel))
				break
			}
		}
	}
	if len(files) < 500 {
		t.Fatalf("go list named %d files of the tree", len(files))
	}
	for _, f := range files {
		if dockerIgnores(ignore, f) {
			t.Errorf(".dockerignore leaves out %s, which the image's build needs", f)
		}
	}
}

func TestDockerIgnores(t *testing.T) {
	const ignore = "# a comment\n.git\nsite/*\n!site/embed.go\n/*.md\n"
	for f, want := range map[string]bool{
		".git/config":             true,
		"site/worker.js":          true,
		"site/public/index.html":  true,
		"site/embed.go":           false,
		"README.md":               true,
		"internal/agent/notes.md": false,
		"internal/site/x.go":      false,
		"main.go":                 false,
	} {
		if got := dockerIgnores(ignore, f); got != want {
			t.Errorf("dockerIgnores(%s) = %v, want %v", f, got, want)
		}
	}
}

// dockerIgnores is whether a .dockerignore leaves file out: the last line
// that names it, or a folder it is in, decides. A ** path component matches
// any number of folders, as Docker reads it.
func dockerIgnores(ignore, file string) bool {
	out := false
	for l := range strings.Lines(ignore) {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		pat, keep := strings.CutPrefix(l, "!")
		pat = strings.Trim(pat, "/")
		for p := file; p != "."; p = path.Dir(p) {
			if matchDockerIgnore(pat, p) {
				out = !keep
				break
			}
		}
	}
	return out
}

func matchDockerIgnore(pat, name string) bool {
	ps := strings.Split(pat, "/")
	ns := strings.Split(name, "/")
	var match func(int, int) bool
	match = func(i, j int) bool {
		if i == len(ps) {
			return j == len(ns)
		}
		if ps[i] == "**" {
			for k := j; k <= len(ns); k++ {
				if match(i+1, k) {
					return true
				}
			}
			return false
		}
		if j == len(ns) {
			return false
		}
		ok, err := path.Match(ps[i], ns[j])
		return (ok || err != nil) && match(i+1, j+1)
	}
	return match(0, 0)
}

func TestDockerIgnoresGlobstar(t *testing.T) {
	const ignore = "**/*_test.go\n**/testdata\n!internal/agent/testdata/keep.go\n"
	for f, want := range map[string]bool{
		"main_test.go":                       true,
		"internal/agent/foo_test.go":         true,
		"internal/agent/testdata/a.json":     true,
		"internal/agent/testdata/keep.go":    false,
		"internal/agent/testdata/sub/b.json": true,
		"internal/agent/main.go":             false,
		"internal/testing/foo.go":            false,
	} {
		if got := dockerIgnores(ignore, f); got != want {
			t.Errorf("dockerIgnores(%s) = %v, want %v", f, got, want)
		}
	}
}
