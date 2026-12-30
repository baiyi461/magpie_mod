package davsync

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyPageSyncLeavesPagesAlone(t *testing.T) {
	newComputer(t).use(t)
	const remotePage = "/dav/magpie/artifacts/a/abc.magpie-page"
	const remoteContents = "saved remote page"
	dav := &fakeDAV{
		files: map[string][]byte{remotePage: []byte(remoteContents)},
		etags: map[string]string{},
		dirs:  map[string]bool{"/dav": true, "/dav/magpie/artifacts/a": true},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/artifacts") || strings.Contains(r.Header.Get("Destination"), "/artifacts") {
			t.Errorf("sync contacted legacy page storage: %s %s", r.Method, r.URL.Path)
			http.Error(w, "retired", http.StatusNotFound)
			return
		}
		dav.ServeHTTP(w, r)
	}))
	defer srv.Close()

	page := path(filepath.Join("artifacts", "saved", "v1", "index.html"))
	if err := os.MkdirAll(filepath.Dir(page), 0o700); err != nil {
		t.Fatal(err)
	}
	const localContents = "<p>saved local page</p>"
	if err := os.WriteFile(page, []byte(localContents), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Configure(Config{URL: srv.URL + "/dav/", User: "me", Password: "pw", Passphrase: "fixture passphrase", Keys: true}); err != nil {
		t.Fatal(err)
	}
	legacy := fmt.Sprintf(`{"url":%q,"user":"me","password":"pw","passphrase":"fixture passphrase","keys":true,"artifacts":true,"artifactMB":8}`, srv.URL+"/dav/")
	if err := os.WriteFile(path("sync.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Now(t.Context()); err != nil {
		t.Fatal(err)
	}
	dav.mu.Lock()
	remote := string(dav.files[remotePage])
	dav.mu.Unlock()
	if remote != remoteContents {
		t.Errorf("saved remote page changed: %q", remote)
	}
	if local, err := os.ReadFile(page); err != nil || string(local) != localContents {
		t.Errorf("saved local page changed: %q, %v", local, err)
	}
}
