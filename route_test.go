// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package echo

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

var myNamedHandler = func(c *Context) error {
	return nil
}

type NameStruct struct {
}

func (n *NameStruct) getUsers(c *Context) error {
	return nil
}

func TestHandlerName(t *testing.T) {
	myNameFuncVar := func(c *Context) error {
		return nil
	}

	tmp := NameStruct{}

	var testCases = []struct {
		name            string
		whenHandlerFunc HandlerFunc
		expect          string
	}{
		{
			name: "ok, func as anonymous func",
			whenHandlerFunc: func(c *Context) error {
				return nil
			},
			expect: "code.jonnify.com/mx-echo/v7.TestHandlerName.func2",
		},
		{
			name:            "ok, func as named package variable",
			whenHandlerFunc: myNamedHandler,
			expect:          "code.jonnify.com/mx-echo/v7.init.func4",
		},
		{
			name:            "ok, func as named function variable",
			whenHandlerFunc: myNameFuncVar,
			expect:          "code.jonnify.com/mx-echo/v7.TestHandlerName.func1",
		},
		{
			name:            "ok, func as struct method",
			whenHandlerFunc: tmp.getUsers,
			expect:          "code.jonnify.com/mx-echo/v7.(*NameStruct).getUsers-fm",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			name := HandlerName(tc.whenHandlerFunc)
			assert.Equal(t, tc.expect, name)
		})
	}
}

func TestRoute_ToRouteInfo(t *testing.T) {
	var testCases = []struct {
		expect     RouteInfo
		given      Route
		name       string
		whenParams []string
	}{
		{
			name: "ok, no params, with name",
			given: Route{
				Method: http.MethodGet,
				Path:   "/test",
				Handler: func(c *Context) error {
					return c.String(http.StatusTeapot, "OK")
				},
				Middlewares: nil,
				Name:        "test route",
			},
			expect: RouteInfo{
				Method:     http.MethodGet,
				Path:       "/test",
				Parameters: nil,
				Name:       "test route",
			},
		},
		{
			name: "ok, params",
			given: Route{
				Method: http.MethodGet,
				Path:   "users/:id/:file", // no slash prefix
				Handler: func(c *Context) error {
					return c.String(http.StatusTeapot, "OK")
				},
				Middlewares: nil,
				Name:        "",
			},
			whenParams: []string{"id", "file"},
			expect: RouteInfo{
				Method:     http.MethodGet,
				Path:       "users/:id/:file",
				Parameters: []string{"id", "file"},
				Name:       "GET:users/:id/:file",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ri := tc.given.ToRouteInfo(tc.whenParams)
			assert.Equal(t, tc.expect, ri)
		})
	}
}

func TestRoute_ForGroup(t *testing.T) {
	route := Route{
		Method: http.MethodGet,
		Path:   "/test",
		Handler: func(c *Context) error {
			return c.String(http.StatusTeapot, "OK")
		},
		Middlewares: nil,
		Name:        "test route",
	}

	mw := func(next HandlerFunc) HandlerFunc {
		return func(c *Context) error {
			return next(c)
		}
	}
	r := route.WithPrefix("/users", []MiddlewareFunc{mw})

	assert.Equal(t, r.Method, http.MethodGet)
	assert.Equal(t, r.Path, "/users/test")
	assert.NotNil(t, r.Handler)
	assert.Len(t, r.Middlewares, 1)
	assert.Equal(t, r.Name, "test route")
}

func TestRoute_WithPrefixCopiesMiddleware(t *testing.T) {
	mw := func(next HandlerFunc) HandlerFunc { return next }
	groupMiddleware := make([]MiddlewareFunc, 1, 2)
	groupMiddleware[0] = mw
	route := Route{Middlewares: []MiddlewareFunc{mw}}
	groupRoute := route.WithPrefix("/users", groupMiddleware)

	groupMiddleware[0] = nil
	route.Middlewares[0] = nil
	if assert.Len(t, groupRoute.Middlewares, 2) {
		assert.NotNil(t, groupRoute.Middlewares[0])
		assert.NotNil(t, groupRoute.Middlewares[1])
	}
}
