// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// Package site serves the built page of a web application: the files of one tree, such as the dist/ that
// `mx build --bundle` writes, under one set of rules for caching, validators, compressed files and private names.
//
// It needs the standard library only and names no Echo type: a [Site] is an http.Handler, and [Site.File] answers one
// file for a server that routes for itself. It is opt-in: the root package does not import it.
//
//	mux.Handle("/", site.Dir("dist", site.Options{Routes: true}))
//
// Every file is answered with a strong ETag made of its content, so a client that has it gets a 304, and with one of
// three cache rules ([CacheControl]). A file that the build compressed is answered as the client accepts it. Nothing is
// compressed on a request.
package site

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// index is the file that answers for the page itself.
const index = "index.html"

// ErrNoIndex is what [Site.Index] returns, wrapped, when the tree is missing or has no index.html: it is not built, or
// a publish step has not put it there yet.
var ErrNoIndex = errors.New("the page is not built")

// Options say what differs between pages. The zero value serves the files of the tree and nothing else.
type Options struct {
	// Routes says that the page has routes of its own. A path that names no file, and whose last segment holds no
	// dot, is then answered with index.html, and the page's script reads the path. A missing /assets/app.js is still
	// a 404.
	Routes bool

	// Encoded is the folder of the tree that holds the compressed files: the one of assets/app.js is
	// Encoded/assets/app.js.br or .gz. "" means that they lie beside their originals. They have no address of their
	// own.
	Encoded string

	// Policy returns the Content-Security-Policy of an HTML file of the tree from its text. Nil sends none. [Policy]
	// makes one that admits the page's own inline scripts.
	Policy func(html []byte) string
}

// Site serves one built tree. Make one with [Dir] or [FS]. It is safe for concurrent use.
type Site struct {
	open    func() (tree fs.FS, done func(), err error)
	fixed   bool // the files carry no identity of their own, as those of an embed.FS
	options Options

	mu    sync.Mutex
	known map[string]file
}

// file is what a Site remembers of a file it has read: its tag and its policy hold as long as the file is the same.
type file struct {
	info   fs.FileInfo
	tag    string // the content's, without quotes and without the encoding
	policy string
}

// maxKnown bounds what a Site remembers when a publish step gives its files new names again and again.
const maxKnown = 4096

// Dir serves the tree in the directory dir. It opens dir on each request, so dir may be a symbolic link that a publish
// step points at a new tree while the server runs, and may be missing until the first one: the page then answers 503.
// A name cannot leave the tree, by a dot segment or by a symbolic link (os.Root).
func Dir(dir string, o Options) *Site {
	return newSite(o, false, func() (fs.FS, func(), error) {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, nil, err
		}
		return root.FS(), func() { root.Close() }, nil
	})
}

// FS serves the tree fsys, such as an embed.FS. Its files are read where they are and not copied into memory, unless
// they cannot seek. A file is taken for unchanged while its size and its modification time are.
func FS(fsys fs.FS, o Options) *Site {
	return newSite(o, true, func() (fs.FS, func(), error) { return fsys, func() {}, nil })
}

func newSite(o Options, fixed bool, open func() (fs.FS, func(), error)) *Site {
	if o.Encoded != "" {
		o.Encoded = path.Clean(o.Encoded)
	}
	return &Site{open: open, fixed: fixed, options: o, known: map[string]file{}}
}

// Index returns the text of index.html as it is now, for a server that writes the page itself or checks at its start
// that the tree is there. The error wraps [ErrNoIndex] when it is not.
func (s *Site) Index() ([]byte, error) {
	tree, done, err := s.open()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoIndex, err)
	}
	defer done()
	b, err := fs.ReadFile(tree, index)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %w", ErrNoIndex, err)
	}
	return b, err
}

// ServeHTTP answers the page at /, the files of the tree at their paths, and a folder that holds an index.html with
// that file, at the path that ends in a slash. See [Options.Routes] for the paths that name no file.
func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !readOnly(w, r) {
		return
	}
	tree, done, err := s.open()
	if err != nil {
		refuse(w, http.StatusServiceUnavailable, ErrNoIndex.Error())
		return
	}
	defer done()
	name := strings.TrimPrefix(r.URL.Path, "/")
	folder := strings.TrimSuffix(name, "/")
	if name != "" && !s.public(tree, folder) {
		notFound(w)
		return
	}
	found := name
	if name == "" || folder != name {
		found = path.Join(folder, index)
	}
	switch {
	case s.serve(w, r, tree, found):
	case found == name && regular(tree, path.Join(name, index)):
		// The page's own links are relative to its folder, so its address ends in a slash.
		to := url.URL{Path: "./" + path.Base(name) + "/", RawQuery: r.URL.RawQuery}
		w.Header().Set("Location", to.String())
		w.WriteHeader(http.StatusMovedPermanently)
	case name != "" && (!s.options.Routes || strings.Contains(path.Base(folder), ".")):
		notFound(w)
	case s.serve(w, r, tree, index):
	default:
		refuse(w, http.StatusServiceUnavailable, ErrNoIndex.Error())
	}
}

// File answers the file name of the tree, a path without a leading slash, for a server that routes for itself. A name
// that is missing, a folder, hidden (a segment starts with a dot) or a compressed file's is a 404, and a method other
// than GET and HEAD is a 405.
func (s *Site) File(w http.ResponseWriter, r *http.Request, name string) {
	if !readOnly(w, r) {
		return
	}
	tree, done, err := s.open()
	if err != nil {
		notFound(w)
		return
	}
	defer done()
	if !s.public(tree, name) || !s.serve(w, r, tree, name) {
		notFound(w)
	}
}

