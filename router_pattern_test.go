// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echo_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.jonnify.com/mx-echo/v7"
)

// describe answers with the route that matched and its path values, as "route name=value ...".
func describe(c *echo.Context) error {
	var b strings.Builder
	b.WriteString(c.Path())
	for _, v := range c.PathValues() {
		b.WriteString(" " + v.Name + "=" + v.Value)
	}
	return c.String(http.StatusOK, b.String())
}

type routeCase struct {
	method, path string
	code         int
	body         string // checked when code is 200
}

func checkRoutes(t *testing.T, e *echo.Echo, cases []routeCase) {
	t.Helper()
	for _, tc := range cases {
		rec := serveSegmentParam(e, tc.method, tc.path)
		if !assert.Equal(t, tc.code, rec.Code, "%s %s: %s", tc.method, tc.path, rec.Body.String()) {
			continue
		}
		if tc.code == http.StatusOK {
			assert.Equal(t, tc.body, rec.Body.String(), "%s %s", tc.method, tc.path)
		}
	}
}

// Case 1 of car A1: one node with a static, a pattern, a param and a wildcard child. Static wins, then the
// expression, then the param, then the wildcard, whatever the order the routes were added in.
func TestRouterPatternPriority(t *testing.T) {
	routes := []string{"/pkg/123", "/pkg/{n:[0-9]+}", "/pkg/:n", "/pkg/*"}
	cases := []routeCase{
		{http.MethodGet, "/pkg/123", http.StatusOK, "/pkg/123"},
		{http.MethodGet, "/pkg/42", http.StatusOK, "/pkg/{n:[0-9]+} n=42"},
		{http.MethodGet, "/pkg/x", http.StatusOK, "/pkg/:n n=x"},
		{http.MethodGet, "/pkg/v2", http.StatusOK, "/pkg/:n n=v2"},  // the expression is anchored at the start
		{http.MethodGet, "/pkg/2v", http.StatusOK, "/pkg/:n n=2v"},  // and at the end
		{http.MethodGet, "/pkg/x/y", http.StatusOK, "/pkg/* *=x/y"}, // the param matches one segment, then *
		{http.MethodGet, "/pkg/42/y", http.StatusOK, "/pkg/* *=42/y"},
	}
	for name, order := range map[string][]string{"in order": routes, "reversed": reversed(routes)} {
		t.Run(name, func(t *testing.T) {
			e := segmentParamServer(echo.RouterConfig{ParamsMatchOneSegment: true})
			for _, path := range order {
				e.GET(path, describe)
			}
			checkRoutes(t, e, cases)
		})
	}
}

// Case 2 of car A1: two pattern siblings whose expressions describe the same language (MX Code's pull request commit
// routes). A request that fails below the first resumes at the second.
func TestRouterPatternResumesAtNextSibling(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/c/{sha:[a-f0-9]{4,64}}", describe)
	e.POST("/c/{sha:[a-f0-9]{4,64}}/reviews/submit", describe)
	e.POST("/c/{sha:([a-f0-9]{4,64})$}/notes", describe)
	e.POST("/c/{sha:([a-f0-9]{4,64})$}/notes/remove", describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/c/abcd", http.StatusOK, "/c/{sha:[a-f0-9]{4,64}} sha=abcd"},
		{http.MethodPost, "/c/abcd/reviews/submit", http.StatusOK, "/c/{sha:[a-f0-9]{4,64}}/reviews/submit sha=abcd"},
		{http.MethodPost, "/c/abcd/notes", http.StatusOK, "/c/{sha:([a-f0-9]{4,64})$}/notes sha=abcd"},
		{http.MethodPost, "/c/abcd/notes/remove", http.StatusOK, "/c/{sha:([a-f0-9]{4,64})$}/notes/remove sha=abcd"},
		{http.MethodGet, "/c/abcd/notes", http.StatusMethodNotAllowed, ""},
		{http.MethodPost, "/c/abc/notes", http.StatusNotFound, ""}, // too short for either expression
		{http.MethodPost, "/c/abcd/other", http.StatusNotFound, ""},
	})
	rec := serveSegmentParam(e, http.MethodGet, "/c/abcd/notes")
	assert.Equal(t, "OPTIONS, POST", rec.Header().Get(echo.HeaderAllow))
}

