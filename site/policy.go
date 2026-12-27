// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site

import (
	"crypto/sha256"
	"encoding/base64"
	"iter"
	"slices"
	"strings"
)

// lineEnds makes of a script what a browser hashes: its parser turns every line end into \n.
var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// Policy returns a Content-Security-Policy for the page html. Scripts come from the page's own origin, and an inline
// script runs only when html holds it: the policy names each by its SHA-256. What no directive names comes from the
// page's own origin, and the policy ends with base-uri 'self', object-src 'none' and frame-ancestors 'self'.
//
// The directives are added as they are, such as "style-src 'self'" or "img-src 'self' https://images.example". One
// that the policy has already takes its place, and script-src keeps the page's inline scripts beside the sources given.
// Browsers read script-src-elem instead of script-src, so one that is given must name the inline scripts itself.
//
// Call it in a function that [Options.Policy] holds:
//
//	site.Options{Policy: func(html []byte) string { return site.Policy(html, "connect-src 'self' https://api.example") }}
func Policy(html []byte, directives ...string) string {
	first := []string{"default-src 'self'", "script-src 'self'"}
	last := []string{"base-uri 'self'", "object-src 'none'", "frame-ancestors 'self'"}
	var added []string
	for directive := range strings.SplitSeq(strings.Join(directives, ";"), ";") {
		directive = strings.Join(strings.Fields(directive), " ") // HTTP/2 drops a header that holds a line end
		same := func(other string) bool { return strings.EqualFold(directiveName(other), directiveName(directive)) }
		if i := slices.IndexFunc(first, same); i >= 0 {
			first[i] = directive
		} else if i := slices.IndexFunc(last, same); i >= 0 {
			last[i] = directive
		} else if directive != "" {
			added = append(added, directive)
		}
	}
	scripts, seen := []string{first[1]}, map[[sha256.Size]byte]bool{}
	for script := range inlineScripts(string(html)) {
		if sum := sha256.Sum256([]byte(lineEnds.Replace(script))); !seen[sum] {
			seen[sum] = true
			scripts = append(scripts, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
		}
	}
	first[1] = strings.Join(scripts, " ")
	return strings.Join(slices.Concat(first, added, last), "; ")
}

func directiveName(directive string) string {
	name, _, _ := strings.Cut(directive, " ")
	return name
}

// textElements are the elements whose content a browser reads as text up to their own end tag, so that a "<script>" in
// it is none.
var textElements = []string{"script", "style", "title", "textarea", "noscript", "iframe", "xmp", "noembed", "noframes"}

// inlineScripts yields the text of each script element of a page that has no src, as a browser's parser finds them.
func inlineScripts(html string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for {
			_, rest, ok := strings.Cut(html, "<")
			if !ok {
				return
			}
			switch {
			case strings.HasPrefix(rest, "!--"):
				html = afterComment(rest[len("!--"):])
				continue
			case len(rest) > 1 && rest[0] == '/' && isLetter(rest[1]):
				_, _, html = readTag(rest[1:])
				continue
			case rest != "" && strings.IndexByte("!?/", rest[0]) >= 0: // <!doctype html>, and what a browser takes for a comment
				_, html, _ = strings.Cut(rest, ">")
				continue
			case rest == "" || !isLetter(rest[0]):
				html = rest
				continue
			}
			name, src, after := readTag(rest)
			html = after
			if !slices.Contains(textElements, name) {
				continue
			}
			text, after, ok := cutEndTag(html, name)
			if !ok {
				return // the element never ends, and a browser runs no such script
			}
			html = after
			if name == "script" && !src && !yield(text) {
				return
			}
		}
	}
}

// afterComment returns what follows the comment whose text html starts with.
func afterComment(html string) string {
	if strings.HasPrefix(html, ">") || strings.HasPrefix(html, "->") {
		_, html, _ = strings.Cut(html, ">")
		return html
	}
	for i := range len(html) {
		if after, ok := strings.CutPrefix(html[i:], "-->"); ok {
			return after
		}
		if after, ok := strings.CutPrefix(html[i:], "--!>"); ok {
			return after
		}
	}
	return ""
}

const space = " \t\n\f\r"

func isLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }

// readTag reads the tag that html begins with, after its "<" or "</": the element's name, whether it has a src, and
// what follows the tag. A ">" inside a quoted value does not end it.
func readTag(html string) (name string, src bool, after string) {
	end := strings.IndexAny(html, space+"/>")
	if end < 0 {
		return "", false, ""
	}
	name, html = strings.ToLower(html[:end]), html[end:]
	for {
		html = strings.TrimLeft(html, space+"/")
		if html == "" || html[0] == '>' {
			return name, src, strings.TrimPrefix(html, ">")
		}
		end := 1 + strings.IndexAny(html[1:], space+"/>=") // a name may start with "="
		if end == 0 {
			return name, src, ""
		}
		src = src || strings.EqualFold(html[:end], "src")
		html = strings.TrimLeft(html[end:], space)
		value, ok := strings.CutPrefix(html, "=")
		if !ok {
			continue
		}
		switch value = strings.TrimLeft(value, space); {
		case value == "":
			return name, src, ""
		case value[0] == '"' || value[0] == '\'':
			_, html, _ = strings.Cut(value[1:], value[:1])
		default:
			end := strings.IndexAny(value, space+">")
			if end < 0 {
				return name, src, ""
			}
			html = value[end:]
		}
	}
}

// cutEndTag returns the text before the end tag of the element name, and what follows that tag.
func cutEndTag(html, name string) (text, after string, ok bool) {
	// In a script, a "<script" after a "<!--" opens an inner one, whose end tag is text too, until the "-->".
	comment, inner := false, false
	for i := range len(html) {
		rest := html[i:]
		switch {
		case isTag(rest, "</", name):
			if inner {
				inner = false
				continue
			}
			_, _, after = readTag(rest[len("</"):])
			return html[:i], after, true
		case name != "script":
		case strings.HasPrefix(rest, "<!--"):
			comment = true
		case strings.HasPrefix(rest, "-->"):
			comment, inner = false, false
		case comment && isTag(rest, "<", name):
			inner = true
		}
	}
	return "", "", false
}

// isTag reports whether html begins with a tag of the element name, opened by "<" or "</".
func isTag(html, open, name string) bool {
	end := len(open) + len(name)
	return len(html) > end && html[:len(open)] == open && strings.EqualFold(html[len(open):end], name) && strings.IndexByte(space+"/>", html[end]) >= 0
}
