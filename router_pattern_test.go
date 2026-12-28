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
	assert.Equal(t, "OPTIONS, GET, HEAD", rec.Header().Get(echo.HeaderAllow))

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
		"/a/{bad:(}",    // the expression does not compile
		"/a/{:x}",       // no name
		"/a/{}",         // no name
		"/a/{x",         // not closed
		"/a/{x:}",       // an empty expression
		"/a/{a}{b}",     // adjacent parameters
		"/a/{a}:b",      // adjacent parameters
		"/a/{a}.{b}{c}", // adjacent parameters after literal text
		"/a/{a}.{b:(}",  // an expression that does not compile, in a compound segment
		"/a/{a}.{b",     // a brace that does not close, in a compound segment
		"/a/{a}*",       // a wildcard in the segment of a parameter
		"/a/{a}.*",      // a wildcard in a compound segment
		`/a/{a}\:b*`,    // an inline verb is static to the end of its segment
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

// The forms beside the refused ones are added: an expression that holds braces, a slash in a class, an inline verb
// after {name}, and the compound segments that car A1 refused.
func TestRouterPatternAddAccepted(t *testing.T) {
	for _, path := range []string{
		"/a/{sha:[a-f0-9]{4,64}}", "/a/{f:[^/]*}/x", `/a/{n}\:verb`, "/a/{a:x|y}/{b}",
		"/a/{a}.{b}", "/a/{a}.rss", "/a/{a:[0-9]+}.rss", `/a/{a:[0-9]+}\:verb`, "/a/{a}.:b",
	} {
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

// Car A2: brace parameters and literal text share one path segment. A parameter that literal text follows ends at the
// first byte of that text (the chi rule); the last one takes the rest of the segment, never more.
func TestRouterCompoundSegment(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/pkg/{name}_{version}_{arch}.deb", describe)
	e.GET("/npm/{name}-{version}.tgz", describe)
	e.GET("/compare/{base}...{head}", describe)
	e.GET("/r/{from:[a-f]{4}}..{to:[a-f]{4}}", describe)
	e.GET("/nuget/Packages(Id='{id:[^']+}',Version='{version:[^']+}')", describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/pkg/libfoo_2.0_arm64.deb", http.StatusOK, "/pkg/{name}_{version}_{arch}.deb name=libfoo version=2.0 arch=arm64"},
		{http.MethodGet, "/pkg/libfoo_2.0_arm64.rpm", http.StatusNotFound, ""},
		{http.MethodGet, "/pkg/libfoo_2.0.deb", http.StatusNotFound, ""},
		{http.MethodGet, "/pkg/a/b_1_x.deb", http.StatusNotFound, ""}, // a value never crosses a slash
		{http.MethodGet, "/pkg/libfoo_2.0_arm64.deb/x", http.StatusNotFound, ""},
		{http.MethodGet, "/npm/left-pad-1.0.tgz", http.StatusNotFound, ""}, // name=left, then version stops at its first '.'
		{http.MethodGet, "/npm/pad-1.0.tgz", http.StatusNotFound, ""},      // version stops at its first '.', then ".0.tgz" is not ".tgz"
		{http.MethodGet, "/npm/pad-1.tgz", http.StatusOK, "/npm/{name}-{version}.tgz name=pad version=1"},
		{http.MethodGet, "/compare/main...dev", http.StatusOK, "/compare/{base}...{head} base=main head=dev"},
		{http.MethodGet, "/compare/v1.0...dev", http.StatusNotFound, ""}, // base ends at the first '.'
		{http.MethodGet, "/r/abcd..efab", http.StatusOK, "/r/{from:[a-f]{4}}..{to:[a-f]{4}} from=abcd to=efab"},
		{http.MethodGet, "/r/abcd..efa", http.StatusNotFound, ""},
		{http.MethodGet, "/r/abcd.efab", http.StatusNotFound, ""},
		{http.MethodGet, "/nuget/Packages(Id='pkg',Version='4.1')", http.StatusOK, "/nuget/Packages(Id='{id:[^']+}',Version='{version:[^']+}') id=pkg version=4.1"},
		{http.MethodGet, "/nuget/Packages(Id='',Version='4.1')", http.StatusNotFound, ""}, // a constrained value is never empty
	})
}

// MX Code's commit routes: each constrained value matches its whole expression, anchored at both ends.
func TestRouterCompoundConstrained(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/commit/{sha:([a-f0-9]{4,64})}.{kind:diff|patch}", describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/commit/abcd.patch", http.StatusOK, "/commit/{sha:([a-f0-9]{4,64})}.{kind:diff|patch} sha=abcd kind=patch"},
		{http.MethodGet, "/commit/123abc.diff", http.StatusOK, "/commit/{sha:([a-f0-9]{4,64})}.{kind:diff|patch} sha=123abc kind=diff"},
		{http.MethodGet, "/commit/xyz.patch", http.StatusNotFound, ""},
		{http.MethodGet, "/commit/abc.patch", http.StatusNotFound, ""},   // too short
		{http.MethodGet, "/commit/abcdg.patch", http.StatusNotFound, ""}, // anchored at the end of sha
		{http.MethodGet, "/commit/abcd.patchy", http.StatusNotFound, ""}, // anchored around the whole alternation
		{http.MethodGet, "/commit/abcd.xpatch", http.StatusNotFound, ""}, // and at its start
		{http.MethodGet, "/commit/abcd.", http.StatusNotFound, ""},       // never empty
		{http.MethodGet, "/commit/.patch", http.StatusNotFound, ""},      // never empty
		{http.MethodPost, "/commit/abcd.patch", http.StatusMethodNotAllowed, ""},
	})
	rec := serveSegmentParam(e, http.MethodPost, "/commit/abcd.patch")
	assert.Equal(t, "OPTIONS, GET", rec.Header().Get(echo.HeaderAllow))
}

