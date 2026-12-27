// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package ratemem_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"code.jonnify.com/mx-echo/middleware/ratemem/v7"
	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/middleware"
)

func ExampleConfig_maxVisitors() {
	e := echo.New()
	e.Use(middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Store:               ratemem.NewWithConfig(ratemem.Config{Rate: 20, MaxVisitors: 10_000}),
		IdentifierExtractor: middleware.IdentifyByNetwork,
	}))
	e.GET("/", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })

	// One IPv6 host asks from a new address each time, and still has one limit.
	for i := range 21 {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = fmt.Sprintf("[2001:db8::%x]:1234", i)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, r)
		if i >= 19 {
			fmt.Println(rec.Code)
		}
	}
	// Output:
	// 200
	// 429
}

func ExampleNewWithConfig() {
	// Each client can send three requests immediately, then one per minute.
	store := ratemem.NewWithConfig(ratemem.Config{
		Rate:  1.0 / 60,
		Burst: 3,
	})
	e := echo.New()
	e.GET("/", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	}, middleware.RateLimiter(store))

	for range 4 {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		fmt.Println(rec.Code, rec.Header().Get(middleware.HeaderXRateLimitRemaining))
	}
	// Output:
	// 200 2
	// 200 1
	// 200 0
	// 429 0
}