// public reports whether name may be asked for: a plain path of the tree without a hidden segment, and not the address
// of a compressed file.
func (s *Site) public(tree fs.FS, name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	for segment := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(segment, ".") {
			return false
		}
	}
	if dir := s.options.Encoded; dir != "" {
		return name != dir && !strings.HasPrefix(name, dir+"/")
	}
	for _, c := range codings {
		if original, ok := strings.CutSuffix(name, c.suffix); ok && regular(tree, original) {
			return false
		}
	}
	return true
}

// serve answers the file name of tree, and reports false, with nothing written, when there is none.
func (s *Site) serve(w http.ResponseWriter, r *http.Request, tree fs.FS, name string) bool {
	content, info, ok := openFile(tree, name)
	if !ok {
		return false
	}
	defer content.Close()
	body, ok := content.(io.ReadSeeker)
	if !ok { // an fs.FS whose files cannot seek, as those of a zip archive
		b, err := io.ReadAll(content)
		if err != nil {
			return false
		}
		body = bytes.NewReader(b)
	}
	ctype := ContentType(name)
	known, err := s.remember(name, info, ctype, body)
	if err != nil {
		return false
	}
	h, size, tag := w.Header(), info.Size(), known.tag
	if compressible(ctype) {
		if !slices.Contains(h.Values("Vary"), "Accept-Encoding") {
			h.Add("Vary", "Accept-Encoding")
		}
		encoded, c, ok := s.encoded(tree, name, r.Header.Values("Accept-Encoding"))
		if !ok {
			refuse(w, http.StatusNotAcceptable, "no acceptable encoding")
			return true
		}
		if encoded != nil {
			defer encoded.Close()
			body, size, tag = encoded, encoded.size, tag+"-"+c.suffix[1:]
			h.Set("Content-Encoding", c.name)
		}
	}
	if h.Get("Content-Type") == "" {
		h.Set("Content-Type", ctype)
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", `"`+tag+`"`)
	if h.Get("Cache-Control") == "" {
		h.Set("Cache-Control", CacheControl(name))
	}
	if known.policy != "" && h.Get("Content-Security-Policy") == "" {
		h.Set("Content-Security-Policy", known.policy)
	}
	// ServeContent leaves the length of an encoded answer out. It keeps one that is set, also on the 412 without a
	// body that only these two headers can bring.
	if r.Header.Get("If-Match") == "" && r.Header.Get("If-Unmodified-Since") == "" {
		h.Set("Content-Length", strconv.FormatInt(size, 10))
	}
	if _, ok := w.(io.ReaderFrom); !ok {
		w = pooled{w}
	}
	http.ServeContent(w, r, name, info.ModTime(), body)
	return true
}

// pooled copies a file to a ResponseWriter that cannot do so itself, as Echo's Response, through a buffer that the
// requests share. Without it each answer would allocate one.
type pooled struct{ http.ResponseWriter }

var buffers = sync.Pool{New: func() any { b := make([]byte, 32<<10); return &b }}

func (p pooled) ReadFrom(r io.Reader) (int64, error) {
	buf := buffers.Get().(*[]byte)
	defer buffers.Put(buf)
	return io.CopyBuffer(struct{ io.Writer }{p.ResponseWriter}, r, *buf)
}

// remember returns the tag and the policy of a file, from its content the first time and whenever it has changed.
func (s *Site) remember(name string, info fs.FileInfo, ctype string, body io.ReadSeeker) (file, error) {
	s.mu.Lock()
	known, ok := s.known[name]
	s.mu.Unlock()
	if ok && known.info.Size() == info.Size() && known.info.ModTime().Equal(info.ModTime()) &&
		(s.fixed || os.SameFile(known.info, info)) {
		return known, nil
	}
	known = file{info: info}
	sum := sha256.New()
	if s.options.Policy != nil && strings.HasPrefix(ctype, "text/html") {
		html, err := io.ReadAll(body)
		if err != nil {
			return file{}, err
		}
		sum.Write(html)
		known.policy = s.options.Policy(html)
	} else if _, err := io.Copy(sum, body); err != nil {
		return file{}, err
	}
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return file{}, err
	}
	known.tag = hex.EncodeToString(sum.Sum(nil)[:16])
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.known) >= maxKnown {
		clear(s.known)
	}
	s.known[name] = known
	return known, nil
}

// openFile opens the regular file name of tree.
func openFile(tree fs.FS, name string) (fs.File, fs.FileInfo, bool) {
	f, err := tree.Open(name)
	if err != nil {
		return nil, nil, false
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, false
	}
	return f, info, true
}

// regular reports whether name is a regular file of tree.
func regular(tree fs.FS, name string) bool {
	info, err := fs.Stat(tree, name)
	return err == nil && info.Mode().IsRegular()
}

// readOnly answers 405 to a method that a file does not have.
func readOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	w.Header().Set("Allow", "GET, HEAD")
	refuse(w, http.StatusMethodNotAllowed, "method not allowed")
	return false
}

func notFound(w http.ResponseWriter) { refuse(w, http.StatusNotFound, "not found") }

// refuse answers one line of text that nothing may cache.
func refuse(w http.ResponseWriter, status int, reason string) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, reason+"\n")
}
