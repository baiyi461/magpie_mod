package edit

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestReadSharedSharesUnchangedBytesAndReadCopies: ReadShared is for a
// caller that only reads the bytes, so it gives filememo's kept slice; Read
// gives the caller a copy, and changing that copy changes nothing kept or
// written. A rewrite is read again by ReadShared.
func TestReadSharedSharesUnchangedBytesAndReadCopies(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := ReadShared(p)
	if err != nil || string(a) != "abc" {
		t.Fatal(a, err)
	}
	b, err := ReadShared(p)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal(a, b, err)
	}
	if len(a) > 0 && len(b) > 0 && &a[0] != &b[0] {
		t.Fatal("ReadShared copied the bytes filememo kept")
	}
	c, err := Read(p)
	if err != nil || string(c) != "abc" {
		t.Fatal(c, err)
	}
	if len(c) > 0 && len(a) > 0 && &c[0] == &a[0] {
		t.Fatal("Read returned filememo's shared bytes instead of a copy")
	}
	c[0] = 'x'
	d, err := Read(p)
	if err != nil || string(d) != "abc" {
		t.Fatalf("changing Read's copy changed the file's bytes: %q %v", d, err)
	}
	if err := os.WriteFile(p, []byte("xyz"), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := ReadShared(p)
	if err != nil || string(e) != "xyz" {
		t.Fatalf("after a rewrite: %q %v", e, err)
	}
}
