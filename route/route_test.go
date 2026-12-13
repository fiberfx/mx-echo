// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package route

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func exampleRoutes() Routes {
	return Routes{
		Info{
			Method:     http.MethodGet,
			Path:       "/users",
			Parameters: nil,
			Name:       "GET:/users",
		},
		Info{
			Method:     http.MethodGet,
			Path:       "/users/:id",
			Parameters: []string{"id"},
			Name:       "GET:/users/:id",
		},
		Info{
			Method:     http.MethodPost,
			Path:       "/users/:id",
			Parameters: []string{"id"},
			Name:       "POST:/users/:id",
		},
		Info{
			Method:     http.MethodDelete,
			Path:       "/groups",
			Parameters: nil,
			Name:       "non_unique_name",
		},
		Info{
			Method:     http.MethodPost,
			Path:       "/groups",
			Parameters: nil,
			Name:       "non_unique_name",
		},
	}
}

func TestRoutes_Clone(t *testing.T) {
	org := exampleRoutes()
	cloned := org.Clone()

	assert.Equal(t, org, cloned)

	cloned[1].Parameters[0] = "changed"
	assert.Equal(t, []string{"id"}, org[1].Parameters)
}

func TestRoutes_FindByMethodPath(t *testing.T) {
	var testCases = []struct {
		name        string
		whenMethod  string
		whenPath    string
		expectName  string
		expectError string
		given       Routes
	}{
		{
			name:       "ok, found",
			given:      exampleRoutes(),
			whenMethod: http.MethodGet,
			whenPath:   "/users/:id",
			expectName: "GET:/users/:id",
		},
		{
			name:        "nok, not found",
			given:       exampleRoutes(),
			whenMethod:  http.MethodPut,
			whenPath:    "/users/:id",
			expectName:  "",
			expectError: "route not found by method and path",
		},
		{
			name:        "nok, not found from nil",
			given:       nil,
			whenMethod:  http.MethodGet,
			whenPath:    "/users/:id",
			expectName:  "",
			expectError: "route not found by method and path",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ri, err := tc.given.FindByMethodPath(tc.whenMethod, tc.whenPath)

			if tc.expectError != "" {
				assert.EqualError(t, err, tc.expectError)
				assert.Equal(t, Info{}, ri)
			} else {
				assert.NoError(t, err)
			}
			if tc.expectName != "" {
				assert.Equal(t, tc.expectName, ri.Name)
			}
		})
	}
}

func TestRoutes_FilterByMethod(t *testing.T) {
	var testCases = []struct {
		name        string
		whenMethod  string
		expectError string
		given       Routes
		expectNames []string
	}{
		{
			name:        "ok, found",
			given:       exampleRoutes(),
			whenMethod:  http.MethodGet,
			expectNames: []string{"GET:/users", "GET:/users/:id"},
		},
		{
			name:        "nok, not found",
			given:       exampleRoutes(),
			whenMethod:  http.MethodPut,
			expectNames: nil,
			expectError: "route not found by method",
		},
		{
			name:        "nok, not found from nil",
			given:       nil,
			whenMethod:  http.MethodGet,
			expectNames: nil,
			expectError: "route not found by method",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ris, err := tc.given.FilterByMethod(tc.whenMethod)

			if tc.expectError != "" {
				assert.EqualError(t, err, tc.expectError)
			} else {
				assert.NoError(t, err)
			}

			if len(tc.expectNames) > 0 {
				assert.Len(t, ris, len(tc.expectNames))
				for _, ri := range ris {
					assert.Contains(t, tc.expectNames, ri.Name)
				}
			} else {
				assert.Nil(t, ris)
			}
		})
	}
}

