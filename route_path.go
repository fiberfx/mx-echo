// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package echo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"code.jonnify.com/mx-echo/v7/route/pattern"
)

// treeMarker is where a parameter sits in a tree path. A :name or {name} parameter that ends its path segment is a
// param marker. A {name:expr} parameter, or a brace parameter that literal text follows in its segment, starts a
// pattern marker, which stands for the rest of that segment and is found by its key. Routes whose pattern markers
// have the same key share a node, as routes that differ only in parameter names share a param node.
type treeMarker struct {
	at  int
	seg *segmentPattern // nil for a param marker
}

// segmentPattern is the part of a path segment that a pattern node matches: from its first parameter to the end of
// the segment. Parameters and literal text alternate in parts, and the first part is a parameter. The literal text
// before the first parameter stays in the static tree above the node.
type segmentPattern struct {
	parts      []segmentPart
	key        string // the parts without the parameter names
	captures   int    // the number of parameters, each one path value
	literalLen int    // the bytes of literal text: a match consumes literalLen plus the length of its values
}

// segmentPart is a parameter, constrained when expr is set, or literal text.
type segmentPart struct {
	literal string
	expr    string
	re      *regexp.Regexp // ^(?:expr)$, compiled by Add
}

// match reports whether the path segment s matches the pattern, and then sets values[:p.captures]. A parameter that
// literal text follows ends at the first byte of that text, with no retry, and the text must follow there; the last
// parameter takes the rest of the segment. A constrained parameter is never empty and matches its whole value. An
// unconstrained parameter may be empty, except at the end of the path (atEnd). On a mismatch the values are cleared.
func (p *segmentPattern) match(s string, atEnd bool, values PathValues) bool {
	if len(p.parts) == 1 && p.parts[0].re != nil { // one {name:expr}, the most common pattern
		if s == "" || !p.parts[0].re.MatchString(s) {
			return false
		}
		values[0].Value = s
		return true
	}
	v := 0
	for i := range p.parts {
		part := &p.parts[i]
		if part.literal != "" {
			if !strings.HasPrefix(s, part.literal) {
				return clearValues(values[:v])
			}
			s = s[len(part.literal):]
			continue
		}
		n := len(s)
		if i+1 < len(p.parts) {
			if n = strings.IndexByte(s, p.parts[i+1].literal[0]); n < 0 {
				return clearValues(values[:v])
			}
		} else if n == 0 && atEnd {
			return clearValues(values[:v])
		}
		if part.re != nil && (n == 0 || !part.re.MatchString(s[:n])) {
			return clearValues(values[:v])
		}
		values[v].Value = s[:n]
		v++
		s = s[n:]
	}
	if s != "" {
		return clearValues(values[:v])
	}
	return true
}

func clearValues(values PathValues) bool {
	for i := range values {
		values[i].Value = ""
	}
	return false
}

// before reports whether p is tried before q among the pattern children of one node. It compares the parts from left
// to right as MX Code's route specificity does within a segment: the longer literal text first, a constrained
// parameter before an unconstrained one, then the pattern with more parts. Patterns equal by this order keep the order
// they were added in.
func (p *segmentPattern) before(q *segmentPattern) bool {
	for i := range min(len(p.parts), len(q.parts)) {
		a, b := &p.parts[i], &q.parts[i]
		if len(a.literal) != len(b.literal) {
			return len(a.literal) > len(b.literal)
		}
		if (a.expr != "") != (b.expr != "") {
			return a.expr != ""
		}
	}
	return len(p.parts) > len(q.parts)
}

// readSegment reads the pattern marker that starts at the parameter parts[i], up to the end of its path segment. rest
// is the static text after the segment, which starts with a slash, and next is the index of the part after that text.
// It returns an error for two parameters with no literal text between them and for a wildcard in the segment.
func readSegment(parts []pattern.Part, i int) (seg *segmentPattern, rest string, next int, err error) {
	seg = &segmentPattern{}
	for next = i; next < len(parts) && rest == ""; next++ {
		part := parts[next]
		switch part.Kind {
		case pattern.Param:
			if n := len(seg.parts); n > 0 && seg.parts[n-1].literal == "" && err == nil {
				err = fmt.Errorf("parameters %q and %q need literal text between them", parts[next-1].Value, part.Value)
			}
			seg.parts = append(seg.parts, segmentPart{expr: part.Expr})
			seg.captures++
		case pattern.Static:
			text, after, cut := strings.Cut(part.Value, "/")
			if n := len(seg.parts); n > 0 && seg.parts[n-1].literal != "" {
				seg.parts[n-1].literal += text // an escaped colon is a part of its own
			} else if text != "" {
				seg.parts = append(seg.parts, segmentPart{literal: text})
			}
			seg.literalLen += len(text)
			if cut {
				rest = "/" + after
			}
		case pattern.Any:
			if err == nil {
				err = fmt.Errorf("the wildcard %q cannot follow parameter %q in its path segment", part.Value, parts[i].Value)
			}
			return seg, rest, next, err
		}
	}
	var key strings.Builder
	for _, part := range seg.parts {
		if part.literal != "" {
			key.WriteString("L" + strconv.Itoa(len(part.literal)) + ":" + part.literal)
		} else {
			key.WriteString("P" + strconv.Itoa(len(part.expr)) + ":" + part.expr)
		}
	}
	seg.key = key.String()
	return seg, rest, next, err
}

