// SPDX-License-Identifier: MIT

package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"code.jonnify.com/mx-echo/middleware/ratemem/v7"
	"code.jonnify.com/mx-echo/ownerstore/v7"
	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/middleware"
	"code.jonnify.com/mx-echo/v7/reqid"
)

// Bookmark is the API's view of one stored row: the Ecd ID and revision come from the store, the rest is the value.
type Bookmark struct {
	ID      string    `json:"id"`
	Rev     uint64    `json:"rev"`
	URL     string    `json:"url"`
	Title   string    `json:"title"`
	Tags    []string  `json:"tags"`
	Created time.Time `json:"created"`
}

// stored is the JSON value kept under the bookmark's Ecd ID.
type stored struct {
	URL     string    `json:"url"`
	Title   string    `json:"title"`
	Tags    []string  `json:"tags"`
	Created time.Time `json:"created"`
}

// input is what POST and PUT accept.
type input struct {
	URL   string   `json:"url"`
	Title string   `json:"title"`
	Tags  []string `json:"tags"`
}

const (
	maxTitle = 200
	maxTags  = 16
	maxTag   = 32
)

// App serves the bookmarks API over one owner store.
type App struct {
	store *ownerstore.Store
	ids   *reqid.Minter
	now   func() time.Time
	// WriteRate and WriteBurst bound the writes (POST and PUT) of one client IP: a token bucket per client in this
	// process (ratemem). Reads are not limited. A denied write answers 429.
	WriteRate  float64
	WriteBurst int
}

type wallClock struct{}

func (wallClock) NowMs() uint64 { return uint64(time.Now().UnixMilli()) }

type cryptoRandom struct{}

func (cryptoRandom) Fill(b []byte) error { _, err := rand.Read(b); return err }

type osPid struct{}

func (osPid) Pid() uint32 { return uint32(os.Getpid()) }

// newMinter returns a detached minter: this example holds no lease from an allocator.
func newMinter() (*reqid.Minter, error) {
	return reqid.NewDetached(cryptoRandom{}, wallClock{}, osPid{})
}

// OpenStore opens the store at path, creating it (durability class D2: synced before a write is acknowledged)
// when there is none yet.
func OpenStore(path string, ids *reqid.Minter) (*ownerstore.Store, error) {
	s, err := ownerstore.Open(path)
	if !errors.Is(err, ownerstore.ErrNoStore) {
		return s, err
	}
	sid, err := ids.MintKind("sto")
	if err != nil {
		return nil, err
	}
	if err := ownerstore.Create(path, sid, ownerstore.D2); err != nil && !errors.Is(err, ownerstore.ErrExists) {
		return nil, err
	}
	return ownerstore.Open(path)
}

// Handler builds the Echo router of the app.
func (a *App) Handler() *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = echo.ProblemDetailsHTTPErrorHandler(false)
	e.Use(middleware.Recover(), middleware.RequestLogger())
	writes := middleware.RateLimiter(ratemem.NewWithConfig(ratemem.Config{
		Rate: a.WriteRate, Burst: a.WriteBurst,
	}))
	e.GET("/healthz", a.health)
	e.POST("/bookmarks", a.create, writes)
	e.GET("/bookmarks", a.list)
	e.GET("/bookmarks/:id", a.get)
	// One path segment holds the id and the format: brace parameters with literal text between them (v7.2.0).
	e.GET("/bookmarks/{id}.{format:md|url}", a.export)
	e.PUT("/bookmarks/:id", a.update, writes)
	return e
}

func problem(status int, detail string) error {
	return &echo.ProblemError{Status: status, Detail: detail}
}

func (a *App) health(c *echo.Context) error {
	if err := a.store.Health(c.Request().Context()); err != nil {
		return problem(http.StatusServiceUnavailable, "store: "+err.Error())
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "seq": a.store.Report().Seq})
}

// readInput decodes and checks a body; every rejection is a 400 that names the field.
func readInput(c *echo.Context) (input, error) {
	var in input
	dec := json.NewDecoder(io.LimitReader(c.Request().Body, ownerstore.MaxValue))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return in, problem(http.StatusBadRequest, "body: "+err.Error())
	}
	u, err := url.Parse(in.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return in, problem(http.StatusBadRequest, "url: an absolute http or https URL is required")
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		in.Title = u.Host
	}
	if len(in.Title) > maxTitle {
		return in, problem(http.StatusBadRequest, fmt.Sprintf("title: at most %d bytes", maxTitle))
	}
	if len(in.Tags) > maxTags {
		return in, problem(http.StatusBadRequest, fmt.Sprintf("tags: at most %d", maxTags))
	}
	for i, t := range in.Tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || len(t) > maxTag {
			return in, problem(http.StatusBadRequest, fmt.Sprintf("tags[%d]: 1 to %d bytes", i, maxTag))
		}
		in.Tags[i] = t
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}
	return in, nil
}

func view(id reqid.EID, rev uint64, value []byte) (Bookmark, error) {
	var v stored
	if err := json.Unmarshal(value, &v); err != nil {
		return Bookmark{}, err
	}
	return Bookmark{ID: id.String(), Rev: rev, URL: v.URL, Title: v.Title, Tags: v.Tags, Created: v.Created}, nil
}

// reply writes the bookmark with its revision as a strong ETag, the value If-Match takes back.
func reply(c *echo.Context, status int, b Bookmark) error {
	c.Response().Header().Set("ETag", strconv.Quote(strconv.FormatUint(b.Rev, 10)))
	return c.JSON(status, b)
}

