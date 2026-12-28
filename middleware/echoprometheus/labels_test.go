// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echoprometheus

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"code.jonnify.com/mx-echo/v7"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The path of an unknown route, the Host and the method come from the client, and each new value is a new series that
// stays in memory. The configuration that the README gives for a public server holds one series, whatever they are.
func TestLabelsOfAPublicServer(t *testing.T) {
	series := func(config MiddlewareConfig) int {
		registry := prometheus.NewRegistry()
		config.Registerer = registry
		mw, err := config.ToMiddleware()
		require.NoError(t, err)
		e := echo.New()
		e.Use(mw)
		for i := range 50 {
			req := httptest.NewRequest(fmt.Sprintf("M%d", i), fmt.Sprintf("/no/%d", i), nil)
			req.Host = fmt.Sprintf("h%d.example", i)
			e.ServeHTTP(httptest.NewRecorder(), req)
		}
		families, err := registry.Gather()
		require.NoError(t, err)
		for _, family := range families {
			if family.GetName() == "echo_requests_total" {
				return len(family.GetMetric())
			}
		}
		return 0
	}
	assert.Equal(t, 50, series(MiddlewareConfig{}))
	assert.Equal(t, 1, series(MiddlewareConfig{
		DoNotUseRequestPathFor404: true,
		LabelFuncs: map[string]LabelValueFunc{
			"host": func(*echo.Context, error) string { return "api.example.com" },
			"method": func(c *echo.Context, _ error) string {
				switch m := c.Request().Method; m {
				case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
					return m
				}
				return "other"
			},
		},
	}))
}