// Pattern children of one node are tried part by part from the left: longer literal text first, a constrained
// parameter first, then more parts, whatever the order the routes were added in.
func TestRouterCompoundSiblingOrder(t *testing.T) {
	t.Run("longer literal text first", func(t *testing.T) {
		// MX Code's Composer routes: {p}.json would take foo~dev.json with p=foo~dev
		routes := []string{"/p2/:vendor/{p}.json", "/p2/:vendor/{p}~dev.json"}
		for name, order := range map[string][]string{"in order": routes, "reversed": reversed(routes)} {
			t.Run(name, func(t *testing.T) {
				e := segmentParamServer(echo.RouterConfig{})
				for _, path := range order {
					e.GET(path, describe)
				}
				checkRoutes(t, e, []routeCase{
					{http.MethodGet, "/p2/v/foo~dev.json", http.StatusOK, "/p2/:vendor/{p}~dev.json vendor=v p=foo"},
					{http.MethodGet, "/p2/v/foo.json", http.StatusOK, "/p2/:vendor/{p}.json vendor=v p=foo"},
					{http.MethodGet, "/p2/v/my.pkg.json", http.StatusNotFound, ""}, // the chi limit MX Code has today
				})
			})
		}
	})
	t.Run("a constrained parameter first", func(t *testing.T) {
		routes := []string{"/q/{c}.{d}", "/q/{a:[a-z]+}.{b}"}
		for name, order := range map[string][]string{"in order": routes, "reversed": reversed(routes)} {
			t.Run(name, func(t *testing.T) {
				e := segmentParamServer(echo.RouterConfig{})
				for _, path := range order {
					e.GET(path, describe)
				}
				checkRoutes(t, e, []routeCase{
					{http.MethodGet, "/q/k.v", http.StatusOK, "/q/{a:[a-z]+}.{b} a=k b=v"},
					{http.MethodGet, "/q/K.v", http.StatusOK, "/q/{c}.{d} c=K d=v"},
				})
			})
		}
	})
	t.Run("more parts first", func(t *testing.T) {
		routes := []string{"/m/{a}.{b}", "/m/{a}.{b}.{c}"}
		for name, order := range map[string][]string{"in order": routes, "reversed": reversed(routes)} {
			t.Run(name, func(t *testing.T) {
				e := segmentParamServer(echo.RouterConfig{})
				for _, path := range order {
					e.GET(path, describe)
				}
				checkRoutes(t, e, []routeCase{
					{http.MethodGet, "/m/x.y.z", http.StatusOK, "/m/{a}.{b}.{c} a=x b=y c=z"},
					{http.MethodGet, "/m/x.y", http.StatusOK, "/m/{a}.{b} a=x b=y"},
				})
			})
		}
	})
	t.Run("a pattern child before :name", func(t *testing.T) {
		e := segmentParamServer(echo.RouterConfig{ParamsMatchOneSegment: true})
		e.GET("/p/{index}", describe)
		e.GET("/p/{index}.rss", describe)
		e.GET("/p/{index}.atom", describe)
		checkRoutes(t, e, []routeCase{
			{http.MethodGet, "/p/5", http.StatusOK, "/p/{index} index=5"},
			{http.MethodGet, "/p/5.rss", http.StatusOK, "/p/{index}.rss index=5"},
			{http.MethodGet, "/p/5.atom", http.StatusOK, "/p/{index}.atom index=5"},
			{http.MethodGet, "/p/5.diff", http.StatusOK, "/p/{index} index=5.diff"},
		})
	})
	t.Run("a literal prefix stays static", func(t *testing.T) {
		e := segmentParamServer(echo.RouterConfig{})
		e.GET("/objects/pack/pack-{file:[0-9a-f]{40,64}}.pack", describe)
		e.GET("/objects/pack/pack-{file:[0-9a-f]{40,64}}.idx", describe)
		e.GET("/objects/pack/{name}.idx", describe)
		sha := strings.Repeat("ab", 20)
		checkRoutes(t, e, []routeCase{
			{http.MethodGet, "/objects/pack/pack-" + sha + ".pack", http.StatusOK, "/objects/pack/pack-{file:[0-9a-f]{40,64}}.pack file=" + sha},
			{http.MethodGet, "/objects/pack/pack-" + sha + ".idx", http.StatusOK, "/objects/pack/pack-{file:[0-9a-f]{40,64}}.idx file=" + sha},
			{http.MethodGet, "/objects/pack/pack-" + sha[1:] + ".pack", http.StatusNotFound, ""},
			{http.MethodGet, "/objects/pack/pack-xyz.idx", http.StatusOK, "/objects/pack/{name}.idx name=pack-xyz"},
		})
	})
}

