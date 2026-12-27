// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"code.jonnify.com/mx-echo/v7/site"
)

// built is a tree as a bundler writes it, with what must stay private beside it.
var built = map[string]string{
	"index.html":                 "<!doctype html><script>boot()</script>",
	"assets/main-CSqQ-_HI.js":    "main()",
	"assets/icon.svg":            "<svg/>",
	"docs/index.html":            "<p>docs</p>",
	"docs/guide.md":              "# guide",
	"archive.tar.gz":             "a real archive",
	".env":                       "SECRET=1",
	"assets/.cache/main.js":      "private",
	"assets/main-CSqQ-_HI.js.br": "BR",
	"assets/main-CSqQ-_HI.js.gz": "GZ",
}

func writeTree(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for name, text := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// ask sends one request over a real connection, so that a wrong Content-Length fails it.
func ask(t *testing.T, h http.Handler, method, target string, header ...string) (*http.Response, string) {
	t.Helper()
	server := httptest.NewServer(h)
	defer server.Close()
	r, err := http.NewRequest(method, server.URL+target, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Accept-Encoding", "identity")
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	res, err := (&http.Transport{DisableCompression: true, DisableKeepAlives: true}).RoundTrip(r)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s: reading the body: %v", method, target, err)
	}
	return res, string(body)
}

// both runs a test on the same tree in a directory and in an fs.FS.
func both(t *testing.T, o site.Options, test func(*testing.T, *site.Site)) {
	t.Run("Dir", func(t *testing.T) { test(t, site.Dir(writeTree(t, t.TempDir(), built), o)) })
	t.Run("FS", func(t *testing.T) {
		tree := fstest.MapFS{}
		for name, text := range built {
			tree[name] = &fstest.MapFile{Data: []byte(text)}
		}
		test(t, site.FS(tree, o))
	})
}

func TestPaths(t *testing.T) {
	const page, docs = "<!doctype html><script>boot()</script>", "<p>docs</p>"
	for _, routes := range []bool{false, true} {
		route := func(status int, body string) (int, string) {
			if routes {
				return http.StatusOK, page
			}
			return status, body
		}
		both(t, site.Options{Routes: routes}, func(t *testing.T, s *site.Site) {
			settings, settingsBody := route(404, "not found\n")
			for _, tc := range []struct {
				target string
				status int
				body   string
			}{
				{"/", 200, page},
				{"/index.html", 200, page},
				{"/?tab=1", 200, page},
				{"/assets/main-CSqQ-_HI.js", 200, "main()"},
				{"/docs/", 200, docs},
				{"/docs/guide.md", 200, "# guide"},
				{"/archive.tar.gz", 200, "a real archive"},
				{"/settings", settings, settingsBody},
				{"/settings/", settings, settingsBody},
				{"/a/b/c", settings, settingsBody},
				{"/assets", settings, settingsBody},
				{"/assets/missing.js", 404, "not found\n"},
				{"/docs/guide.md/", 404, "not found\n"},
				{"/.env", 404, "not found\n"},
				{"/assets/.cache/main.js", 404, "not found\n"},
				{"/.hidden", 404, "not found\n"},
				{"/..%2f..%2fetc%2fpasswd", 404, "not found\n"},
				{"/assets/%2e%2e/index.html", 404, "not found\n"},
				{"/assets%5cicon.svg", 404, "not found\n"},
				{"/index.html%00", 404, "not found\n"},
				{"//docs/", 404, "not found\n"},
				{"/assets/main-CSqQ-_HI.js.br", 404, "not found\n"},
				{"/assets/main-CSqQ-_HI.js.gz", 404, "not found\n"},
			} {
				res, body := ask(t, s, "GET", tc.target)
				if res.StatusCode != tc.status || body != tc.body {
					t.Errorf("Routes %v: GET %s = %d %q, want %d %q", routes, tc.target, res.StatusCode, body, tc.status, tc.body)
				}
				if res.StatusCode == 404 && res.Header.Get("Cache-Control") != "no-store" {
					t.Errorf("GET %s: a 404 may be cached: %q", tc.target, res.Header.Get("Cache-Control"))
				}
				if res.Header.Get("X-Content-Type-Options") != "nosniff" {
					t.Errorf("GET %s: no nosniff", tc.target)
				}
			}
		})
	}
}

func TestFolderWithoutItsSlashIsRedirected(t *testing.T) {
	s := site.FS(fstest.MapFS{
		"docs/index.html": {Data: []byte("docs")}, "a:b/index.html": {Data: []byte("colon")}, "a/b c/index.html": {Data: []byte("deep")}, "index.html": {Data: []byte("page")},
	}, site.Options{Routes: true})
	for target, want := range map[string]string{"/docs": "./docs/", "/docs?q=1&r=%2F": "./docs/?q=1&r=%2F", "/a:b": "./a:b/", "/a%2Fb%20c": "./a%2Fb%20c/"} {
		if res, _ := ask(t, s, "GET", target); res.StatusCode != 301 || res.Header.Get("Location") != want {
			t.Errorf("GET %s = %d to %q, want 301 to %q", target, res.StatusCode, res.Header.Get("Location"), want)
		}
	}
	if res, body := ask(t, s, "GET", "/a%2Fb%20c/"); res.StatusCode != 200 || body != "deep" {
		t.Errorf("where the redirect leads = %d %q", res.StatusCode, body)
	}
	// Mounted below a prefix, the same address still leads there.
	if res, _ := ask(t, http.StripPrefix("/app", s), "GET", "/app/docs"); res.Header.Get("Location") != "./docs/" {
		t.Errorf("below a prefix: %q", res.Header.Get("Location"))
	}
}

func TestMethods(t *testing.T) {
	both(t, site.Options{}, func(t *testing.T, s *site.Site) {
		file := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.File(w, r, "index.html") })
		for _, h := range []http.Handler{s, file} {
			res, body := ask(t, h, "HEAD", "/")
			if res.StatusCode != 200 || body != "" || res.ContentLength != int64(len(built["index.html"])) {
				t.Errorf("HEAD = %d %q, length %d", res.StatusCode, body, res.ContentLength)
			}
			for _, method := range []string{"POST", "PUT", "DELETE", "OPTIONS"} {
				if res, _ := ask(t, h, method, "/"); res.StatusCode != 405 || res.Header.Get("Allow") != "GET, HEAD" {
					t.Errorf("%s = %d, Allow %q", method, res.StatusCode, res.Header.Get("Allow"))
				}
			}
		}
	})
}