func TestRoutes_FilterByPath(t *testing.T) {
	var testCases = []struct {
		name        string
		whenPath    string
		expectError string
		given       Routes
		expectNames []string
	}{
		{
			name:        "ok, found",
			given:       exampleRoutes(),
			whenPath:    "/users/:id",
			expectNames: []string{"GET:/users/:id", "POST:/users/:id"},
		},
		{
			name:        "nok, not found",
			given:       exampleRoutes(),
			whenPath:    "/",
			expectNames: nil,
			expectError: "route not found by path",
		},
		{
			name:        "nok, not found from nil",
			given:       nil,
			whenPath:    "/users/:id",
			expectNames: nil,
			expectError: "route not found by path",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ris, err := tc.given.FilterByPath(tc.whenPath)

			if tc.expectError != "" {
				assert.EqualError(t, err, tc.expectError)
			} else {
				assert.NoError(t, err)
			}

			if len(tc.expectNames) > 0 {
				assert.Len(t, ris, len(tc.expectNames))
				for _, ri := range ris {
					assert.Contains(t, tc.expectNames, ri.Name)
				}
			} else {
				assert.Nil(t, ris)
			}
		})
	}
}

func TestRoutes_FilterByName(t *testing.T) {
	var testCases = []struct {
		name             string
		whenName         string
		expectError      string
		given            Routes
		expectMethodPath []string
	}{
		{
			name:             "ok, found multiple",
			given:            exampleRoutes(),
			whenName:         "non_unique_name",
			expectMethodPath: []string{"DELETE:/groups", "POST:/groups"},
		},
		{
			name:             "ok, found single",
			given:            exampleRoutes(),
			whenName:         "GET:/users/:id",
			expectMethodPath: []string{"GET:/users/:id"},
		},
		{
			name:             "nok, not found",
			given:            exampleRoutes(),
			whenName:         "/",
			expectMethodPath: nil,
			expectError:      "route not found by name",
		},
		{
			name:             "nok, not found from nil",
			given:            nil,
			whenName:         "/users/:id",
			expectMethodPath: nil,
			expectError:      "route not found by name",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ris, err := tc.given.FilterByName(tc.whenName)

			if tc.expectError != "" {
				assert.EqualError(t, err, tc.expectError)
			} else {
				assert.NoError(t, err)
			}

			if len(tc.expectMethodPath) > 0 {
				assert.Len(t, ris, len(tc.expectMethodPath))
				for _, ri := range ris {
					assert.Contains(t, tc.expectMethodPath, fmt.Sprintf("%v:%v", ri.Method, ri.Path))
				}
			} else {
				assert.Nil(t, ris)
			}
		})
	}
}

func TestRouteInfo_Reverse(t *testing.T) {
	var testCases = []struct {
		name        string
		givenPath   string
		expect      string
		givenParams []string
		whenParams  []any
	}{
		{
			name:      "ok,static with no params",
			givenPath: "/static",
			expect:    "/static",
		},
		{
			name:        "ok,static with non existent param",
			givenParams: []string{"missing param"},
			givenPath:   "/static",
			whenParams:  []any{"missing param"},
			expect:      "/static",
		},
		{
			name:      "ok, wildcard with no params",
			givenPath: "/static/*",
			expect:    "/static/*",
		},
		{
			name:        "ok, wildcard with params",
			givenParams: []string{"foo.txt"},
			givenPath:   "/static/*",
			whenParams:  []any{"foo.txt"},
			expect:      "/static/foo.txt",
		},
		{
			name:      "ok, single param without param",
			givenPath: "/params/:foo",
			expect:    "/params/:foo",
		},
		{
			name:        "ok, single param with param",
			givenParams: []string{"one"},
			givenPath:   "/params/:foo",
			whenParams:  []any{"one"},
			expect:      "/params/one",
		},
		{
			name:      "ok, multi param without params",
			givenPath: "/params/:foo/bar/:qux",
			expect:    "/params/:foo/bar/:qux",
		},
		{
			name:        "ok, multi param with one param",
			givenParams: []string{"one"},
			givenPath:   "/params/:foo/bar/:qux",
			whenParams:  []any{"one"},
			expect:      "/params/one/bar/:qux",
		},
		{
			name:        "ok, multi param with all params",
			givenParams: []string{"one", "two"},
			givenPath:   "/params/:foo/bar/:qux",
			whenParams:  []any{"one", "two"},
			expect:      "/params/one/bar/two",
		},
		{
			name:        "ok, multi param + wildcard with all params",
			givenParams: []string{"one", "two", "three"},
			givenPath:   "/params/:foo/bar/:qux/*",
			whenParams:  []any{"one", "two", "three"},
			expect:      "/params/one/bar/two/three",
		},
		{
			name:        "ok, backslash is not escaped",
			givenParams: []string{"test"},
			givenPath:   "/a\\b/:x",
			whenParams:  []any{"test"},
			expect:      `/a\b/test`,
		},
		{
			name:        "ok, escaped colon verbs",
			givenParams: []string{"PATCH"},
			givenPath:   "/params\\::customVerb",
			whenParams:  []any{"PATCH"},
			expect:      `/params:PATCH`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := Info{
				Path:       tc.givenPath,
				Parameters: tc.givenParams,
				Name:       tc.expect,
			}

			assert.Equal(t, tc.expect, r.Reverse(tc.whenParams...))
		})
	}
}

