// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site_test

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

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
		{"directives of its own", "<script>a()</script>", []string{"Script-Src 'self' https://x.example", "default-src 'none'; img-src *", "frame-ancestors *", ""},
			"default-src 'none'; Script-Src 'self' https://x.example " + source("a()") + "; img-src *; base-uri 'self'; object-src 'none'; frame-ancestors *"},
		{"a directive over lines", "<script>a()</script>", []string{"img-src 'self'\n\t https://images.example", "script-src\t'self' https://x.example;\n"},
			"default-src 'self'; script-src 'self' https://x.example " + source("a()") + "; img-src 'self' https://images.example" + end},
		{"a tag that never ends", "<script>a()</script><a b=c", nil, "default-src 'self'; script-src 'self' " + source("a()") + end},
		{"line ends", "<script>a()\r\nb()\rc()</script>", nil, "default-src 'self'; script-src 'self' " + source("a()\nb()\nc()") + end},
		{"a comment", "<!-- the <script> below --><script>a()</script><!--><script>b()</script><!-- --!><script>c()</script>", nil,
			"default-src 'self'; script-src 'self' " + source("a()") + " " + source("b()") + " " + source("c()") + end},
		{"a script in a comment", "<!-- > <script>no()</script> --><script>a()</script>", nil, "default-src 'self'; script-src 'self' " + source("a()") + end},
		{"an end tag with a value", `</p title="><script>no()</script>"><script>a()</script>`, nil, "default-src 'self'; script-src 'self' " + source("a()") + end},
		{"a tag in a value", `<p title="<script>"><script data-x="a>b" data-y=' src=c'>a()</script>`, nil, "default-src 'self'; script-src 'self' " + source("a()") + end},
		{"a tag in text", "<title><script></title><style>/* <script> */</style><script-loader></script-loader>1 < 2 <3<script>a()</script>", nil,
			"default-src 'self'; script-src 'self' " + source("a()") + end},
		{"a src without a value", "<script src>a()</script><script async src=b.js>b()</script>", nil, "default-src 'self'; script-src 'self'" + end},
		{"an end tag of another name", "<script>a('</scripts>')</script\n>", nil, "default-src 'self'; script-src 'self' " + source("a('</scripts>')") + end},
		{"a script that writes one", "<script><!-- w('<script>x()</script>') --></script><p>", nil,
			"default-src 'self'; script-src 'self' " + source("<!-- w('<script>x()</script>') -->") + end},
		{"a script that never ends", "<script>a()", nil, "default-src 'self'; script-src 'self'" + end},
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
	tree["index.html.br"] = &fstest.MapFile{Data: []byte("BR")}
	if res, body := ask(t, s, "GET", "/", "Accept-Encoding", "br"); body != "BR" || !strings.Contains(res.Header.Get("Content-Security-Policy"), source("a()")) {
		t.Errorf("the compressed page %q has the policy %q", body, res.Header.Get("Content-Security-Policy"))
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

// A page as large as these is read once per change, while the other requests for it wait.
func TestPolicyTakesTimeByTheLength(t *testing.T) {
	var scripts strings.Builder
	for i := range 20_000 {
		fmt.Fprintf(&scripts, "<script>f(%d)</script>", i)
	}
	for name, page := range map[string]string{
		"values without an end": "<a " + strings.Repeat("a=", 250_000),
		"scripts":               scripts.String(),
		"comments":              strings.Repeat("<!--", 100_000) + strings.Repeat("--!", 100_000),
		"open tags":             strings.Repeat("<", 250_000) + strings.Repeat("<a", 250_000),
		"end tags in a script":  "<script>" + strings.Repeat("</script", 60_000),
	} {
		start := time.Now()
		site.Policy([]byte(page))
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%s: %d bytes took %v", name, len(page), took)
		}
	}
}