func TestFile(t *testing.T) {
	both(t, site.Options{Routes: true}, func(t *testing.T, s *site.Site) {
		for name, want := range map[string]int{
			"docs/guide.md": 200, "index.html": 200, "docs": 404, "docs/": 404, "": 404, ".": 404, "..": 404, "/index.html": 404,
			"../x": 404, ".env": 404, "settings": 404, "assets/main-CSqQ-_HI.js.br": 404, "archive.tar.gz": 200,
		} {
			h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.File(w, r, name) })
			if res, _ := ask(t, h, "GET", "/any"); res.StatusCode != want {
				t.Errorf("File(%q) = %d, want %d", name, res.StatusCode, want)
			}
		}
	})
}

func TestValidators(t *testing.T) {
	both(t, site.Options{}, func(t *testing.T, s *site.Site) {
		const js = "/assets/main-CSqQ-_HI.js"
		tags := map[string]string{}
		for _, coding := range []string{"identity", "br", "gzip"} {
			res, _ := ask(t, s, "GET", js, "Accept-Encoding", coding)
			tags[coding] = res.Header.Get("ETag")
			if !strings.HasPrefix(tags[coding], `"`) {
				t.Fatalf("%s: the tag %s is not strong", coding, tags[coding])
			}
			again, body := ask(t, s, "GET", js, "Accept-Encoding", coding, "If-None-Match", tags[coding])
			if again.StatusCode != 304 || body != "" || again.Header.Get("ETag") != tags[coding] || again.Header.Get("Vary") != "Accept-Encoding" {
				t.Errorf("%s again = %d %q %v", coding, again.StatusCode, body, again.Header)
			}
		}
		if strings.Contains(tags["identity"], "-") || !strings.HasSuffix(tags["br"], `-br"`) || !strings.HasSuffix(tags["gzip"], `-gz"`) {
			t.Errorf("the tags do not name their encodings: %v", tags)
		}
		if res, body := ask(t, s, "GET", js, "Accept-Encoding", "gzip", "If-None-Match", tags["br"]); res.StatusCode != 200 || body != "GZ" {
			t.Errorf("the tag of another encoding = %d %q", res.StatusCode, body)
		}
		// A failed precondition has no body, and so no length of one.
		if res, body := ask(t, s, "GET", js, "If-Match", `"other"`); res.StatusCode != 412 || body != "" {
			t.Errorf("If-Match = %d %q", res.StatusCode, body)
		}
		if res, body := ask(t, s, "GET", js, "Range", "bytes=1-2"); res.StatusCode != 206 || body != "ai" || res.ContentLength != 2 {
			t.Errorf("a range = %d %q, length %d", res.StatusCode, body, res.ContentLength)
		}
		if res, _ := ask(t, s, "GET", js, "Range", "bytes=99-"); res.StatusCode != 416 {
			t.Errorf("a range beyond the end = %d", res.StatusCode)
		}
	})
}

