// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

// Package httpadapter runs net/http middleware around native Echo handlers.
// Use echo.WrapHandler to register a net/http handler as an endpoint.
package httpadapter

import (
	"context"
	"net/http"

	"code.jonnify.com/mx-echo/v7"
)

// Pointers to this non-zero-sized type give each wrapper its own context key.
type invocationKey byte

type invocation struct {
	ctx  *echo.Context
	next echo.HandlerFunc
	err  error
}

// WrapMiddleware calls m once and shares the resulting HTTP handler across all
// endpoints using the returned middleware. Its state must be concurrency-safe.
//
// Middleware can short-circuit or call next synchronously with a wrapped writer
// and a request derived from the supplied request. Preserve its context, for
// example with r.WithContext(context.WithValue(r.Context(), key, value)).
// Dropping the binding makes next send HTTP 500. Calls with a saved request
// after the middleware returns are ignored.
func WrapMiddleware(m func(http.Handler) http.Handler) echo.MiddlewareFunc {
	key := new(invocationKey)
	chain := m(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call, ok := r.Context().Value(key).(*invocation)
		if !ok {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		c := call.ctx
		if c == nil {
			return // This request has already finished. Its writer may also be pooled.
		}
		c.SetRequest(r)
		c.SetResponse(echo.NewResponse(w, c.Echo().Logger))
		call.err = call.next(c)
	}))

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			call := &invocation{ctx: c, next: next}
			// A saved request must not keep the pooled context, handler or error alive.
			defer func() { *call = invocation{} }()

			req := c.Request()
			req.Pattern = c.Path()
			for _, p := range c.PathValues() {
				req.SetPathValue(p.Name, p.Value)
			}
			req = req.WithContext(context.WithValue(req.Context(), key, call))
			chain.ServeHTTP(c.Response(), req)
			return call.err
		}
	}
}
