// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package echo

import (
	"fmt"
	"regexp"
	"strings"

	"code.jonnify.com/mx-echo/v7/route/pattern"
)

// treeMarker is where a parameter sits in a tree path. A :name or {name} parameter is a param marker; a {name:expr}
// parameter is a pattern marker, found by its expression. Routes whose pattern markers hold the same expression share
// a node, as routes that differ only in parameter names share a param node.
type treeMarker struct {
	at   int
	expr string         // empty for a param marker
	re   *regexp.Regexp // ^(?:expr)$, compiled by Add
}

// routeTreePath writes the parts of a route pattern as the router tree stores
// them. The pattern grammar itself is in package route/pattern.
func routeTreePath(parts []pattern.Part) (string, []treeMarker) {
	var path strings.Builder
	var markers []treeMarker
	for _, part := range parts {
		switch part.Kind {
		case pattern.Static:
			path.WriteString(part.Value)
		case pattern.Param:
			markers = append(markers, treeMarker{at: path.Len(), expr: part.Expr})
			if part.Expr == "" {
				path.WriteByte(paramLabel)
			} else {
				path.WriteByte(patternLabel)
			}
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

// compileMarkers compiles the expression of each pattern marker, anchored to match a whole path segment.
func compileMarkers(markers []treeMarker) error {
	for i := range markers {
		if markers[i].expr == "" {
			continue
		}
		re, err := regexp.Compile("^(?:" + markers[i].expr + ")$")
		if err != nil {
			return fmt.Errorf("parameter expression %q: %w", markers[i].expr, err)
		}
		markers[i].re = re
	}
	return nil
}

// checkParts refuses a route pattern that DefaultRouter cannot route: a brace that does not close or holds no name
// (package pattern reads it as static text), and a brace parameter that does not end its path segment. A :name or
// {name} parameter may be followed by its inline verb (`\:verb`), which is static text up to the end of the segment.
func checkParts(parts []pattern.Part) error {
	for i, part := range parts {
		switch part.Kind {
		case pattern.Static:
			if strings.Contains(part.Value, "{") {
				return fmt.Errorf("parameter %q: a brace must close and hold a name", part.Value)
			}
		case pattern.Param:
			if !endsSegment(parts[i+1:], part.Expr == "") {
				return fmt.Errorf("parameter %q must end its path segment", part.Value)
			}
		}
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