func TestCacheControlAndType(t *testing.T) {
	const year, minute = "public, max-age=31536000, immutable", "public, max-age=60"
	for _, tc := range []struct{ name, cache, ctype string }{
		{"index.html", "no-cache", "text/html; charset=utf-8"},
		{"assets/page-CSqQ-_HI.html", "no-cache", "text/html; charset=utf-8"},
		{"assets/main-CSqQ-_HI.js", year, "text/javascript; charset=utf-8"},
		{"assets/deep/er/main-CDhU4O8k.mjs", year, "text/javascript; charset=utf-8"},
		{"assets/main-d1093da8.css", year, "text/css; charset=utf-8"},
		{"assets/main-CPyhuRpv.js", year, "text/javascript; charset=utf-8"}, // a hash without a digit
		{"assets/DMSans-Bold-d1093da8.woff2", year, "font/woff2"},
		{"assets/logo-45598497.svg", minute, "image/svg+xml"}, // a number, or a hash that looks like one
		{"assets/logo-faceface.svg", minute, "image/svg+xml"},
		{"assets/DMSans-Standard.woff2", minute, "font/woff2"},
		{"assets/Inter-SemiBold.woff2", minute, "font/woff2"},
		{"assets/Inter-Bold-700.woff2", minute, "font/woff2"},
		{"assets/guide-A4-Paper.pdf", minute, "application/pdf"},
		{"assets/hero-1280x720.jpg", minute, "image/jpeg"},
		{"assets/hero-16x9-2x1.css", minute, "text/css; charset=utf-8"},
		{"assets/photo-20261227.jpg", minute, "image/jpeg"},
		{"assets/octicon-arrow-up.svg", minute, "image/svg+xml"},
		{"assets/octicon-shield-x.js", minute, "text/javascript; charset=utf-8"},
		{"assets/page-Chapter1.js", minute, "text/javascript; charset=utf-8"},
		{"assets/page-FAQ-2026.js", minute, "text/javascript; charset=utf-8"},
		{"assets/DMSans-CSqQ-_HI.WOFF2", minute, "font/woff2"},
		{"assets/main.js", minute, "text/javascript; charset=utf-8"},
		{"assets/main-d1093da.css", minute, "text/css; charset=utf-8"},
		{"other/main-d1093da8.css", minute, "text/css; charset=utf-8"},
		{"site.webmanifest", minute, "application/manifest+json"},
		{"LICENSE", minute, "application/octet-stream"},
		{"tool.go", minute, "application/octet-stream"}, // the table of a machine may know it
		{"book.pdf", minute, "application/pdf"},
		{"sitemap.xml", minute, "application/xml; charset=utf-8"},
		{"a.unheard-of", minute, "application/octet-stream"},
	} {
		if got := site.CacheControl(tc.name); got != tc.cache {
			t.Errorf("CacheControl(%q) = %q, want %q", tc.name, got, tc.cache)
		}
		if got := site.ContentType(tc.name); got != tc.ctype {
			t.Errorf("ContentType(%q) = %q, want %q", tc.name, got, tc.ctype)
		}
	}
	both(t, site.Options{}, func(t *testing.T, s *site.Site) {
		for target, want := range map[string][2]string{
			"/":                        {"no-cache", "text/html; charset=utf-8"},
			"/assets/main-CSqQ-_HI.js": {year, "text/javascript; charset=utf-8"},
			"/docs/guide.md":           {minute, "text/markdown; charset=utf-8"},
		} {
			res, _ := ask(t, s, "GET", target)
			if got := [2]string{res.Header.Get("Cache-Control"), res.Header.Get("Content-Type")}; got != want {
				t.Errorf("GET %s = %q, want %q", target, got, want)
			}
		}
		own := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private")
			w.Header().Set("Vary", "Accept-Encoding")
			w.Header().Set("Content-Type", "text/html")
			s.ServeHTTP(w, r)
		})
		if res, _ := ask(t, own, "GET", "/"); res.Header.Get("Content-Type") != "text/html" {
			t.Errorf("the handler's own type was replaced by %q", res.Header.Get("Content-Type"))
		}
		if res, _ := ask(t, own, "GET", "/"); len(res.Header.Values("Vary")) != 1 {
			t.Errorf("Vary is said twice: %q", res.Header.Values("Vary"))
		}
		if res, _ := ask(t, own, "GET", "/"); res.Header.Get("Cache-Control") != "private" {
			t.Errorf("the handler's own rule was replaced by %q", res.Header.Get("Cache-Control"))
		}
		if res, _ := ask(t, own, "GET", "/missing.js"); res.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("a 404 kept %q", res.Header.Get("Cache-Control"))
		}
	})
}