// outcome maps a write that did not commit onto HTTP.
func outcome(res ownerstore.Result, err error) error {
	switch {
	case errors.Is(err, ownerstore.ErrConflict) && res.Rev == 0:
		return problem(http.StatusNotFound, "no bookmark with this id")
	case errors.Is(err, ownerstore.ErrConflict):
		return problem(http.StatusPreconditionFailed, fmt.Sprintf("the bookmark is at revision %d", res.Rev))
	case errors.Is(err, ownerstore.ErrRefused):
		return problem(http.StatusServiceUnavailable, "the store refused the write: "+err.Error())
	case errors.Is(err, ownerstore.ErrUnknown):
		return problem(http.StatusServiceUnavailable, "the write may or may not have committed; read the bookmark back")
	}
	return err
}

func (a *App) create(c *echo.Context) error {
	in, err := readInput(c)
	if err != nil {
		return err
	}
	id, err := a.ids.MintKind("itm")
	if err != nil {
		return err
	}
	v := stored{URL: in.URL, Title: in.Title, Tags: in.Tags, Created: a.now().UTC().Truncate(time.Millisecond)}
	value, _ := json.Marshal(v)
	res, err := a.store.Insert(c.Request().Context(), id, value)
	if err != nil {
		return outcome(res, err)
	}
	b, err := view(id, res.Rev, value)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Location", "/bookmarks/"+b.ID)
	return reply(c, http.StatusCreated, b)
}

func pathID(c *echo.Context) (reqid.EID, error) {
	id, err := reqid.ParseEID(c.Param("id"))
	if err != nil {
		return id, problem(http.StatusBadRequest, "id: not an Ecd ID")
	}
	return id, nil
}

func (a *App) get(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	it, ok, err := a.store.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	if !ok {
		return problem(http.StatusNotFound, "no bookmark with this id")
	}
	b, err := view(it.ID, it.Rev, it.Value)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, b)
}

// update replaces a bookmark only at the revision the client read: If-Match is required (428 without it), and a
// revision that moved answers 412 with the current one, so two editors never overwrite each other silently.
func (a *App) update(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	m := c.Request().Header.Get("If-Match")
	if m == "" {
		return problem(http.StatusPreconditionRequired, "If-Match with the bookmark's ETag is required")
	}
	rev, err := strconv.ParseUint(strings.Trim(m, `"`), 10, 64)
	if err != nil {
		return problem(http.StatusBadRequest, "If-Match: not an ETag of this API")
	}
	in, err := readInput(c)
	if err != nil {
		return err
	}
	it, ok, err := a.store.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	if !ok {
		return problem(http.StatusNotFound, "no bookmark with this id")
	}
	var old stored
	if err := json.Unmarshal(it.Value, &old); err != nil {
		return err
	}
	value, _ := json.Marshal(stored{URL: in.URL, Title: in.Title, Tags: in.Tags, Created: old.Created})
	res, err := a.store.Update(c.Request().Context(), id, rev, value)
	if err != nil {
		return outcome(res, err)
	}
	b, err := view(id, res.Rev, value)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, b)
}

// list pages through the bookmarks in id order (which is creation order: an Ecd ID leads with its time), with an
// optional tag filter applied to each page.
func (a *App) list(c *echo.Context) error {
	limit := 50
	if q := c.QueryParam("limit"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n < 1 || n > ownerstore.MaxLimit {
			return problem(http.StatusBadRequest, fmt.Sprintf("limit: 1 to %d", ownerstore.MaxLimit))
		}
		limit = n
	}
	var after reqid.EID
	if q := c.QueryParam("after"); q != "" {
		id, err := reqid.ParseEID(q)
		if err != nil {
			return problem(http.StatusBadRequest, "after: not an Ecd ID")
		}
		after = id
	}
	tag := strings.ToLower(c.QueryParam("tag"))
	page, err := a.store.Scan(c.Request().Context(), after, limit)
	if err != nil {
		return err
	}
	out := struct {
		Items []Bookmark `json:"items"`
		Next  string     `json:"next,omitempty"`
	}{Items: []Bookmark{}}
	for _, it := range page.Items {
		b, err := view(it.ID, it.Rev, it.Value)
		if err != nil {
			return err
		}
		if tag == "" || contains(b.Tags, tag) {
			out.Items = append(out.Items, b)
		}
	}
	if page.More {
		out.Next = page.Next.String()
	}
	return c.JSON(http.StatusOK, out)
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

var mdTitle = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`)

var mdURL = strings.NewReplacer("<", "%3C", ">", "%3E")

// export answers one bookmark as a file to save: .md is a Markdown link, .url an Internet shortcut that desktop
// browsers open. The router matches the format against md|url, so any other suffix never reaches this handler.
func (a *App) export(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	it, ok, err := a.store.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	if !ok {
		return problem(http.StatusNotFound, "no bookmark with this id")
	}
	b, err := view(it.ID, it.Rev, it.Value)
	if err != nil {
		return err
	}
	format := c.Param("format")
	h := c.Response().Header()
	h.Set("ETag", strconv.Quote(strconv.FormatUint(b.Rev, 10)))
	h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", b.ID+"."+format))
	if format == "url" {
		return c.Blob(http.StatusOK, "application/internet-shortcut", []byte("[InternetShortcut]\r\nURL="+b.URL+"\r\n"))
	}
	title := b.Title
	if title == "" {
		title = b.URL
	}
	return c.Blob(http.StatusOK, "text/markdown; charset=utf-8", []byte("["+mdTitle.Replace(title)+"](<"+mdURL.Replace(b.URL)+">)\n"))
}
