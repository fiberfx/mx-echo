// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echoprometheus_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"code.jonnify.com/mx-echo/middleware/echoprometheus/v7"
	"code.jonnify.com/mx-echo/v7"
	"github.com/prometheus/client_golang/prometheus"
)

func Example() {
	registry := prometheus.NewRegistry()
	e := echo.New()
	e.Use(echoprometheus.NewMiddlewareWithConfig(echoprometheus.MiddlewareConfig{Subsystem: "myapp", Registerer: registry}))
	e.GET("/metrics", echoprometheus.NewHandlerWithConfig(echoprometheus.HandlerConfig{Gatherer: registry}))
	e.GET("/hello/:name", func(c *echo.Context) error { return c.String(http.StatusOK, "hello") })

	e.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/hello/ada", nil))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for line := range strings.Lines(rec.Body.String()) {
		if strings.HasPrefix(line, "myapp_requests_total") {
			fmt.Print(line)
		}
	}
	// Output:
	// myapp_requests_total{code="200",host="example.com",method="GET",url="/hello/:name"} 1
}
