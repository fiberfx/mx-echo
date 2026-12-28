// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echootel_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"code.jonnify.com/mx-echo/middleware/echootel/v7"
	"code.jonnify.com/mx-echo/v7"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func Example() {
	spans := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	e := echo.New()
	e.Use(echootel.NewMiddlewareWithConfig(echootel.Config{ServerName: "api.example.com", TracerProvider: provider}))
	e.GET("/hello/:name", func(c *echo.Context) error { return c.String(http.StatusOK, "hello") })

	e.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/hello/ada", nil))
	for _, span := range spans.Ended() {
		fmt.Println(span.Name(), span.InstrumentationScope().Name)
	}
	// Output:
	// GET /hello/:name code.jonnify.com/mx-echo/middleware/echootel/v7
}