// A request that fails below a compound pattern child resumes at the next sibling with the search index and the k
// values from before the child (premise P5).
func TestRouterCompoundBacktrack(t *testing.T) {
	routes := []string{"/s/{a:[a-z]+}.{b}/x", "/s/{c}.{d}/y"}
	for name, order := range map[string][]string{"in order": routes, "reversed": reversed(routes)} {
		t.Run(name, func(t *testing.T) {
			e := segmentParamServer(echo.RouterConfig{})
			for _, path := range order {
				e.GET(path, describe)
			}
			checkRoutes(t, e, []routeCase{
				{http.MethodGet, "/s/k.v/y", http.StatusOK, "/s/{c}.{d}/y c=k d=v"},
				{http.MethodGet, "/s/k.v/x", http.StatusOK, "/s/{a:[a-z]+}.{b}/x a=k b=v"},
				{http.MethodGet, "/s/K.v/x", http.StatusNotFound, ""},
				{http.MethodGet, "/s/k.v/z", http.StatusNotFound, ""},
			})
		})
	}
	// below a compound node, an inline verb split is still retried with the right search index
	e := segmentParamServer(echo.RouterConfig{})
	e.GET(`/t/{a}.{b}/:name\:run`, describe)
	e.GET(`/t/{a}.{b}/:name\:run/now`, describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/t/x.y/job:run", http.StatusOK, `/t/{a}.{b}/:name\:run a=x b=y name=job`},
		{http.MethodGet, "/t/x.y/job:run/now", http.StatusOK, `/t/{a}.{b}/:name\:run/now a=x b=y name=job`},
		{http.MethodGet, "/t/x.y/a:b:run", http.StatusOK, `/t/{a}.{b}/:name\:run a=x b=y name=a:b`},
	})
	// a wildcard that fails below a compound node, below an inline verb split: routing walks back over the compound
	// node's values and literal text to the split, and retries the param with the rest of the path
	e = segmentParamServer(echo.RouterConfig{})
	e.PUT(`/j/:name\:run/{a}.{b}/*`, describe)
	e.GET("/j/:name", describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodPut, "/j/x:run/k.v/z", http.StatusOK, `/j/:name\:run/{a}.{b}/* name=x a=k b=v *=z`},
		{http.MethodGet, "/j/x:run/k.v/z", http.StatusOK, "/j/:name name=x:run/k.v/z"},
	})
}

