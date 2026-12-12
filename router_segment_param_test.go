// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echo_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/httpadapter"
)

// parentView is what a parent middleware observed through the HTTP request: the values that an endpoint's
// middleware would read with r.PathValue and r.Pattern.
type parentView struct {
	calls   int
	name    string
	star    string
	pattern string
}

// probe returns a middleware that records the path values and the pattern it is given.
func (v *parentView) probe() echo.MiddlewareFunc {
	return httpadapter.WrapMiddleware(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			v.calls++
			v.name = r.PathValue("name")
			v.star = r.PathValue("*")
			v.pattern = r.Pattern
			next.ServeHTTP(w, r)
		})
	})
}

func segmentParamServer(cfg echo.RouterConfig) *echo.Echo {
	return echo.NewWithConfig(echo.Config{Router: echo.NewRouter(cfg)})
}

func serveSegmentParam(e *echo.Echo, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func itemHandler(c *echo.Context) error { return c.String(http.StatusOK, "name="+c.Param("name")) }

func anyHandler(c *echo.Context) error { return c.String(http.StatusOK, "any="+c.Param("*")) }

func TestRouterParamsMatchOneSegment(t *testing.T) {
	on := echo.RouterConfig{ParamsMatchOneSegment: true}

	t.Run("one segment matches", func(t *testing.T) {
		e := segmentParamServer(on)
		e.GET("/api/items/:name", itemHandler)
		rec := serveSegmentParam(e, http.MethodGet, "/api/items/a")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "name=a", rec.Body.String())
	})

	t.Run("encoded slash keeps its raw value", func(t *testing.T) {
		// UseEscapedPathForMatching is false, so the router matches URL.RawPath and an encoded slash stays inside the
		// segment. The value is the raw one: UnescapePathParamValues is false too.
		e := segmentParamServer(on)
		e.GET("/api/items/:name", itemHandler)
		rec := serveSegmentParam(e, http.MethodGet, "/api/items/a%2Fb")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "name=a%2Fb", rec.Body.String())
	})

	t.Run("two segments do not match and the parent sees nothing", func(t *testing.T) {
		e := segmentParamServer(on)
		var parent parentView
		e.Use(parent.probe())
		e.GET("/api/items/:name", itemHandler)
		rec := serveSegmentParam(e, http.MethodGet, "/api/items/a/b")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, 1, parent.calls, "the parent middleware must have run, or the empty values prove nothing")
		assert.Equal(t, "", parent.name)
		assert.Equal(t, "", parent.star)
		assert.Equal(t, "", parent.pattern)
	})

	t.Run("a sibling wildcard takes the rest", func(t *testing.T) {
		e := segmentParamServer(on)
		e.GET("/api/items/:name", itemHandler)
		e.GET("/api/items/*", anyHandler)
		rec := serveSegmentParam(e, http.MethodGet, "/api/items/a/b")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "any=a/b", rec.Body.String())
		rec = serveSegmentParam(e, http.MethodGet, "/api/items/a")
		assert.Equal(t, "name=a", rec.Body.String())
	})

	t.Run("a group's own not-found route answers", func(t *testing.T) {
		// Group.Use adds RouteNotFound /api/items/* so that the group's middleware runs on a miss. The router
		// finds that route, so the parent sees the group's pattern and an empty name; only e.Use sees Pattern "".
		e := segmentParamServer(on)
		var parent parentView
		g := e.Group("/api/items", parent.probe())
		g.GET("/:name", itemHandler)
		rec := serveSegmentParam(e, http.MethodGet, "/api/items/a/b")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, 1, parent.calls)
		assert.Equal(t, "", parent.name)
		assert.Equal(t, "a/b", parent.star)
		assert.Equal(t, "/api/items/*", parent.pattern)
		rec = serveSegmentParam(e, http.MethodGet, "/api/items/a")
		assert.Equal(t, "name=a", rec.Body.String())
	})

	t.Run("no Allow header when the path does not match", func(t *testing.T) {
		e := segmentParamServer(on)
		e.GET("/api/items/:name", itemHandler)
		rec := serveSegmentParam(e, http.MethodPost, "/api/items/a/b")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Empty(t, rec.Header().Values(echo.HeaderAllow))
	})
}