// Case 3 of car A1: an expression matches one segment of the selected path. By default that is the raw path, so an
// encoded slash stays in the value.
func TestRouterPatternMatchesOneSegment(t *testing.T) {
	t.Run("raw path", func(t *testing.T) {
		var view parentView
		e := segmentParamServer(echo.RouterConfig{})
		e.Use(view.probe())
		e.GET("/objects/info/{name:[^/]*}", describe)
		checkRoutes(t, e, []routeCase{
			{http.MethodGet, "/objects/info/packs", http.StatusOK, "/objects/info/{name:[^/]*} name=packs"},
			{http.MethodGet, "/objects/info/a%2Fb", http.StatusOK, "/objects/info/{name:[^/]*} name=a%2Fb"},
			{http.MethodGet, "/objects/info/a/b", http.StatusNotFound, ""},
			{http.MethodGet, "/objects/info/", http.StatusNotFound, ""}, // a segment that would be empty never matches
		})
		rec := serveSegmentParam(e, http.MethodGet, "/objects/info/a/b")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "", view.name, "a parent middleware saw a value of the rejected route")
		assert.Equal(t, "", view.pattern, "a parent middleware saw the pattern of the rejected route")
	})
	t.Run("unescaped values", func(t *testing.T) {
		e := segmentParamServer(echo.RouterConfig{UnescapePathParamValues: true})
		e.GET("/objects/info/{name:[^/]*}", describe)
		checkRoutes(t, e, []routeCase{{http.MethodGet, "/objects/info/a%2Fb", http.StatusOK, "/objects/info/{name:[^/]*} name=a/b"}})
	})
	t.Run("decoded path", func(t *testing.T) {
		e := segmentParamServer(echo.RouterConfig{UseEscapedPathForMatching: true})
		e.GET("/objects/info/{name:[^/]*}", describe)
		checkRoutes(t, e, []routeCase{{http.MethodGet, "/objects/info/a%2Fb", http.StatusNotFound, ""}})
	})
	t.Run("an empty middle segment", func(t *testing.T) {
		e := segmentParamServer(echo.RouterConfig{})
		e.GET("/x/{n:[^/]*}/tail", describe)
		e.GET("/y/:n/tail", describe)
		checkRoutes(t, e, []routeCase{
			{http.MethodGet, "/x/a/tail", http.StatusOK, "/x/{n:[^/]*}/tail n=a"},
			{http.MethodGet, "/x//tail", http.StatusNotFound, ""},
			{http.MethodGet, "/y//tail", http.StatusOK, "/y/:n/tail n="}, // a :name may be empty in the middle
		})
	})
}

// Case 4 of car A1: a static route beside a constrained one below two params (MX Code's issues and pulls).
func TestRouterPatternBesideStatic(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/:u/:r/{type:^(issues|pulls)$}/:index", describe)
	e.GET("/:u/:r/issues/new", describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/o/r/issues/new", http.StatusOK, "/:u/:r/issues/new u=o r=r"},
		{http.MethodGet, "/o/r/pulls/3", http.StatusOK, "/:u/:r/{type:^(issues|pulls)$}/:index u=o r=r type=pulls index=3"},
		{http.MethodGet, "/o/r/issues/3", http.StatusOK, "/:u/:r/{type:^(issues|pulls)$}/:index u=o r=r type=issues index=3"},
		{http.MethodGet, "/o/r/other/3", http.StatusNotFound, ""},
		{http.MethodGet, "/o/r/pullsx/3", http.StatusNotFound, ""},
	})
}

// Case 5 of car A1: a constrained route is a route like the others for Routes, 405, automatic HEAD, Remove and
// Reverse.
func TestRouterPatternRouteInfo(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{AutoHandleHEAD: true})
	ri := e.GET("/users/{id:[0-9]+}", describe)
	assert.Equal(t, []string{"id"}, ri.Parameters)
	assert.Equal(t, "/users/7", ri.Reverse(7))

	got, err := e.Router().Routes().FindByMethodPath(http.MethodGet, "/users/{id:[0-9]+}")
	require.NoError(t, err)
	assert.Equal(t, []string{"id"}, got.Parameters)

	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/users/7", http.StatusOK, "/users/{id:[0-9]+} id=7"},
		{http.MethodHead, "/users/7", http.StatusOK, ""},
		{http.MethodPost, "/users/7", http.StatusMethodNotAllowed, ""},
		{http.MethodGet, "/users/x", http.StatusNotFound, ""},
	})
	rec := serveSegmentParam(e, http.MethodPost, "/users/7")
	assert.Equal(t, "OPTIONS, GET", rec.Header().Get(echo.HeaderAllow))

	require.NoError(t, e.Router().Remove(http.MethodGet, "/users/{id:[0-9]+}"))
	checkRoutes(t, e, []routeCase{{http.MethodGet, "/users/7", http.StatusNotFound, ""}})
	assert.Empty(t, e.Router().Routes())
}

// Remove takes one of two pattern siblings away and keeps the order of the other.
func TestRouterPatternRemoveSibling(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/v/{a:[a-z]+}", describe)
	e.GET("/v/{b:[a-z0-9]+}", describe)
	e.GET("/v/{c:.+}", describe)
	require.NoError(t, e.Router().Remove(http.MethodGet, "/v/{b:[a-z0-9]+}"))
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/v/abc", http.StatusOK, "/v/{a:[a-z]+} a=abc"},
		{http.MethodGet, "/v/ab1", http.StatusOK, "/v/{c:.+} c=ab1"},
	})
}

