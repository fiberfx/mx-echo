// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

// Package route describes routes and their path parameters independently of a server.
package route

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"code.jonnify.com/mx-echo/v7/route/pattern"
)

// RouteInfo describes a route and its parameter names in capture order.
type RouteInfo struct {
	Name       string
	Method     string
	Path       string
	Parameters []string
}

// Clone returns a copy with its own parameter names slice.
func (r RouteInfo) Clone() RouteInfo {
	return RouteInfo{
		Name:       r.Name,
		Method:     r.Method,
		Path:       r.Path,
		Parameters: append([]string(nil), r.Parameters...),
	}
}

// Reverse substitutes values into the path in capture order, without URL escaping.
// Missing values leave their placeholders in the path. Extra values are ignored.
func (r RouteInfo) Reverse(pathValues ...any) string {
	uri := new(bytes.Buffer)
	nextValue := 0
	pattern.Walk(r.Path, func(part pattern.Part) {
		switch part.Kind {
		case pattern.Static:
			uri.WriteString(part.Value)
		case pattern.Param:
			if nextValue < len(pathValues) {
				fmt.Fprint(uri, pathValues[nextValue])
				nextValue++
			} else {
				// placeholder for a missing value. An escaped colon in a param name is written without its backslash.
				uri.WriteByte(':')
				uri.WriteString(strings.ReplaceAll(part.Value, `\:`, ":"))
			}
		case pattern.Any:
			if nextValue < len(pathValues) {
				fmt.Fprint(uri, pathValues[nextValue])
				nextValue++
			} else {
				uri.WriteString(strings.ReplaceAll(part.Value, `\:`, ":"))
			}
		}
	})
	return uri.String()
}

// Routes is an ordered collection of route descriptions.
type Routes []RouteInfo

// Clone copies each route and its parameter names.
func (r Routes) Clone() Routes {
	result := make(Routes, len(r))
	for i, route := range r {
		result[i] = route.Clone()
	}
	return result
}

// Reverse calls [RouteInfo.Reverse] on the first route with the given name.
func (r Routes) Reverse(routeName string, pathValues ...any) (string, error) {
	for _, rr := range r {
		if rr.Name == routeName {
			return rr.Reverse(pathValues...), nil
		}
	}
	return "", errors.New("route not found")
}

// FindByMethodPath returns the first route matching both method and path.
func (r Routes) FindByMethodPath(method string, path string) (RouteInfo, error) {
	if r == nil {
		return RouteInfo{}, errors.New("route not found by method and path")
	}

	for _, rr := range r {
		if rr.Method == method && rr.Path == path {
			return rr, nil
		}
	}
	return RouteInfo{}, errors.New("route not found by method and path")
}

// FilterByMethod returns the routes with the given method in their original order.
func (r Routes) FilterByMethod(method string) (Routes, error) {
	if r == nil {
		return nil, errors.New("route not found by method")
	}

	result := make(Routes, 0)
	for _, rr := range r {
		if rr.Method == method {
			result = append(result, rr)
		}
	}
	if len(result) == 0 {
		return nil, errors.New("route not found by method")
	}
	return result, nil
}

// FilterByPath returns the routes with the given path in their original order.
func (r Routes) FilterByPath(path string) (Routes, error) {
	if r == nil {
		return nil, errors.New("route not found by path")
	}

	result := make(Routes, 0)
	for _, rr := range r {
		if rr.Path == path {
			result = append(result, rr)
		}
	}
	if len(result) == 0 {
		return nil, errors.New("route not found by path")
	}
	return result, nil
}

// FilterByName returns the routes with the given name in their original order.
func (r Routes) FilterByName(name string) (Routes, error) {
	if r == nil {
		return nil, errors.New("route not found by name")
	}

	result := make(Routes, 0)
	for _, rr := range r {
		if rr.Name == name {
			result = append(result, rr)
		}
	}
	if len(result) == 0 {
		return nil, errors.New("route not found by name")
	}
	return result, nil
}

// PathValues holds path parameters in capture order.
type PathValues []PathValue

// PathValue pairs a path parameter name with its captured value.
type PathValue struct {
	Name  string
	Value string
}

// Get returns the first value for name and reports whether it was found.
func (p PathValues) Get(name string) (string, bool) {
	for _, param := range p {
		if param.Name == name {
			return param.Value, true
		}
	}
	return "", false
}

// GetOr returns the first value for name or defaultValue if name is absent.
func (p PathValues) GetOr(name string, defaultValue string) string {
	for _, param := range p {
		if param.Name == name {
			return param.Value
		}
	}
	return defaultValue
}