// A publish step points the link at a new tree. Both files keep their size and their time, as an archive with fixed
// times leaves them, and the tag still changes with the content.
func TestDirFollowsAPublish(t *testing.T) {
	base, when := t.TempDir(), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	link := filepath.Join(base, "current")
	s := site.Dir(link, site.Options{})
	if _, err := s.Index(); !errors.Is(err, site.ErrNoIndex) {
		t.Errorf("Index before the first publish: %v", err)
	}
	if res, body := ask(t, s, "GET", "/"); res.StatusCode != 503 || body != "the page is not built\n" || res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("before the first publish: %d %q", res.StatusCode, body)
	}
	if res, _ := ask(t, s, "GET", "/robots.txt"); res.StatusCode != 503 {
		t.Errorf("a file before the first publish: %d", res.StatusCode)
	}
	file := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.File(w, r, "robots.txt") })
	if res, _ := ask(t, file, "GET", "/"); res.StatusCode != 404 {
		t.Errorf("File before the first publish: %d", res.StatusCode)
	}
	seen := map[string]bool{}
	for _, revision := range []string{"one", "two"} {
		dir := writeTree(t, filepath.Join(base, revision), map[string]string{"index.html": revision, "robots.txt": revision})
		for _, name := range []string{"index.html", "robots.txt"} {
			if err := os.Chtimes(filepath.Join(dir, name), when, when); err != nil {
				t.Fatal(err)
			}
		}
		_ = os.Remove(link)
		if err := os.Symlink(dir, link); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
		if b, err := s.Index(); err != nil || string(b) != revision {
			t.Errorf("Index = %q, %v", b, err)
		}
		for _, target := range []string{"/", "/robots.txt"} {
			res, body := ask(t, s, "GET", target)
			tag := target + res.Header.Get("ETag")
			if res.StatusCode != 200 || body != revision || seen[tag] {
				t.Errorf("GET %s of revision %s = %d %q, tag seen before: %v", target, revision, res.StatusCode, body, seen[tag])
			}
			seen[tag] = true
		}
	}
}

