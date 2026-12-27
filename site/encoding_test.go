// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site_test

import (
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"code.jonnify.com/mx-echo/v7/site"
)

func TestEncodings(t *testing.T) {
	big := strings.Repeat("b", 100_000) // the server would not find the length of this one by itself
	beside := fstest.MapFS{
		"index.html": {Data: []byte("page")}, "index.html.br": {Data: []byte("PAGE BR")},
		"a.js": {Data: []byte("script")}, "a.js.br": {Data: []byte("BR")}, "a.js.gz": {Data: []byte("GZIP")},
		"only.css": {Data: []byte("css")}, "only.css.gz": {Data: []byte("GZIP")},
		"b.png": {Data: []byte("png")}, "b.png.br": {Data: []byte("BR")},
		"orphan.js.br": {Data: []byte("BR")},
		"big.js":       {Data: []byte("big")}, "big.js.br": {Data: []byte(big)},
	}
	apart := fstest.MapFS{}
	for name, file := range beside {
		if name[len(name)-3:] == ".br" || name[len(name)-3:] == ".gz" {
			name = "packed/" + name
		}
		apart[name] = file
	}
	for layout, s := range map[string]*site.Site{
		"beside": site.FS(beside, site.Options{}), "apart": site.FS(apart, site.Options{Encoded: "packed/"}),
	} {
		for _, tc := range []struct{ target, accept, coding, body string }{
			{"/a.js", "br, gzip", "br", "BR"},
			{"/a.js", "gzip, br", "br", "BR"},
			{"/a.js", "gzip, br;q=0.2", "gzip", "GZIP"},
			{"/a.js", "gzip ; q=0.5 , br ; q=0.5", "br", "BR"},
			{"/a.js", "br;q=0, *;q=1", "gzip", "GZIP"},
			{"/a.js", "*", "br", "BR"},
			{"/a.js", "BR;Q=1", "br", "BR"},
			{"/a.js", "gzip;q=0, br;q=0", "", "script"},
			{"/a.js", "br;q=nonsense, gzip;q=7", "", "script"},
			{"/a.js", "br;q=NaN", "", "script"},
			{"/a.js", "identity, gzip;q=0.5", "", "script"},
			{"/a.js", "identity;q=0.5, gzip", "gzip", "GZIP"},
			{"/a.js", "identity;q=0, gzip", "gzip", "GZIP"},
			{"/a.js", "deflate, zstd", "", "script"},
			{"/a.js", "", "", "script"},
			{"/only.css", "br, gzip", "gzip", "GZIP"},
			{"/only.css", "br", "", "css"},
			{"/", "br", "br", "PAGE BR"},
			{"/b.png", "br", "", "png"},
			{"/big.js", "br", "br", big},
		} {
			res, body := ask(t, s, "GET", tc.target, "Accept-Encoding", tc.accept)
			if res.StatusCode != 200 || res.Header.Get("Content-Encoding") != tc.coding || body != tc.body {
				t.Errorf("%s: GET %s for %q = %d %q %q, want %q %q", layout, tc.target, tc.accept, res.StatusCode,
					res.Header.Get("Content-Encoding"), body, tc.coding, tc.body)
			}
			if res.Header.Get("Content-Length") != strconv.Itoa(len(tc.body)) {
				t.Errorf("%s: GET %s for %q: length %q", layout, tc.target, tc.accept, res.Header.Get("Content-Length"))
			}
			if vary := res.Header.Get("Vary"); (vary == "Accept-Encoding") != (tc.target != "/b.png") {
				t.Errorf("%s: GET %s: Vary %q", layout, tc.target, vary)
			}
		}
		for accept, want := range map[string]int{
			"identity;q=0": 406, "*;q=0": 406, "identity;q=0, br;q=0": 406, "*;q=0, identity;q=0.1": 200, "br, *;q=0": 200,
		} {
			target := "/only.css" // it has no .br
			if want == 200 {
				target = "/a.js"
			}
			if res, body := ask(t, s, "GET", target, "Accept-Encoding", accept); res.StatusCode != want {
				t.Errorf("%s: GET %s for %q = %d %q, want %d", layout, target, accept, res.StatusCode, body, want)
			}
		}
		for _, target := range []string{"/orphan.js", "/a.js.br", "/packed/a.js.br", "/packed"} {
			if layout == "beside" && target != "/orphan.js" && target != "/a.js.br" {
				continue
			}
			if res, _ := ask(t, s, "GET", target); res.StatusCode != 404 {
				t.Errorf("%s: GET %s = %d, want 404", layout, target, res.StatusCode)
			}
		}
	}
}
