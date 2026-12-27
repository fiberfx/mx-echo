// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"testing/fstest"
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
	if len(s.known) > maxKnown {
		t.Errorf("%d files are remembered, the bound is %d", len(s.known), maxKnown)
	}
}
