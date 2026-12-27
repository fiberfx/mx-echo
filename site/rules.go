// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site

import (
	"path"
	"regexp"
	"strings"
)

// The three cache rules.
const (
	cachePage   = "no-cache"
	cacheHashed = "public, max-age=31536000, immutable"
	cacheShort  = "public, max-age=60"
)

// hashedName matches assets/<stem>-<hash>.<ext> as a bundler writes it. The hash is 8 characters: base64url for a
// script ("CSqQ-_HI"), hexadecimal for a style, a font or an image ("d1093da8").
var hashedName = regexp.MustCompile(`^assets/(?:.+/)?[^/]+-([A-Za-z0-9_-]{8})\.([a-z0-9]+)$`)

var (
	hexadecimal = regexp.MustCompile(`^[0-9a-f]{8}$`)
	// words matches 8 characters that a person may have written: words, joined or not, and a number after them, such
	// as SemiBold, Bold-700 and Chapter1.
	words = regexp.MustCompile(`^(?:[-_]?[A-Z]?[a-z]+)*[-_]?[0-9]*$`)
)

const digits, lower, upper = "0123456789", "abcdefghijklmnopqrstuvwxyz", "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// hashed reports whether the name holds the hash of the file's content. A name that is taken for hashed and is not
// leaves browsers with an old file for a year, and one that is missed costs a 304 a minute, so a doubtful one is not
// hashed: arrow-up, 20261227 and 1280x720 are 8 characters too.
func hashed(name string) bool {
	m := hashedName.FindStringSubmatch(name)
	if m == nil {
		return false
	}
	hash, ext := m[1], m[2]
	if hexadecimal.MatchString(hash) {
		return strings.ContainsAny(hash, digits) && strings.ContainsAny(hash, lower)
	}
	switch ext {
	case "js", "mjs", "css":
		return strings.ContainsAny(hash, upper) && strings.ContainsAny(hash, lower) && !words.MatchString(hash)
	}
	return false
}

// CacheControl returns the cache rule of the file name of a tree. A page (.html) is asked for again each time, and its
// ETag makes that a 304. A file below assets/ whose name ends in the hash of its content, as in main-CSqQ-_HI.js or
// Inter-Bold-d1093da8.woff2, is kept for a year: 8 hexadecimal digits in any name, or 8 base64url characters in the name
// of a script or a style. Any other file is kept for a minute, and so is a hash that could be a word or a number.
//
// A handler that set a Cache-Control before it calls a [Site] keeps its own.
func CacheControl(name string) string {
	switch {
	case strings.HasPrefix(ContentType(name), "text/html"):
		return cachePage
	case hashed(name):
		return cacheHashed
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
