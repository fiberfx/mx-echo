// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echojwt_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"code.jonnify.com/mx-echo/middleware/echojwt/v7"
	"code.jonnify.com/mx-echo/v7"
	"github.com/golang-jwt/jwt/v5"
)

func Example() {
	secret := []byte("a secret of at least 32 random bytes")
	e := echo.New()
	e.Use(echojwt.JWT(secret))
	e.GET("/", func(c *echo.Context) error {
		token, err := echo.ContextGet[*jwt.Token](c, "user")
		if err != nil {
			return echo.ErrUnauthorized.Wrap(err)
		}
		subject, err := token.Claims.GetSubject()
		if err != nil {
			return err
		}
		return c.String(http.StatusOK, "hello, "+subject)
	})

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "ada"}).SignedString(secret)
	if err != nil {
		panic(err)
	}
	for _, token := range []string{signed, "forged"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		fmt.Println(rec.Code, rec.Body)
	}
	// Output:
	// 200 hello, ada
	// 401 {"message":"invalid or expired jwt"}
}
