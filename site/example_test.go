// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing/fstest"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/site"
)

// dist is a tree as `mx build --bundle` writes it.
var dist = fstest.MapFS{
	"index.html":                 {Data: []byte(`<script type="module" src="/assets/main-CSqQ-_HI.js"></script>`)},
	"assets/main-CSqQ-_HI.js":    {Data: []byte("start()")},
	"assets/main-CSqQ-_HI.js.br": {Data: []byte("(brotli)")},
}

func show(h http.Handler, path string) {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("Accept-Encoding", "gzip, br")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	fmt.Println(path, w.Code, w.Header().Get("Content-Encoding"), w.Header().Get("Cache-Control"))
}

func Example() {
	mux := http.NewServeMux()
	mux.Handle("/", site.FS(dist, site.Options{Routes: true}))
	for _, path := range []string{"/", "/settings/profile", "/assets/main-CSqQ-_HI.js", "/assets/gone.js"} {
		show(mux, path)
	}
	// Output:
	// / 200  no-cache
	// /settings/profile 200  no-cache
	// /assets/main-CSqQ-_HI.js 200 br public, max-age=31536000, immutable
	// /assets/gone.js 404  no-store
}

// An Echo that routes for itself asks for one file at a time.
func ExampleSite_File() {
	page := site.FS(dist, site.Options{})
	e := echo.New()
	e.GET("/static/*", func(c *echo.Context) error {
		page.File(c.Response(), c.Request(), "assets/"+c.Param("*"))
		return nil
	})
	show(e, "/static/main-CSqQ-_HI.js")
	// Output: /static/main-CSqQ-_HI.js 200 br public, max-age=31536000, immutable
}