// An unconstrained value in a compound segment may be empty, except at the end of the path, as MX Code matches today.
func TestRouterCompoundEmptyValues(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/e/{a}.{b}", describe)
	e.GET("/f/{a}.{b}/t", describe)
	e.GET("/g/{a:[a-z]*}.{b:[a-z]*}/t", describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/e/.x", http.StatusOK, "/e/{a}.{b} a= b=x"},
		{http.MethodGet, "/e/x.", http.StatusNotFound, ""},
		{http.MethodGet, "/f/x./t", http.StatusOK, "/f/{a}.{b}/t a=x b="},
		{http.MethodGet, "/g/x.y/t", http.StatusOK, "/g/{a:[a-z]*}.{b:[a-z]*}/t a=x b=y"},
		{http.MethodGet, "/g/.y/t", http.StatusNotFound, ""}, // a constrained value is never empty, even if expr allows it
		{http.MethodGet, "/g/x./t", http.StatusNotFound, ""},
	})
}

// A compound value comes from the path the router selects: by default the raw path, in which an encoded slash stays
// inside the segment.
func TestRouterCompoundRawPath(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/f/{name}.{ext}", describe)
	checkRoutes(t, e, []routeCase{{http.MethodGet, "/f/a%2Fb.txt", http.StatusOK, "/f/{name}.{ext} name=a%2Fb ext=txt"}})
	e = segmentParamServer(echo.RouterConfig{UnescapePathParamValues: true})
	e.GET("/f/{name}.{ext}", describe)
	checkRoutes(t, e, []routeCase{{http.MethodGet, "/f/a%2Fb.txt", http.StatusOK, "/f/{name}.{ext} name=a/b ext=txt"}})
	e = segmentParamServer(echo.RouterConfig{UseEscapedPathForMatching: true})
	e.GET("/f/{name}.{ext}", describe)
	checkRoutes(t, e, []routeCase{{http.MethodGet, "/f/a%2Fb.txt", http.StatusNotFound, ""}})
}

