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
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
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

	// Policy returns the Content-Security-Policy of an HTML file of the tree from its text. Nil sends none. The
	// function [Policy] makes one that admits the page's own inline scripts.
	Policy func(html []byte) string
}

// Site serves one built tree. Make one with [Dir] or [FS]. It is safe for concurrent use.
type Site struct {
	open    func() (tree fs.FS, done func(), err error)
	fixed   bool // the files carry no identity of their own, as those of an embed.FS
	options Options

	mu    sync.Mutex
	known map[string]*file
}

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
// they cannot seek. A file is taken for unchanged while its size and its times are.
func FS(fsys fs.FS, o Options) *Site {
	return newSite(o, true, func() (fs.FS, func(), error) { return fsys, func() {}, nil })
}

func newSite(o Options, fixed bool, open func() (fs.FS, func(), error)) *Site {
	o.Encoded = path.Clean("/" + o.Encoded)[1:] // a folder of the tree, whatever was written
	return &Site{open: open, fixed: fixed, options: o, known: map[string]*file{}}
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
	a, err := s.route(tree, r)
	done() // before the file is sent: a client that reads slowly holds no more than that file
	switch {
	case errors.Is(err, errFolder):
		// The page's own links are relative to its folder, so its address ends in a slash.
		address := r.URL.EscapedPath()
		to := "./" + address[strings.LastIndexByte(address, '/')+1:] + "/"
		if r.URL.RawQuery != "" {
			to += "?" + r.URL.RawQuery
		}
		w.Header().Set("Location", to)
		w.WriteHeader(http.StatusMovedPermanently)
	case errors.Is(err, ErrNoIndex):
		refuse(w, http.StatusServiceUnavailable, ErrNoIndex.Error())
	default:
		send(w, r, a, err)
	}
}

// route finds what the path of a request is answered with. Its error is one of lookup's, errFolder for a folder that
// is asked for without its slash, or ErrNoIndex.
func (s *Site) route(tree fs.FS, r *http.Request) (answer, error) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	folder := strings.TrimSuffix(name, "/")
	if name != "" && !s.public(tree, folder) {
		return answer{}, errMissing
	}
	found := name
	if name == "" || folder != name {
		found = path.Join(folder, index)
	}
	a, err := s.lookup(tree, found, r)
	switch {
	case !errors.Is(err, errMissing):
		return a, err
	case found == name && regular(tree, path.Join(name, index)):
		return answer{}, errFolder
	case name != "" && (!s.options.Routes || strings.Contains(path.Base(folder), ".")):
		return answer{}, errMissing
	}
	if a, err = s.lookup(tree, index, r); errors.Is(err, errMissing) {
		err = ErrNoIndex
	}
	return a, err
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
	a, err := answer{}, errMissing
	if s.public(tree, name) {
		a, err = s.lookup(tree, name, r)
	}
	done()
	send(w, r, a, err)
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
		// data.tar.gz beside data.tar is a file of its own: nothing answers data.tar with it.
		if original, ok := strings.CutSuffix(name, c.suffix); ok && compressible(ContentType(original)) && regular(tree, original) {
			return false
		}
	}
	return true
}

// What a path may be instead of a file.
var (
	errMissing       = errors.New("not found")
	errNotAcceptable = errors.New("no acceptable encoding")
	errFolder        = errors.New("a folder")
)

// answer is an open file and what the headers say of it.
type answer struct {
	name   string // the original's
	body   opened // the original, or its compressed file
	coding coding // of the body, none for the original
	tag    string
	policy string
}

// lookup opens what answers the file name of tree: the file, or the compressed file that the client likes better. The
// caller closes its body. The error is errMissing or errNotAcceptable.
func (s *Site) lookup(tree fs.FS, name string, r *http.Request) (answer, error) {
	original, ok := openFile(tree, name)
	if !ok {
		return answer{}, errMissing
	}
	a, tagged := answer{name: name, body: original}, name
	if compressible(ContentType(name)) {
		encoded, c, ok := s.encoded(tree, name, r.Header.Values("Accept-Encoding"))
		if !ok {
			original.Close()
			return answer{name: name}, errNotAcceptable
		}
		if c != (coding{}) {
			defer original.Close()
			a.body, a.coding, tagged = encoded, c, s.encodedName(name, c)
			if s.policed(name) {
				_, policy, err := s.remember(name, original)
				if err != nil {
					encoded.Close()
					return answer{}, errMissing
				}
				a.policy = policy
			}
		}
	}
	// The tag is of the bytes that are sent, so a compressed file that is replaced after its original has a new one.
	tag, policy, err := s.remember(tagged, a.body)
	if err != nil {
		a.body.Close()
		return answer{}, errMissing
	}
	if a.tag = tag; a.coding == (coding{}) {
		a.policy = policy
	} else {
		a.tag += "-" + a.coding.suffix[1:]
	}
	return a, nil
}

// send writes what lookup found.
func send(w http.ResponseWriter, r *http.Request, a answer, err error) {
	h, ctype := w.Header(), ContentType(a.name)
	if !errors.Is(err, errMissing) && compressible(ctype) && !slices.Contains(h.Values("Vary"), "Accept-Encoding") {
		h.Add("Vary", "Accept-Encoding")
	}
	switch {
	case errors.Is(err, errNotAcceptable):
		refuse(w, http.StatusNotAcceptable, err.Error())
		return
	case err != nil:
		notFound(w)
		return
	}
	defer a.body.Close()
	if a.coding.name != "" {
		h.Set("Content-Encoding", a.coding.name)
	}
	if h.Get("Content-Type") == "" {
		h.Set("Content-Type", ctype)
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", `"`+a.tag+`"`)
	if h.Get("Cache-Control") == "" {
		h.Set("Cache-Control", CacheControl(a.name))
	}
	if a.policy != "" && h.Get("Content-Security-Policy") == "" {
		h.Set("Content-Security-Policy", a.policy)
	}
	// ServeContent leaves the length of an encoded answer out. It keeps one that is set, also on the 412 without a
	// body that only these two headers can bring.
	if r.Header.Get("If-Match") == "" && r.Header.Get("If-Unmodified-Since") == "" {
		h.Set("Content-Length", strconv.FormatInt(a.body.info.Size(), 10))
	}
	if _, ok := w.(io.ReaderFrom); !ok {
		w = pooled{w}
	}
	http.ServeContent(w, r, a.name, a.body.info.ModTime(), a.body)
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

// opened is an open regular file.
type opened struct {
	io.ReadSeeker
	io.Closer
	info fs.FileInfo
}

// openFile opens the regular file name of tree.
func openFile(tree fs.FS, name string) (opened, bool) {
	f, err := tree.Open(name)
	if err != nil {
		return opened{}, false
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return opened{}, false
	}
	if body, ok := f.(io.ReadSeeker); ok {
		return opened{body, f, info}, true
	}
	// An fs.FS whose files cannot seek, as those of a zip archive.
	b, err := io.ReadAll(f)
	if err != nil {
		f.Close()
		return opened{}, false
	}
	return opened{bytes.NewReader(b), f, info}, true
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
