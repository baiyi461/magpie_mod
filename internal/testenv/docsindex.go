package testenv

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// DocsIndexStale compares the docs pages under root's site/public with
// site/docs-index.sums, which site/docs-index.mjs writes beside
// public/llms-full.txt and public/search/*.json, and lists each page
// changed, added or gone since. Those two files are built from the pages
// and committed; a Go change that edited a docs page and ran only Go
// tests left them stale on main five times from 11-13 to 11-17
// (459d668b3, 256910f17, 9dcec6751, dbbb2f26b, 00b2c11a6), each found by
// CI's node tests after the push. A tree with no site/public/docs lists
// nothing.
func DocsIndexStale(root string) ([]string, error) {
	return docsIndexStale(root, docsPageHash)
}

func docsPageHash(name string) (string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

func docsIndexStale(root string, hashPage func(string) (string, error)) ([]string, error) {
	pub := filepath.Join(root, "site", "public")
	if _, err := os.Stat(filepath.Join(pub, "docs")); err != nil {
		return nil, nil
	}
	f, err := os.Open(filepath.Join(root, "site", "docs-index.sums"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	want := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		sum, name, ok := strings.Cut(sc.Text(), "  ")
		if ok {
			want[name] = sum
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	names, err := docsPages(pub)
	if err != nil {
		return nil, err
	}
	var stale []string
	for _, n := range append(names, "llms.txt") {
		if strings.HasSuffix(n, "/contributors.html") {
			continue
		}
		h, err := hashPage(filepath.Join(pub, filepath.FromSlash(n)))
		if err != nil {
			return nil, err
		}
		switch sum, ok := want[n]; {
		case !ok:
			stale = append(stale, n+" (new)")
		case sum != h:
			stale = append(stale, n)
		}
		delete(want, n)
	}
	for n := range want {
		stale = append(stale, n+" (gone)")
	}
	sort.Strings(stale)
	return stale, nil
}

// docsPages is every docs page under pub, as docs/zh/start.html.
func docsPages(pub string) ([]string, error) {
	var names []string
	for _, dir := range []string{"docs", "docs/zh", "docs/ja"} {
		es, err := os.ReadDir(filepath.Join(pub, filepath.FromSlash(dir)))
		if err != nil {
			return nil, err
		}
		for _, e := range es {
			if n := e.Name(); !e.IsDir() && strings.HasSuffix(n, ".html") {
				names = append(names, dir+"/"+n)
			}
		}
	}
	return names, nil
}

// SitemapStale lists the docs pages whose hash isn't the one
// site/sitemap-dates.tsv has, or whose day there isn't the one
// public/sitemap.xml gives. docs-index.mjs writes both with the sums, but
// 5d7a1c2558 committed neither and 92c2f44262 only the first, with the
// sums right each time (#11437).
func SitemapStale(root string) ([]string, error) {
	return sitemapStale(root, docsPageHash)
}

func sitemapStale(root string, hashPage func(string) (string, error)) ([]string, error) {
	pub := filepath.Join(root, "site", "public")
	if _, err := os.Stat(filepath.Join(pub, "docs")); err != nil {
		return nil, nil
	}
	tsv, err := os.ReadFile(filepath.Join(root, "site", "sitemap-dates.tsv"))
	if err != nil {
		return nil, err
	}
	xml, err := os.ReadFile(filepath.Join(pub, "sitemap.xml"))
	if err != nil {
		return nil, err
	}
	names, err := docsPages(pub)
	if err != nil {
		return nil, err
	}
	kept, shown := map[string][]string{}, map[string]string{}
	for l := range strings.Lines(string(tsv)) {
		if f := strings.Fields(l); len(f) == 3 {
			kept[f[0]] = f[1:]
		}
	}
	page := regexp.MustCompile(`<loc>https://usemagpie\.ai/(docs/[^<]+)</loc><lastmod>([^<]+)</lastmod>`)
	for _, m := range page.FindAllStringSubmatch(string(xml), -1) {
		shown[m[1]+".html"] = m[2]
	}
	var stale []string
	for _, n := range names {
		h, err := hashPage(filepath.Join(pub, filepath.FromSlash(n)))
		if err != nil {
			return nil, err
		}
		switch k := kept[n]; {
		case k == nil:
			stale = append(stale, n+" (new)")
		case k[1] != h:
			stale = append(stale, n)
		case shown[n] != k[0]:
			stale = append(stale, n+" (its day in sitemap.xml)")
		}
		delete(kept, n)
		delete(shown, n)
	}
	for n := range shown {
		kept[n] = nil
	}
	for n := range kept {
		stale = append(stale, n+" (gone)")
	}
	sort.Strings(stale)
	return stale, nil
}

// docsIndexHere is DocsIndexStale and SitemapStale over the module the
// tested package is in, found from its folder (go test runs a package's
// tests there), so it fails the run of the package whose change edited a
// page.
func docsIndexHere() error {
	dir, err := os.Getwd()
	if err != nil {
		return nil
	}
	for {
		if b, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
			if !strings.HasPrefix(string(b), "module github.com/yetone/magpie\n") {
				return nil
			}
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			return nil
		}
		dir = up
	}
	return checkDocsIndexes(dir, docsPageHash)
}

func checkDocsIndexes(dir string, readHash func(string) (string, error)) error {
	// Both checks use hashes from the same read of each page. Keep the
	// cache only for this guard run; neither standalone check depends on it.
	hashes := make(map[string]string)
	hashPage := func(name string) (string, error) {
		if h, ok := hashes[name]; ok {
			return h, nil
		}
		h, err := readHash(name)
		if err == nil {
			hashes[name] = h
		}
		return h, err
	}
	for _, c := range []struct {
		check func(string, func(string) (string, error)) ([]string, error)
		built string
	}{
		{docsIndexStale, "llms-full.txt and search/*.json"},
		{sitemapStale, "sitemap.xml and sitemap-dates.tsv"},
	} {
		stale, err := c.check(dir, hashPage)
		if err != nil {
			return fmt.Errorf("site's %s: %v", c.built, err)
		}
		if len(stale) > 10 {
			stale = append(stale[:10], fmt.Sprintf("and %d more", len(stale)-10))
		}
		if len(stale) > 0 {
			return fmt.Errorf("docs pages changed since site's %s were built; run `node search-index.mjs` in site/ and commit every file it writes:\n\t%s", c.built, strings.Join(stale, "\n\t"))
		}
	}
	return nil
}