func TestRouterParamsMatchOneSegmentInlineVerb(t *testing.T) {
	// an inline verb as the param's only child used to give the param the rest of the path, as a leaf param does
	e := segmentParamServer(echo.RouterConfig{ParamsMatchOneSegment: true})
	var parent parentView
	e.Use(parent.probe())
	e.GET("/r/:name", func(c *echo.Context) error { return c.String(http.StatusOK, "get:"+c.Param("name")) })
	e.GET(`/r/:name\:cancel`, func(c *echo.Context) error { return c.String(http.StatusOK, "cancel:"+c.Param("name")) })

	rec := serveSegmentParam(e, http.MethodGet, "/r/a/b")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, 1, parent.calls)
	assert.Equal(t, "", parent.name)
	assert.Equal(t, "", parent.pattern)

	rec = serveSegmentParam(e, http.MethodGet, "/r/a")
	assert.Equal(t, "get:a", rec.Body.String())
	rec = serveSegmentParam(e, http.MethodGet, "/r/a:cancel")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "cancel:a", rec.Body.String())
}

func TestRouterParamsMatchOneSegmentEscapedPath(t *testing.T) {
	t.Run("UseEscapedPathForMatching makes an encoded slash a separator", func(t *testing.T) {
		// The router then matches the decoded URL.Path, in which %2F is already "/", so the parameter ends at it.
		// The documentation states this; the test pins it.
		e := segmentParamServer(echo.RouterConfig{ParamsMatchOneSegment: true, UseEscapedPathForMatching: true})
		e.GET("/api/items/:name", itemHandler)
		rec := serveSegmentParam(e, http.MethodGet, "/api/items/a%2Fb")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		rec = serveSegmentParam(e, http.MethodGet, "/api/items/a")
		assert.Equal(t, "name=a", rec.Body.String())
	})

	t.Run("UnescapePathParamValues still returns a/b for a%2Fb", func(t *testing.T) {
		// The parameter matches one raw segment, but its unescaped value can hold "/". The parent middleware sees the
		// same value the endpoint does.
		e := segmentParamServer(echo.RouterConfig{ParamsMatchOneSegment: true, UnescapePathParamValues: true})
		var parent parentView
		e.Use(parent.probe())
		e.GET("/api/items/:name", itemHandler)
		rec := serveSegmentParam(e, http.MethodGet, "/api/items/a%2Fb")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "name=a/b", rec.Body.String())
		assert.Equal(t, "a/b", parent.name)
	})
}

func TestRouterParamsMatchOneSegmentOffByDefault(t *testing.T) {
	// the default keeps a terminal parameter greedy: this pins the behaviour MX Echo had before the setting
	e := segmentParamServer(echo.RouterConfig{})
	e.GET("/api/items/:name", itemHandler)
	rec := serveSegmentParam(e, http.MethodGet, "/api/items/a/b")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "name=a/b", rec.Body.String())

	// and a method that has no route on the path is 405 with Allow, as before
	rec = serveSegmentParam(e, http.MethodPost, "/api/items/a/b")
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Equal(t, "OPTIONS, GET", rec.Header().Get(echo.HeaderAllow))

	// the inline verb sibling does not change that
	e = segmentParamServer(echo.RouterConfig{})
	e.GET("/r/:name", func(c *echo.Context) error { return c.String(http.StatusOK, "get:"+c.Param("name")) })
	e.GET(`/r/:name\:cancel`, func(c *echo.Context) error { return c.String(http.StatusOK, "cancel:"+c.Param("name")) })
	rec = serveSegmentParam(e, http.MethodGet, "/r/a/b")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "get:a/b", rec.Body.String())
}