// A compound route is a route like the others for Routes, Reverse, 405, automatic HEAD, Remove and groups, and
// routes that differ only in parameter names share its node.
func TestRouterCompoundRouteInfo(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{AutoHandleHEAD: true})
	path := "/commit/{sha:[a-f0-9]{4,64}}.{ext:diff|patch}"
	ri := e.GET(path, describe)
	assert.Equal(t, []string{"sha", "ext"}, ri.Parameters)
	assert.Equal(t, "/commit/abcd.diff", ri.Reverse("abcd", "diff"))
	got, err := e.Router().Routes().FindByMethodPath(http.MethodGet, path)
	require.NoError(t, err)
	assert.Equal(t, []string{"sha", "ext"}, got.Parameters)

	e.PUT("/commit/{id:[a-f0-9]{4,64}}.{format:diff|patch}", describe) // the same node, other names
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/commit/abcd.diff", http.StatusOK, path + " sha=abcd ext=diff"},
		{http.MethodPut, "/commit/abcd.diff", http.StatusOK, "/commit/{id:[a-f0-9]{4,64}}.{format:diff|patch} id=abcd format=diff"},
		{http.MethodHead, "/commit/abcd.diff", http.StatusOK, ""},
		{http.MethodPost, "/commit/abcd.diff", http.StatusMethodNotAllowed, ""},
	})
	rec := serveSegmentParam(e, http.MethodPost, "/commit/abcd.diff")
	assert.Equal(t, "OPTIONS, GET, HEAD, PUT", rec.Header().Get(echo.HeaderAllow))

	require.NoError(t, e.Router().Remove(http.MethodGet, path))
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/commit/abcd.diff", http.StatusMethodNotAllowed, ""},
		{http.MethodPut, "/commit/abcd.diff", http.StatusOK, "/commit/{id:[a-f0-9]{4,64}}.{format:diff|patch} id=abcd format=diff"},
	})
	require.NoError(t, e.Router().Remove(http.MethodPut, "/commit/{id:[a-f0-9]{4,64}}.{format:diff|patch}"))
	checkRoutes(t, e, []routeCase{{http.MethodPut, "/commit/abcd.diff", http.StatusNotFound, ""}})
	assert.Empty(t, e.Router().Routes())
}

// Remove takes one compound sibling away and keeps the order of the others.
func TestRouterCompoundRemoveSibling(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/v/{p}.json", describe)
	e.GET("/v/{p}~dev.json", describe)
	e.GET("/v/{p}~dev~beta.json", describe)
	require.NoError(t, e.Router().Remove(http.MethodGet, "/v/{p}~dev.json"))
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/v/a~dev~beta.json", http.StatusOK, "/v/{p}~dev~beta.json p=a"},
		{http.MethodGet, "/v/a~dev.json", http.StatusOK, "/v/{p}.json p=a~dev"},
		{http.MethodGet, "/v/a.json", http.StatusOK, "/v/{p}.json p=a"},
	})
	assert.Error(t, e.Router().Remove(http.MethodGet, "/v/{p}~dev.json"))
}

// A group prefix may end with a compound segment; its middleware's not-found routes are added below the pattern node.
func TestRouterCompoundGroup(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	g := e.Group("/dl/{name}-{version}.tgz", func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("X-Group", c.Param("name")+"@"+c.Param("version"))
			return next(c)
		}
	})
	g.GET("", describe)
	g.GET("/sig", describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/dl/pad-1.tgz", http.StatusOK, "/dl/{name}-{version}.tgz name=pad version=1"},
		{http.MethodGet, "/dl/pad-1.tgz/sig", http.StatusOK, "/dl/{name}-{version}.tgz/sig name=pad version=1"},
	})
	rec := serveSegmentParam(e, http.MethodGet, "/dl/pad-1.tgz/other")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, "pad@1", rec.Header().Get("X-Group"), "the group's not-found route did not match")
}

// Car A1's refusals that car A2 routes: text after a brace parameter, with or without an expression.
func TestRouterCompoundFormerRefusals(t *testing.T) {
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/a/{a}.{b}", describe)
	e.GET("/b/{a}.rss", describe)
	e.GET("/c/{a:[0-9]+}.rss", describe)
	e.GET(`/d/{a:[0-9]+}\:verb`, describe)
	checkRoutes(t, e, []routeCase{
		{http.MethodGet, "/a/x.y", http.StatusOK, "/a/{a}.{b} a=x b=y"},
		{http.MethodGet, "/b/x.rss", http.StatusOK, "/b/{a}.rss a=x"},
		{http.MethodGet, "/b/x.rss.bak", http.StatusNotFound, ""}, // the literal text must end the segment
		{http.MethodGet, "/c/12.rss", http.StatusOK, "/c/{a:[0-9]+}.rss a=12"},
		{http.MethodGet, "/c/x.rss", http.StatusNotFound, ""},
		{http.MethodGet, "/d/12:verb", http.StatusOK, `/d/{a:[0-9]+}\:verb a=12`},
		{http.MethodGet, "/d/12:other", http.StatusNotFound, ""},
	})
}