// {name} is :name: it shares the node, may be empty in the middle, and a terminal one takes the rest of the path
// unless ParamsMatchOneSegment is set.
func TestRouterBraceAlias(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/users/{id}/books/{bid}", describe)
	e.GET("/users/:uid/files", describe)
	e.GET("/@{scope}/x", describe)
	e.GET(`/r/{name}\:cancel`, describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/users/42/books/7", http.StatusOK, "/users/{id}/books/{bid} id=42 bid=7"},
		{http.MethodGet, "/users/42/books/7/8", http.StatusOK, "/users/{id}/books/{bid} id=42 bid=7/8"},
		{http.MethodGet, "/users//books/7", http.StatusOK, "/users/{id}/books/{bid} id= bid=7"},
		{http.MethodGet, "/users/42/files", http.StatusOK, "/users/:uid/files uid=42"},
		{http.MethodGet, "/@npm/x", http.StatusOK, "/@{scope}/x scope=npm"},
		{http.MethodGet, "/r/foo:cancel", http.StatusOK, `/r/{name}\:cancel name=foo`}, // an inline verb, as after :name
	})
	e = segmentParamServer(echo.RouterConfig{ParamsMatchOneSegment: true})
	e.GET("/users/{id}", describe)
	checkRoutes(t, e, []routeCase{{http.MethodGet, "/users/42/7", http.StatusNotFound, ""}})
}

// A route the router cannot route is refused when it is added, and the router is left as it was.
func TestRouterPatternAddErrors(t *testing.T) {
	for _, path := range []string{
		"/a/{bad:(}",          // the expression does not compile
		"/a/{:x}",             // no name
		"/a/{}",               // no name
		"/a/{x",               // not closed
		"/a/{x:}",             // an empty expression
		"/a/{a}.{b}",          // a compound segment (car A2)
		"/a/{a}.rss",          // text after a brace parameter in its segment
		"/a/{a:[0-9]+}.rss",   // the same, constrained
		`/a/{a:[0-9]+}\:verb`, // an inline verb after an expression
		"/a/{a}{b}",           // adjacent parameters
		"/a/{a}:b",            // adjacent parameters
		"/a/{a}*",             // a wildcard in the segment of a parameter
		`/a/{a}\:b*`,          // an inline verb is static to the end of its segment
	} {
		t.Run(path, func(t *testing.T) {
			r := echo.NewRouter(echo.RouterConfig{})
			_, err := r.Add(echo.Route{Method: http.MethodGet, Path: path, Handler: describe})
			var addErr *echo.AddRouteError
			if assert.True(t, errors.As(err, &addErr), "Add(%q) returned %v, want an *AddRouteError", path, err) {
				assert.Equal(t, path, addErr.Path)
			}
			assert.Empty(t, r.Routes())
			assert.Panics(t, func() { echo.New().GET(path, describe) })
		})
	}
}

// The forms beside the refused ones are added: an expression that holds braces, a slash in a class and an inline
// verb after {name}.
func TestRouterPatternAddAccepted(t *testing.T) {
	for _, path := range []string{"/a/{sha:[a-f0-9]{4,64}}", "/a/{f:[^/]*}/x", `/a/{n}\:verb`, "/a/{a:x|y}/{b}"} {
		r := echo.NewRouter(echo.RouterConfig{})
		_, err := r.Add(echo.Route{Method: http.MethodGet, Path: path, Handler: describe})
		assert.NoError(t, err, path)
	}
}

func reversed(s []string) []string {
	r := slices.Clone(s)
	slices.Reverse(r)
	return r
}

// A pattern node right below the root, and pattern children that move when the static node above them is split by
// a later route.
func TestRouterPatternTreeShapes(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/{n:[0-9]+}", describe)
	e.GET("/about", describe)
	e.GET("/users/{id:[0-9]+}", describe)
	e.GET("/u", describe) // splits /users/ into /u and sers/, which keeps the pattern child
	e.GET("/users/{id:[0-9]+}/x", describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/42", http.StatusOK, "/{n:[0-9]+} n=42"},
		{http.MethodGet, "/about", http.StatusOK, "/about"},
		{http.MethodGet, "/x", http.StatusNotFound, ""},
		{http.MethodGet, "/u", http.StatusOK, "/u"},
		{http.MethodGet, "/users/7", http.StatusOK, "/users/{id:[0-9]+} id=7"},
		{http.MethodGet, "/users/7/x", http.StatusOK, "/users/{id:[0-9]+}/x id=7"},
	})
	require.NoError(t, e.Router().Remove(http.MethodGet, "/users/{id:[0-9]+}"))
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/users/7", http.StatusNotFound, ""},
		{http.MethodGet, "/users/7/x", http.StatusOK, "/users/{id:[0-9]+}/x id=7"},
	})
}

// A group prefix may end with a constrained parameter, as MX Code's issues and pulls groups do; its middleware's
// not-found routes are added below the pattern node.
func TestRouterPatternGroup(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	g := e.Group("/:u/:r/{type:^(issues|pulls)$}", func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("X-Group", c.Param("type"))
			return next(c)
		}
	})
	g.GET("/:index", describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/o/r/pulls/3", http.StatusOK, "/:u/:r/{type:^(issues|pulls)$}/:index u=o r=r type=pulls index=3"},
		{http.MethodGet, "/o/r/other/3", http.StatusNotFound, ""},
	})
	rec := serveSegmentParam(e, http.MethodGet, "/o/r/issues")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, "issues", rec.Header().Get("X-Group"), "the group's not-found route did not match")
}
