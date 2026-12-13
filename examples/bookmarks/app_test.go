// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"code.jonnify.com/mx-echo/ownerstore/v7"
	"code.jonnify.com/mx-echo/v7/reqid"
)

type fixture struct {
	t     *testing.T
	path  string
	store *ownerstore.Store
	h     http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ids, err := newMinter()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bookmarks.db")
	s, err := OpenStore(path, ids)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	clock := time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC)
	app := &App{store: s, ids: ids, now: func() time.Time { return clock }, WriteRate: 1000, WriteBurst: 1000}
	return &fixture{t: t, path: path, store: s, h: app.Handler()}
}

func (f *fixture) do(method, target, body string, hdr ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

// rows counts the stored bookmarks (Report().Seq is the position read at open, not a live count).
func (f *fixture) rows() int {
	f.t.Helper()
	p, err := f.store.Scan(f.t.Context(), reqid.EID{}, ownerstore.MaxLimit)
	if err != nil {
		f.t.Fatal(err)
	}
	return len(p.Items)
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	return v
}

// wantProblem checks an RFC 9457 answer: the status, the media type, and a detail that names the cause.
func wantProblem(t *testing.T, w *httptest.ResponseRecorder, status int, detail string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d: %s", w.Code, status, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("Content-Type %q, want application/problem+json", ct)
	}
	p := decode[map[string]any](t, w)
	if int(p["status"].(float64)) != status || !strings.Contains(p["detail"].(string), detail) {
		t.Fatalf("problem %v, want status %d and a detail with %q", p, status, detail)
	}
}