func TestRoutes_Reverse(t *testing.T) {
	routes := Routes{
		{Name: "file", Path: "/users/:id/*"},
		{Name: "file", Path: "/other"},
	}
	path, err := routes.Reverse("file", 42, "a/b")
	assert.NoError(t, err)
	assert.Equal(t, "/users/42/a/b", path)

	for _, list := range []Routes{nil, {}, routes} {
		path, err := list.Reverse("missing")
		assert.EqualError(t, err, "route not found")
		assert.Empty(t, path)
	}
}

func TestCloneEmpty(t *testing.T) {
	for _, routes := range []Routes{nil, {}} {
		assert.Equal(t, Routes{}, routes.Clone())
	}
	for _, params := range [][]string{nil, {}} {
		assert.Nil(t, Info{Parameters: params}.Clone().Parameters)
	}
}

func TestRouteInfoReverseInlineVerb(t *testing.T) {
	ri := Info{Path: `/r/:name\:cancel`}
	assert.Equal(t, "/r/foo:cancel", ri.Reverse("foo"))
	assert.Equal(t, "/r/:name:cancel", ri.Reverse())
}

func TestPathValues_Get(t *testing.T) {
	var testCases = []struct {
		name     string
		whenKey  string
		expect   string
		expectOK bool
	}{
		{
			name:     "ok",
			whenKey:  `tag`,
			expect:   `latest`,
			expectOK: true,
		},
		{
			name:     "nok",
			whenKey:  `not existent key`,
			expect:   "",
			expectOK: false,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			pv := PathValues{
				{Name: "image", Value: "docker"},
				{Name: "tag", Value: "latest"},
			}

			result, ok := pv.Get(tc.whenKey)
			assert.Equal(t, tc.expectOK, ok)
			assert.Equal(t, tc.expect, result)
		})
	}
}

func TestPathValues_GetOr(t *testing.T) {
	var testCases = []struct {
		name             string
		whenKey          string
		whenDefaultValue string
		expect           string
	}{
		{
			name:             "ok, existing key",
			whenKey:          `tag`,
			whenDefaultValue: `tag`,
			expect:           `latest`,
		},
		{
			name:             "nok, no existing key return default value",
			whenKey:          `not existent key`,
			whenDefaultValue: `ok`,
			expect:           "ok",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			pv := PathValues{
				{Name: "image", Value: "docker"},
				{Name: "tag", Value: "latest"},
			}

			result := pv.GetOr(tc.whenKey, tc.whenDefaultValue)
			assert.Equal(t, tc.expect, result)
		})
	}
}

func TestPathValues_FirstCapture(t *testing.T) {
	values := PathValues{{Name: "id", Value: ""}, {Name: "id", Value: "second"}}
	value, ok := values.Get("id")
	assert.True(t, ok)
	assert.Equal(t, "", value)
	assert.Equal(t, "", values.GetOr("id", "missing"))
	assert.Equal(t, "missing", PathValues(nil).GetOr("id", "missing"))
}

func TestRouteInfoReverseBraceParams(t *testing.T) {
	ri := Info{Path: "/r/{owner}/c/{sha:[a-f0-9]{4,64}}/notes"}
	assert.Equal(t, "/r/ada/c/abcd/notes", ri.Reverse("ada", "abcd"))
	// a missing value leaves the :name placeholder, as for :name
	assert.Equal(t, "/r/ada/c/:sha/notes", ri.Reverse("ada"))
	// the braces of the quantifier are not left behind in the path
	assert.NotContains(t, ri.Reverse("ada", "abcd"), "}")
}