func TestDirKeepsNamesInsideTheTree(t *testing.T) {
	outside := writeTree(t, t.TempDir(), map[string]string{"secret.txt": "secret"})
	dir := writeTree(t, t.TempDir(), map[string]string{"index.html": "page", "real.txt": "real"})
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "out.txt")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if err := os.Symlink("real.txt", filepath.Join(dir, "in.txt")); err != nil {
		t.Fatal(err)
	}
	s := site.Dir(dir, site.Options{})
	if res, body := ask(t, s, "GET", "/out.txt"); res.StatusCode != 404 {
		t.Errorf("a link out of the tree = %d %q", res.StatusCode, body)
	}
	if res, body := ask(t, s, "GET", "/in.txt"); res.StatusCode != 200 || body != "real" {
		t.Errorf("a link inside the tree = %d %q", res.StatusCode, body)
	}
}

// A file that is written again in place has a new tag.
func TestDirSeesAnEdit(t *testing.T) {
	dir := writeTree(t, t.TempDir(), map[string]string{"index.html": "page", "a.txt": "one"})
	s := site.Dir(dir, site.Options{})
	first, _ := ask(t, s, "GET", "/a.txt")
	later := time.Now().Add(time.Second)
	writeTree(t, dir, map[string]string{"a.txt": "two"})
	if err := os.Chtimes(filepath.Join(dir, "a.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	if res, body := ask(t, s, "GET", "/a.txt", "If-None-Match", first.Header.Get("ETag")); res.StatusCode != 200 || body != "two" {
		t.Errorf("after the edit: %d %q", res.StatusCode, body)
	}
}

func TestTreeWithoutAnIndex(t *testing.T) {
	s := site.FS(fstest.MapFS{"a.txt": {Data: []byte("a")}}, site.Options{Routes: true})
	if _, err := s.Index(); !errors.Is(err, site.ErrNoIndex) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Index: %v", err)
	}
	for target, want := range map[string]int{"/": 503, "/settings": 503, "/a.txt": 200, "/b.txt": 404} {
		if res, _ := ask(t, s, "GET", target); res.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", target, res.StatusCode, want)
		}
	}
}

// The files of a zip archive cannot seek.
func TestFSWithoutSeek(t *testing.T) {
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	for _, name := range []string{"index.html", "a.js", "a.js.br"} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(f, "text of "+name)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	tree, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	if err != nil {
		t.Fatal(err)
	}
	s := site.FS(tree, site.Options{})
	if res, body := ask(t, s, "GET", "/", "Range", "bytes=8-"); res.StatusCode != 206 || body != "index.html" {
		t.Errorf("a range = %d %q", res.StatusCode, body)
	}
	if res, body := ask(t, s, "GET", "/a.js", "Accept-Encoding", "br"); body != "text of a.js.br" || res.Header.Get("Content-Encoding") != "br" {
		t.Errorf("a.js = %q in %q", body, res.Header.Get("Content-Encoding"))
	}
}

// counting counts how often a file is opened and read, to show what a request costs.
type counting struct {
	fs.FS
	read *int
}

func (c counting) Open(name string) (fs.File, error) {
	f, err := c.FS.Open(name)
	return countingFile{f, c.read}, err
}

type countingFile struct {
	fs.File
	read *int
}

func (f countingFile) Read(b []byte) (int, error) { *f.read++; return f.File.Read(b) }
func (f countingFile) Seek(offset int64, whence int) (int64, error) {
	return f.File.(io.Seeker).Seek(offset, whence)
}

// plain is a ResponseWriter that cannot copy a file itself, as Echo's Response.
type plain struct{ header http.Header }

