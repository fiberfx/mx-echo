// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echo

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A RouteNotFound route on a brace pattern outlives the removal of the route beside it, and can be removed by its method.
func TestRouterRemoveKeepsRouteNotFoundOfPattern(t *testing.T) {
	for _, path := range []string{"/u/{id:[0-9]+}", "/pkg/{name}.deb", "/v/:id"} {
		t.Run(path, func(t *testing.T) {
			url := map[string]string{"/u/{id:[0-9]+}": "/u/7", "/pkg/{name}.deb": "/pkg/x.deb", "/v/:id": "/v/7"}[path]
			e := New()
			body := func() string {
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
				return rec.Body.String()
			}
			e.GET(path, func(c *Context) error { return c.String(http.StatusOK, "route") })
			e.RouteNotFound(path, func(c *Context) error { return c.String(http.StatusNotFound, "custom") })
			assert.Equal(t, "route", body())
			assert.NoError(t, e.Router().Remove(http.MethodGet, path))
			assert.Equal(t, "custom", body())
			assert.NoError(t, e.Router().Remove(RouteNotFound, path))
			assert.NotEqual(t, "custom", body())
		})
	}
}
