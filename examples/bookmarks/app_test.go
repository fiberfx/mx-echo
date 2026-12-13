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
	app := &App{store: s, ids: ids, now: func() time.Time { return clock }}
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
	if n := f.store.Report().Seq; n != 0 {
		t.Fatalf("a rejected request wrote: store seq %d", n)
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
