// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package echo

import (
	"reflect"
	"runtime"
	"slices"

	"code.jonnify.com/mx-echo/v7/route"
)

// Route contains information to adding/registering new route with the router.
// Method+Path pair uniquely identifies the Route. It is mandatory to provide Method+Path fields.
type Route struct {
	Method string
	Path   string
	Name   string

	// HandlerFunc is a function that handles HTTP requests. This could be left nil when the Router implementation allows
	// fallback to default/global handlers in certain situations.
	Handler     HandlerFunc
	Middlewares []MiddlewareFunc

	// allowOverwrite permits this route to replace an existing route with the same method+path,
	// overriding the router's AllowOverwritingRoute config for this specific registration.
	allowOverwrite bool
}

// ToRouteInfo converts Route to RouteInfo
func (r Route) ToRouteInfo(params []string) RouteInfo {
	name := r.Name
	if name == "" {
		name = r.Method + ":" + r.Path
	}

	return RouteInfo{
		Method:     r.Method,
		Path:       r.Path,
		Parameters: append([]string(nil), params...),
		Name:       name,
	}
}

// WithPrefix recreates Route with added group prefix and group middlewares it is grouped to.
func (r Route) WithPrefix(pathPrefix string, middlewares []MiddlewareFunc) Route {
	r.Path = pathPrefix + r.Path

	if len(middlewares) > 0 {
		r.Middlewares = slices.Concat(middlewares, r.Middlewares)
	}
	return r
}

// RouteInfo describes a registered route. This and the other route aliases
// retain their Echo names in source. Reflection reports the route package.
type RouteInfo = route.RouteInfo

// Routes is an ordered collection of registered routes.
type Routes = route.Routes

// PathValue pairs a path parameter name with its captured value.
type PathValue = route.PathValue

// PathValues holds path parameters in capture order.
type PathValues = route.PathValues

// HandlerName returns string name for given function.
func HandlerName(h HandlerFunc) string {
	t := reflect.ValueOf(h).Type()
	if t.Kind() == reflect.Func {
		return runtime.FuncForPC(reflect.ValueOf(h).Pointer()).Name()
	}
	return t.String()
}
