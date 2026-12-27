// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site_test

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"code.jonnify.com/mx-echo/v7/site"
)

func source(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func TestPolicy(t *testing.T) {
	const end = "; base-uri 'self'; object-src 'none'; frame-ancestors 'self'"
	for _, tc := range []struct {
		name, html string
		directives []string
		want       string
	}{
		{"no script", "<p>text</p>", nil, "default-src 'self'; script-src 'self'" + end},
		{"a file", `<script type="module" src="/a.js"></script>`, nil, "default-src 'self'; script-src 'self'" + end},
		{"one inline", "<script>a()</script >", nil, "default-src 'self'; script-src 'self' " + source("a()") + end},
		{"an import map beside a file", "<SCRIPT type=importmap>\n{}\n</SCRIPT><script src='/a.js'></script>", nil,
			"default-src 'self'; script-src 'self' " + source("\n{}\n") + end},
		{"the same twice", "<script>a()</script><script>b()</script><script>a()</script>", nil,
			"default-src 'self'; script-src 'self' " + source("a()") + " " + source("b()") + end},
		{"data-src is no src", `<script data-src="x">a()</script>`, nil, "default-src 'self'; script-src 'self' " + source("a()") + end},
		{"line ends", "<script>a()\r\nb()\rc()</script>", nil, "default-src 'self'; script-src 'self' " + source("a()\nb()\nc()") + end},
		{"directives", "", []string{"style-src 'self'", "img-src *"}, "default-src 'self'; script-src 'self'; style-src 'self'; img-src *" + end},
	} {
		if got := site.Policy([]byte(tc.html), tc.directives...); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
}

func TestPolicyIsSentWithPagesOnly(t *testing.T) {
	tree := fstest.MapFS{
		"index.html": {Data: []byte("<script>a()</script>")}, "docs/index.html": {Data: []byte("<script>b()</script>")}, "a.js": {Data: []byte("a()")},
	}
	s := site.FS(tree, site.Options{Routes: true, Policy: func(html []byte) string { return site.Policy(html, "img-src 'none'") }})
	for target, want := range map[string]string{"/": source("a()"), "/settings": source("a()"), "/docs/": source("b()"), "/a.js": "", "/b.js": ""} {
		res, _ := ask(t, s, "GET", target)
		got := res.Header.Get("Content-Security-Policy")
		if want == "" && got != "" || want != "" && (!strings.Contains(got, want) || !strings.Contains(got, "img-src 'none'")) {
			t.Errorf("GET %s: policy %q, want it to hold %q", target, got, want)
		}
	}
	if res, _ := ask(t, site.FS(tree, site.Options{}), "GET", "/"); res.Header.Values("Content-Security-Policy") != nil {
		t.Errorf("a policy nobody asked for: %q", res.Header.Values("Content-Security-Policy"))
	}
	own := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		s.ServeHTTP(w, r)
	})
	if res, _ := ask(t, own, "GET", "/"); res.Header.Get("Content-Security-Policy") != "default-src 'none'" {
		t.Errorf("the handler's own policy was replaced by %q", res.Header.Get("Content-Security-Policy"))
	}
}
