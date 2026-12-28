// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echojwt_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"code.jonnify.com/mx-echo/middleware/echojwt/v7"
	"code.jonnify.com/mx-echo/v7"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A server whose secret is not set must not start: anybody can sign a token with the empty key.
func TestEmptySigningKeyIsRefused(t *testing.T) {
	for name, config := range map[string]echojwt.Config{
		"bytes":          {SigningKey: []byte("")},
		"nil bytes":      {SigningKey: []byte(nil)},
		"one of several": {SigningKeys: map[string]any{"a": []byte("secret"), "b": []byte("")}},
	} {
		t.Run(name, func(t *testing.T) {
			mw, err := config.ToMiddleware()
			require.Error(t, err)
			assert.Nil(t, mw)
			assert.Panics(t, func() { echojwt.WithConfig(config) })
		})
	}
	// ignored keys are not checked: KeyFunc takes their place
	_, err := echojwt.Config{SigningKey: []byte(""), KeyFunc: func(*jwt.Token) (any, error) { return []byte("k"), nil }}.ToMiddleware()
	assert.NoError(t, err)
}

func TestTokenOfAnotherKeyIsRefused(t *testing.T) {
	e := echo.New()
	e.Use(echojwt.JWT([]byte("secret")))
	e.GET("/", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })
	for key, want := range map[string]int{"secret": http.StatusNoContent, "other": http.StatusUnauthorized, "": http.StatusUnauthorized} {
		token, err := jwt.New(jwt.SigningMethodHS256).SignedString([]byte(key))
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, want, rec.Code, "key %q", key)
	}
}