func TestCreateGetRoundTrip(t *testing.T) {
	f := newFixture(t)
	w := f.do("POST", "/bookmarks", `{"url":"https://go.dev/doc/","title":" Go docs ","tags":["Go","Docs"]}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	b := decode[Bookmark](t, w)
	id, err := reqid.ParseEID(b.ID)
	if err != nil || id.Kind().String() != "itm" {
		t.Fatalf("id %q: kind %v, err %v; want an Ecd ID of kind itm", b.ID, id.Kind(), err)
	}
	if b.Rev != 1 || b.Title != "Go docs" || strings.Join(b.Tags, ",") != "go,docs" {
		t.Fatalf("created %+v", b)
	}
	if w.Header().Get("ETag") != `"1"` || w.Header().Get("Location") != "/bookmarks/"+b.ID {
		t.Fatalf("headers %v", w.Header())
	}

	g := f.do("GET", "/bookmarks/"+b.ID, "")
	if g.Code != http.StatusOK || decode[Bookmark](t, g).URL != "https://go.dev/doc/" {
		t.Fatalf("get: %d %s", g.Code, g.Body.String())
	}
}

func TestCreateRejectsBadInput(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct{ body, detail string }{
		{`{"url":"ftp://example.com/x"}`, "url:"},
		{`{"url":"/relative"}`, "url:"},
		{`{"url":"https://example.com","color":"red"}`, "unknown field"},
		{`{"url":"https://example.com","tags":[""]}`, "tags[0]"},
		{`{"url":"https://example.com","title":"` + strings.Repeat("x", 201) + `"}`, "title:"},
		{`not json`, "body:"},
	} {
		wantProblem(t, f.do("POST", "/bookmarks", c.body), http.StatusBadRequest, c.detail)
	}
	if n := f.rows(); n != 0 {
		t.Fatalf("a rejected request wrote: %d rows", n)
	}
}

func TestGetUnknownAndMalformedIDs(t *testing.T) {
	f := newFixture(t)
	ids, _ := newMinter()
	absent, _ := ids.MintKind("itm")
	wantProblem(t, f.do("GET", "/bookmarks/"+absent.String(), ""), http.StatusNotFound, "no bookmark")
	wantProblem(t, f.do("GET", "/bookmarks/not-an-id", ""), http.StatusBadRequest, "id:")
}

func TestUpdateNeedsTheCurrentRevision(t *testing.T) {
	f := newFixture(t)
	b := decode[Bookmark](t, f.do("POST", "/bookmarks", `{"url":"https://example.com/a"}`))
	at := "/bookmarks/" + b.ID
	edit := `{"url":"https://example.com/a","title":"A, read","tags":["done"]}`

	wantProblem(t, f.do("PUT", at, edit), http.StatusPreconditionRequired, "If-Match")

	w := f.do("PUT", at, edit, "If-Match", `"1"`)
	if w.Code != http.StatusOK || w.Header().Get("ETag") != `"2"` {
		t.Fatalf("update at rev 1: %d %s", w.Code, w.Body.String())
	}
	u := decode[Bookmark](t, w)
	if u.Rev != 2 || u.Title != "A, read" || !u.Created.Equal(b.Created) {
		t.Fatalf("updated %+v, created %v", u, b.Created)
	}

	// A second editor still holding revision 1 is refused with the current revision; nothing is overwritten.
	wantProblem(t, f.do("PUT", at, `{"url":"https://example.com/a","title":"stale"}`, "If-Match", `"1"`),
		http.StatusPreconditionFailed, "revision 2")
	if decode[Bookmark](t, f.do("GET", at, "")).Title != "A, read" {
		t.Fatal("a stale write overwrote the bookmark")
	}

	ids, _ := newMinter()
	absent, _ := ids.MintKind("itm")
	wantProblem(t, f.do("PUT", "/bookmarks/"+absent.String(), edit, "If-Match", `"1"`), http.StatusNotFound, "no bookmark")
}

func TestListPagesAndFiltersByTag(t *testing.T) {
	f := newFixture(t)
	var made []string
	for i, tags := range []string{`["go"]`, `["rust"]`, `["go","web"]`} {
		b := decode[Bookmark](t, f.do("POST", "/bookmarks",
			`{"url":"https://example.com/`+string(rune('a'+i))+`","tags":`+tags+`}`))
		made = append(made, b.ID)
	}
	type page struct {
		Items []Bookmark `json:"items"`
		Next  string     `json:"next"`
	}
	var seen []string
	next := ""
	for range 5 {
		target := "/bookmarks?limit=2"
		if next != "" {
			target += "&after=" + next
		}
		p := decode[page](t, f.do("GET", target, ""))
		for _, b := range p.Items {
			seen = append(seen, b.ID)
		}
		if next = p.Next; next == "" {
			break
		}
	}
	if strings.Join(seen, ",") != strings.Join(made, ",") {
		t.Fatalf("pages gave %v, want creation order %v", seen, made)
	}
	if p := decode[page](t, f.do("GET", "/bookmarks?tag=go", "")); len(p.Items) != 2 {
		t.Fatalf("tag=go: %d items, want 2", len(p.Items))
	}
	wantProblem(t, f.do("GET", "/bookmarks?limit=0", ""), http.StatusBadRequest, "limit:")
	wantProblem(t, f.do("GET", "/bookmarks?after=zzz", ""), http.StatusBadRequest, "after:")
}

func TestStoreSurvivesRestartAndHasOneOwner(t *testing.T) {
	f := newFixture(t)
	b := decode[Bookmark](t, f.do("POST", "/bookmarks", `{"url":"https://example.com/kept"}`))

	ids, _ := newMinter()
	if _, err := OpenStore(f.path, ids); !errors.Is(err, ownerstore.ErrHeld) {
		t.Fatalf("a second owner opened the store: %v, want ErrHeld", err)
	}
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(f.path, ids)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Identity().Class != ownerstore.D2 {
		t.Fatalf("class %q, want D2", s.Identity().Class)
	}
	id, _ := reqid.ParseEID(b.ID)
	it, ok, err := s.Get(t.Context(), id)
	if err != nil || !ok || !strings.Contains(string(it.Value), "example.com/kept") {
		t.Fatalf("after restart: ok %v err %v value %q", ok, err, it.Value)
	}
}

func TestHealth(t *testing.T) {
	f := newFixture(t)
	if w := f.do("GET", "/healthz", ""); w.Code != http.StatusOK {
		t.Fatalf("healthz: %d %s", w.Code, w.Body.String())
	}
}

// TestWritesAreLimitedPerClient: a client that spends its write burst gets 429 as a problem, reads stay open, and
// another client keeps its own bucket.
func TestWritesAreLimitedPerClient(t *testing.T) {
	f := newFixture(t)
	ids, _ := newMinter()
	app := &App{store: f.store, ids: ids, now: time.Now, WriteRate: 0.001, WriteBurst: 2}
	f.h = app.Handler()
	from := func(ip, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.RemoteAddr = ip + ":40000"
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		return w
	}
	body := `{"url":"https://example.com/x"}`
	for i := range 2 {
		if w := from("192.0.2.1", "POST", "/bookmarks", body); w.Code != http.StatusCreated {
			t.Fatalf("write %d within the burst: %d %s", i+1, w.Code, w.Body.String())
		}
	}
	w := from("192.0.2.1", "POST", "/bookmarks", body)
	if w.Code != http.StatusTooManyRequests || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("write over the burst: %d %q %s, want 429 problem+json", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}
	if n := f.rows(); n != 2 {
		t.Fatalf("%d rows after a denied write, want 2", n)
	}
	if w := from("192.0.2.1", "GET", "/bookmarks", ""); w.Code != http.StatusOK {
		t.Fatalf("a read after the limit: %d, want 200", w.Code)
	}
	if w := from("198.51.100.7", "POST", "/bookmarks", body); w.Code != http.StatusCreated {
		t.Fatalf("another client: %d, want 201", w.Code)
	}
}

// The export route puts two parameters in one path segment, {id}.{format:md|url}, beside GET /bookmarks/:id.
func TestExportAsMarkdownAndShortcut(t *testing.T) {
	f := newFixture(t)
	w := f.do("POST", "/bookmarks", `{"url":"https://go.dev/doc/","title":"Go [docs]"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	b := decode[Bookmark](t, w)

	md := f.do("GET", "/bookmarks/"+b.ID+".md", "")
	if md.Code != http.StatusOK || md.Body.String() != "[Go \\[docs\\]](<https://go.dev/doc/>)\n" ||
		md.Header().Get("Content-Type") != "text/markdown; charset=utf-8" || md.Header().Get("ETag") != `"1"` ||
		md.Header().Get("Content-Disposition") != `attachment; filename="`+b.ID+`.md"` {
		t.Fatalf("md: %d %q %v", md.Code, md.Body.String(), md.Header())
	}
	u := f.do("GET", "/bookmarks/"+b.ID+".url", "")
	if u.Code != http.StatusOK || u.Body.String() != "[InternetShortcut]\r\nURL=https://go.dev/doc/\r\n" ||
		u.Header().Get("Content-Type") != "application/internet-shortcut" {
		t.Fatalf("url: %d %q %v", u.Code, u.Body.String(), u.Header())
	}
	// The plain read still answers JSON at the same node.
	if g := f.do("GET", "/bookmarks/"+b.ID, ""); g.Code != http.StatusOK || decode[Bookmark](t, g).ID != b.ID {
		t.Fatalf("get beside export: %d %s", g.Code, g.Body.String())
	}

	ids, _ := newMinter()
	absent, _ := ids.MintKind("itm")
	wantProblem(t, f.do("GET", "/bookmarks/"+absent.String()+".md", ""), http.StatusNotFound, "no bookmark")
	// A format outside md|url fails the pattern, so :id takes the whole segment and it is not an Ecd ID.
	wantProblem(t, f.do("GET", "/bookmarks/"+b.ID+".json", ""), http.StatusBadRequest, "id:")
	wantProblem(t, f.do("GET", "/bookmarks/"+b.ID+".mdx", ""), http.StatusBadRequest, "id:")
	// Matching is per method: export has no PUT, so PUT falls through to PUT /bookmarks/:id, whose id "<id>.md" is
	// not an Ecd ID, and nothing is written.
	wantProblem(t, f.do("PUT", "/bookmarks/"+b.ID+".md", `{"url":"https://example.com"}`, "If-Match", `"1"`), http.StatusBadRequest, "id:")
	if n := f.rows(); n != 1 {
		t.Fatalf("rows after the PUT: %d, want 1", n)
	}
}
