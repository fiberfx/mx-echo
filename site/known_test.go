// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site

import (
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"
)

// A server that runs through many publish steps does not remember every file it ever served.
func TestWhatASiteRemembersIsBounded(t *testing.T) {
	tree := fstest.MapFS{}
	s := FS(tree, Options{})
	for i := range maxKnown + 10 {
		name := fmt.Sprintf("assets/%d.js", i)
		tree[name] = &fstest.MapFile{Data: []byte(name)}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "/"+name, nil))
		if w.Code != 200 || w.Body.String() != name {
			t.Fatalf("%s = %d %q", name, w.Code, w.Body)
		}
	}
	if len(s.known) != maxKnown { // and a new one costs one old one, not all
		t.Errorf("%d files are remembered, the bound is %d", len(s.known), maxKnown)
	}
}

// tagOf asks for the page once, and reports whether its tag was remembered.
func tagOf(t *testing.T, s *Site) (tag string, remembered bool) {
	t.Helper()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("HEAD", "/", nil))
	if w.Code != 200 {
		t.Fatalf("GET / = %d", w.Code)
	}
	return w.Header().Get("ETag"), s.known[index].info != nil
}

// rewrite puts another text of the same length into a file. Where the system says when a file changed, the file keeps its
// modification time, and only that tells the two apart.
func rewrite(t *testing.T, file, text string, before fs.FileInfo) {
	t.Helper()
	for {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
			if err := os.Chtimes(file, before.ModTime(), before.ModTime()); err != nil {
				t.Fatal(err)
			}
		}
		if after, err := os.Stat(file); err != nil || !changed(after).Equal(changed(before)) {
			return
		}
	}
}

// A client that reads slowly holds the file it reads and not the directory.
func TestTheTreeIsClosedBeforeTheAnswer(t *testing.T) {
	closed := false
	s := FS(fstest.MapFS{index: {Data: []byte("page")}}, Options{})
	open := s.open
	s.open = func() (fs.FS, func(), error) {
		tree, done, err := open()
		closed = false
		return tree, func() { closed = true; done() }, err
	}
	file := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.File(w, r, index) })
	for _, h := range []http.Handler{s, file} {
		h.ServeHTTP(writes(func() {
			if !closed {
				t.Error("the tree is open while the file is sent")
			}
		}), httptest.NewRequest("GET", "/", nil))
	}
}

// writes is a ResponseWriter that calls a function at each write.
type writes func()

func (w writes) Header() http.Header         { return http.Header{} }
func (w writes) Write(b []byte) (int, error) { w(); return len(b), nil }
func (w writes) WriteHeader(int)             {}

// The clock of a bubble starts in the year 2000, before the file was written.
func TestATagIsRememberedOnceTheFileIsSettled(t *testing.T) {
	page := filepath.Join(t.TempDir(), index)
	if err := os.WriteFile(page, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(page)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		s := Dir(filepath.Dir(page), Options{})
		time.Sleep(time.Until(changed(info)) + settled - time.Millisecond)
		if _, remembered := tagOf(t, s); remembered {
			t.Error("the tag of a file that has just changed is remembered")
		}
		time.Sleep(time.Millisecond)
		first, remembered := tagOf(t, s)
		if !remembered {
			t.Error("the tag of a settled file is not remembered")
		}
		s.known[index].tag = "kept"
		if tag, _ := tagOf(t, s); tag != `"kept"` {
			t.Errorf("a settled file was read again: %s", tag)
		}
		rewrite(t, page, "two", info)
		if tag, _ := tagOf(t, s); tag == `"kept"` || tag == first {
			t.Errorf("after an edit the tag is %s", tag)
		}
	})
}

// slowFS makes each read take a while and counts the files that are read.
type slowFS struct {
	fs.FS
	read *atomic.Int32
}

type slowFile struct {
	fs.File
	read *atomic.Int32
}

func (s slowFS) Open(name string) (fs.File, error) {
	f, err := s.FS.Open(name)
	return &slowFile{f, s.read}, err
}

func (f *slowFile) Read(b []byte) (int, error) {
	n, err := f.File.Read(b)
	if n > 0 {
		f.read.Add(1)
		time.Sleep(20 * time.Millisecond)
	}
	return n, err
}

func (f *slowFile) Seek(offset int64, whence int) (int64, error) {
	return f.File.(interface {
		Seek(int64, int) (int64, error)
	}).Seek(offset, whence)
}

func TestRequestsAtOnceReadAFileOnce(t *testing.T) {
	var read atomic.Int32
	s := FS(slowFS{fstest.MapFS{index: {Data: []byte("page")}}, &read}, Options{})
	var all sync.WaitGroup
	for range 20 {
		all.Go(func() { s.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("HEAD", "/", nil)) })
	}
	all.Wait()
	if n := read.Load(); n != 1 {
		t.Errorf("20 requests at once read the file %d times", n)
	}
}
