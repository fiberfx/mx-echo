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

func ExampleNewRateLimiterMemoryStoreWithConfig() {
	// Each client can send three requests immediately, then one per minute.
	store := ratemem.NewRateLimiterMemoryStoreWithConfig(ratemem.RateLimiterMemoryStoreConfig{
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