func (p plain) Header() http.Header         { return p.header }
func (p plain) Write(b []byte) (int, error) { return len(b), nil }
func (p plain) WriteHeader(int)             {}

func TestAnAnswerAllocatesNoBuffer(t *testing.T) {
	s := site.FS(fstest.MapFS{"big.png": {Data: make([]byte, 1<<20)}}, site.Options{})
	r := httptest.NewRequest("GET", "/big.png", nil)
	const runs = 100
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range runs {
		s.ServeHTTP(plain{http.Header{}}, r)
	}
	runtime.ReadMemStats(&after)
	if per := (after.TotalAlloc - before.TotalAlloc) / runs; per > 24<<10 { // a buffer is 32 KiB; under -race the pool drops some
		t.Errorf("an answer of 1 MiB allocates %d bytes", per)
	}
}

func TestTheContentIsHashedOnce(t *testing.T) {
	read := 0
	s := site.FS(counting{fstest.MapFS{"index.html": {Data: []byte("page")}, "index.html.br": {Data: []byte("BR")}}, &read}, site.Options{Policy: func(b []byte) string { return site.Policy(b) }})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("HEAD", "/", nil))
	if read == 0 || w.Header().Get("ETag") == "" {
		t.Fatalf("the first request read nothing: %v", w.Header())
	}
	policy := w.Header().Get("Content-Security-Policy")
	read = 0
	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("HEAD", "/", nil))
	if read != 0 || policy == "" || w.Header().Get("Content-Security-Policy") != policy {
		t.Errorf("the second request read %d times, policy %q", read, w.Header().Get("Content-Security-Policy"))
	}
	compressed := httptest.NewRequest("HEAD", "/", nil)
	compressed.Header.Set("Accept-Encoding", "br")
	s.ServeHTTP(httptest.NewRecorder(), compressed)
	read = 0
	for _, r := range []*http.Request{httptest.NewRequest("HEAD", "/", nil), compressed} {
		s.ServeHTTP(httptest.NewRecorder(), r)
	}
	if read != 0 {
		t.Errorf("the page and its compressed file are read %d times again", read)
	}
}

// A build removes the tree and writes it again with fixed times. The file system may give the new file the number of the
// old one, and the page's own script may be another one of the same length.
func TestDirSeesARebuildWithFixedTimes(t *testing.T) {
	dir, when := filepath.Join(t.TempDir(), "dist"), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := site.Dir(dir, site.Options{Policy: func(html []byte) string { return site.Policy(html) }})
	seen := map[string]bool{}
	for i := range 10 {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		script := strings.Repeat("a", i) + strings.Repeat("b", 10-i)
		writeTree(t, dir, map[string]string{"index.html": "<script>" + script + "</script>"})
		if err := os.Chtimes(filepath.Join(dir, "index.html"), when, when); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			res, body := ask(t, s, "GET", "/")
			if !strings.Contains(body, script) || !strings.Contains(res.Header.Get("Content-Security-Policy"), source(script)) {
				t.Errorf("rebuild %d: %q with the policy %q", i, body, res.Header.Get("Content-Security-Policy"))
			}
			seen[res.Header.Get("ETag")] = true
		}
	}
	if len(seen) != 10 {
		t.Errorf("10 rebuilds have %d tags", len(seen))
	}
}

// Between two steps of a publish a new page may lie beside the compressed file of the old one.
func TestTheTagIsOfTheBytesSent(t *testing.T) {
	dir := writeTree(t, t.TempDir(), map[string]string{"index.html": "new", "index.html.br": "BR of old"})
	s := site.Dir(dir, site.Options{})
	between, _ := ask(t, s, "GET", "/", "Accept-Encoding", "br")
	writeTree(t, dir, map[string]string{"index.html.br": "BR of new"})
	after, body := ask(t, s, "GET", "/", "Accept-Encoding", "br", "If-None-Match", between.Header.Get("ETag"))
	if after.StatusCode != 200 || body != "BR of new" {
		t.Errorf("after the compressed file came: %d %q", after.StatusCode, body)
	}
}

