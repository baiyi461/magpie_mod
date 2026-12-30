package gui

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"io"
	"net/http"
	"time"

	"github.com/klauspost/compress/gzip"
)

//go:embed mermaid.js.gz
var readmeMermaidGz []byte

// readmeMermaid serves the bundled library used to draw README diagrams.
func readmeMermaid(rw http.ResponseWriter, r *http.Request) {
	gz := readmeMermaidGz
	sum := sha256.Sum256(gz)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	rw.Header().Set("ETag", etag)
	rw.Header().Set("Cache-Control", "no-cache")
	servedAs(rw, "mermaid.min.js")
	var js []byte
	if r.Header.Get("If-None-Match") != etag {
		zr, err := gzip.NewReader(bytes.NewReader(gz))
		if err == nil {
			js, err = io.ReadAll(zr)
		}
		if err != nil {
			http.Error(rw, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	http.ServeContent(rw, r, "", time.Time{}, bytes.NewReader(js))
}
