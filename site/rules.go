// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site

import (
	"crypto/sha256"
	"encoding/base64"
	"path"
	"regexp"
	"slices"
	"strings"
)

// The three cache rules.
const (
	cachePage   = "no-cache"
	cacheHashed = "public, max-age=31536000, immutable"
	cacheShort  = "public, max-age=60"
)

// hashedName matches assets/<stem>-<hash>.<ext> as a bundler writes it. The hash is 8 characters: base64url for a
// script ("CSqQ-_HI"), hexadecimal for a style ("d1093da8").
var hashedName = regexp.MustCompile(`^assets/(?:.+/)?[^/]+-([A-Za-z0-9_-]{8})\.[a-z0-9]+$`)

// CacheControl returns the cache rule of the file name of a tree. A page (.html) is asked for again each time, and its
// ETag makes that a 304. A file below assets/ whose name holds the hash of its content is kept for a year. Any other
// file is kept for a minute.
//
// A handler that set a Cache-Control before it calls a [Site] keeps its own.
func CacheControl(name string) string {
	if strings.HasPrefix(ContentType(name), "text/html") {
		return cachePage
	}
	if m := hashedName.FindStringSubmatch(name); m != nil {
		// The last 8 characters may be a word, as in DMSans-Standard.woff2. A hash has a digit, "-", "_" or a capital
		// after its first letter; one that has none gets the short rule, the safe side.
		if hash := m[1]; strings.ContainsAny(hash, "0123456789-_") || hash[1:] != strings.ToLower(hash[1:]) {
			return cacheHashed
		}
	}
	return cacheShort
}

// contentTypes holds what a built tree holds. The table of package mime is not asked: it differs between machines.
var contentTypes = map[string]string{
	".avif":        "image/avif",
	".css":         "text/css; charset=utf-8",
	".csv":         "text/csv; charset=utf-8",
	".gif":         "image/gif",
	".gz":          "application/gzip",
	".htm":         "text/html; charset=utf-8",
	".html":        "text/html; charset=utf-8",
	".ico":         "image/x-icon",
	".jpeg":        "image/jpeg",
	".jpg":         "image/jpeg",
	".js":          "text/javascript; charset=utf-8",
	".json":        "application/json",
	".map":         "application/json",
	".md":          "text/markdown; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".mp4":         "video/mp4",
	".otf":         "font/otf",
	".pdf":         "application/pdf",
	".png":         "image/png",
	".svg":         "image/svg+xml",
	".ttf":         "font/ttf",
	".txt":         "text/plain; charset=utf-8",
	".wasm":        "application/wasm",
	".webm":        "video/webm",
	".webmanifest": "application/manifest+json",
	".webp":        "image/webp",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".xml":         "application/xml; charset=utf-8",
	".zip":         "application/zip",
}

// ContentType returns the type of a file from the extension of its name, the same on every machine, and
// application/octet-stream for one it does not know. A handler that set a Content-Type before it calls a [Site] keeps
// its own.
func ContentType(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if t, ok := contentTypes[ext]; ok {
		return t
	}
	return "application/octet-stream"
}

// compressible reports whether files of the type are worth a compressed copy.
func compressible(ctype string) bool {
	ctype, _, _ = strings.Cut(ctype, ";")
	return strings.HasPrefix(ctype, "text/") || strings.HasSuffix(ctype, "json") || strings.HasSuffix(ctype, "xml") ||
		ctype == "application/wasm" || ctype == "font/ttf"
}

var (
	scriptElement = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	srcAttribute  = regexp.MustCompile(`(?i)(^|\s)src\s*=`)
	lineEnds      = strings.NewReplacer("\r\n", "\n", "\r", "\n")
)

// Policy returns a Content-Security-Policy for the page html. Scripts come from the page's own origin, and an inline
// script runs only when html holds it: the policy names each by its SHA-256. The directives follow as they are, such as
// "style-src 'self'" or "img-src 'self' https://images.example"; what none of them names comes from the page's own
// origin. The policy ends with base-uri 'self', object-src 'none' and frame-ancestors 'self'.
//
// It suits [Options.Policy], alone or in a function that adds directives:
//
//	site.Options{Policy: func(html []byte) string { return site.Policy(html, "connect-src 'self' https://api.example") }}
func Policy(html []byte, directives ...string) string {
	scripts := []string{"script-src 'self'"}
	for _, m := range scriptElement.FindAllSubmatch(html, -1) {
		if srcAttribute.Match(m[1]) {
			continue
		}
		// A browser hashes the text it parsed, and the parser turns every line end into \n.
		sum := sha256.Sum256([]byte(lineEnds.Replace(string(m[2]))))
		if source := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; !slices.Contains(scripts, source) {
			scripts = append(scripts, source)
		}
	}
	policy := append([]string{"default-src 'self'", strings.Join(scripts, " ")}, directives...)
	return strings.Join(append(policy, "base-uri 'self'", "object-src 'none'", "frame-ancestors 'self'"), "; ")
}