// isParamMarker reports whether the parameter parts[i] is a param marker: a :name or {name} that ends its path
// segment, possibly with its inline verb (`\:verb`) after it.
func isParamMarker(parts []pattern.Part, i int) bool {
	return parts[i].Expr == "" && endsSegment(parts[i+1:], true)
}

// routeTreePath writes the parts of a route pattern as the router tree stores
// them. The pattern grammar itself is in package route/pattern.
func routeTreePath(parts []pattern.Part) (string, []treeMarker) {
	var path strings.Builder
	var markers []treeMarker
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		switch part.Kind {
		case pattern.Static:
			path.WriteString(part.Value)
		case pattern.Param:
			if isParamMarker(parts, i) {
				markers = append(markers, treeMarker{at: path.Len()})
				path.WriteByte(paramLabel)
				continue
			}
			seg, rest, next, _ := readSegment(parts, i)
			markers = append(markers, treeMarker{at: path.Len(), seg: seg})
			path.WriteByte(patternLabel)
			path.WriteString(rest)
			i = next - 1
		case pattern.Any:
			path.WriteByte(anyLabel)
			return path.String(), markers
		}
	}
	return path.String(), markers
}

// markerAt returns the marker at offset at of a tree path, or nil if a static byte is there.
func markerAt(markers []treeMarker, at int) *treeMarker {
	for i := range markers {
		if markers[i].at == at {
			return &markers[i]
		}
	}
	return nil
}

// compileMarkers compiles the expression of each constrained parameter of the pattern markers, anchored to match the
// whole value of the parameter.
func compileMarkers(markers []treeMarker) error {
	for _, marker := range markers {
		if marker.seg == nil {
			continue
		}
		for i := range marker.seg.parts {
			part := &marker.seg.parts[i]
			if part.expr == "" {
				continue
			}
			re, err := regexp.Compile("^(?:" + part.expr + ")$")
			if err != nil {
				return fmt.Errorf("parameter expression %q: %w", part.expr, err)
			}
			part.re = re
		}
	}
	return nil
}

// checkParts refuses a route pattern that DefaultRouter cannot route: a brace that does not close or holds no name
// (package pattern reads it as static text), two parameters with no literal text between them in one path segment,
// and a wildcard in the segment of a brace parameter. A :name or {name} parameter may be followed by its inline verb
// (`\:verb`), which is static text up to the end of the segment.
func checkParts(parts []pattern.Part) error {
	for _, part := range parts {
		if part.Kind == pattern.Static && strings.Contains(part.Value, "{") {
			return fmt.Errorf("parameter %q: a brace must close and hold a name", part.Value)
		}
	}
	for i := 0; i < len(parts); i++ {
		if parts[i].Kind != pattern.Param || isParamMarker(parts, i) {
			continue
		}
		_, _, next, err := readSegment(parts, i)
		if err != nil {
			return err
		}
		i = next - 1
	}
	return nil
}

// endsSegment reports whether the parts that follow a parameter start a new path segment, or end the path. With
// inlineVerb the segment may first go on with static text that starts with an escaped colon.
func endsSegment(rest []pattern.Part, inlineVerb bool) bool {
	if len(rest) == 0 || rest[0].Kind == pattern.Static && strings.HasPrefix(rest[0].Value, "/") {
		return true
	}
	if !inlineVerb || rest[0].Kind != pattern.Static || rest[0].Value != ":" {
		return false
	}
	for _, part := range rest {
		if part.Kind != pattern.Static {
			return false
		}
		if strings.Contains(part.Value, "/") {
			return true
		}
	}
	return true
}