func TestEncodedIsAFolderOfTheTree(t *testing.T) {
	tree := fstest.MapFS{"index.html": {Data: []byte("page")}, "a.js": {Data: []byte("a")}, "packed/a.js.br": {Data: []byte("BR")}, "b.js": {Data: []byte("b")}, "b.js.br": {Data: []byte("BR")}}
	for _, tc := range []struct{ encoded, target, hidden string }{
		{"packed", "/a.js", "/packed/a.js.br"}, {"/packed/", "/a.js", "/packed/a.js.br"}, {"../packed", "/a.js", "/packed/a.js.br"},
		{"", "/b.js", "/b.js.br"}, {".", "/b.js", "/b.js.br"},
	} {
		s := site.FS(tree, site.Options{Encoded: tc.encoded})
		if _, body := ask(t, s, "GET", tc.target, "Accept-Encoding", "br"); body != "BR" {
			t.Errorf("Encoded %q: GET %s = %q", tc.encoded, tc.target, body)
		}
		if res, _ := ask(t, s, "GET", tc.hidden); res.StatusCode != 404 {
			t.Errorf("Encoded %q: GET %s = %d", tc.encoded, tc.hidden, res.StatusCode)
		}
	}
}

// An archive that is served as it is, beside the file it was made of.
func TestAnArchiveBesideItsOriginal(t *testing.T) {
	s := site.FS(fstest.MapFS{"data.tar": {Data: []byte("tar")}, "data.tar.gz": {Data: []byte("tgz")}, "notes.txt.gz": {Data: []byte("alone")}}, site.Options{})
	if res, body := ask(t, s, "GET", "/notes.txt.gz"); res.StatusCode != 200 || body != "alone" {
		t.Errorf("GET /notes.txt.gz without its original = %d %q", res.StatusCode, body)
	}
	if res, body := ask(t, s, "GET", "/data.tar.gz"); res.StatusCode != 200 || body != "tgz" || res.Header.Get("Content-Type") != "application/gzip" {
		t.Errorf("GET /data.tar.gz = %d %q", res.StatusCode, body)
	}
	if res, body := ask(t, s, "GET", "/data.tar", "Accept-Encoding", "gzip"); body != "tar" || res.Header.Get("Content-Encoding") != "" {
		t.Errorf("GET /data.tar = %q in %q", body, res.Header.Get("Content-Encoding"))
	}
}

// watched counts the files of a tree that are open.
type watched struct {
	fs.FS
	open *int
}

type watchedFile struct {
	countingFile
	open *int
}

func (w watched) Open(name string) (fs.File, error) {
	f, err := w.FS.Open(name)
	if err != nil {
		return nil, err
	}
	*w.open++
	return watchedFile{countingFile{f, new(int)}, w.open}, nil
}

func (f watchedFile) Close() error { *f.open--; return f.countingFile.Close() }

// slow looks at the open files while the answer is written.
type slow struct {
	plain
	open *int
	most *int
}

func (s slow) Write(b []byte) (int, error) { *s.most = max(*s.most, *s.open); return len(b), nil }

func TestAnAnswerHoldsOneFile(t *testing.T) {
	open := 0
	tree := fstest.MapFS{"index.html": {Data: []byte("page")}, "index.html.br": {Data: []byte("BR")}, "a.js": {Data: []byte("a")}}
	s := site.FS(watched{tree, &open}, site.Options{Policy: func(b []byte) string { return site.Policy(b) }})
	for _, target := range []string{"/", "/a.js", "/missing.js"} {
		for _, accept := range []string{"br", "identity", "identity;q=0"} {
			most, r := 0, httptest.NewRequest("GET", target, nil)
			r.Header.Set("Accept-Encoding", accept)
			s.ServeHTTP(slow{plain{http.Header{}}, &open, &most}, r)
			if open != 0 || most > 1 {
				t.Errorf("GET %s as %s: %d files open while it is sent, %d after it", target, accept, most, open)
			}
		}
	}
}
