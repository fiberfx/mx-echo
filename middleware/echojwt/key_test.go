// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echojwt_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"code.jonnify.com/mx-echo/middleware/echojwt/v7"
	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/middleware"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A server whose secret is not set must not start: anybody can sign a token with the empty key.
func TestEmptySigningKeyIsRefused(t *testing.T) {
	for name, config := range map[string]echojwt.Config{
		"bytes":          {SigningKey: []byte("")},
		"nil bytes":      {SigningKey: []byte(nil)},
		"zero bytes":     {SigningKey: make([]byte, 32)},
		"one of several": {SigningKeys: map[string]any{"a": []byte("secret"), "b": []byte("")}},
		"in a set":       {SigningKey: jwt.VerificationKeySet{Keys: []jwt.VerificationKey{[]byte("secret"), []byte("")}}},
		"set of a kid":   {SigningKeys: map[string]any{"a": jwt.VerificationKeySet{Keys: []jwt.VerificationKey{[]byte(nil)}}}},
		"empty set":      {SigningKey: jwt.VerificationKeySet{}},
	} {
		t.Run(name, func(t *testing.T) {
			mw, err := config.ToMiddleware()
			require.Error(t, err)
			assert.Nil(t, mw)
			assert.Panics(t, func() { echojwt.WithConfig(config) })
		})
	}
	// a key that another one takes the place of is not checked
	_, err := echojwt.Config{SigningKey: []byte(""), KeyFunc: func(*jwt.Token) (any, error) { return []byte("k"), nil }}.ToMiddleware()
	assert.NoError(t, err)
	_, err = echojwt.Config{SigningKey: []byte(""), SigningKeys: map[string]any{"a": []byte("k")}}.ToMiddleware()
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

// serve gives the status of one request to a handler that answers 204 behind the middleware.
func serve(t *testing.T, config echojwt.Config, target, bearer string) int {
	t.Helper()
	mw, err := config.ToMiddleware()
	require.NoError(t, err)
	return serveWith(mw, target, bearer)
}

func serveWith(mw echo.MiddlewareFunc, target, bearer string) int {
	e := echo.New()
	e.Use(mw)
	e.GET("/", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if bearer != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Code
}

func signed(t *testing.T, key string) string {
	t.Helper()
	token, err := jwt.New(jwt.SigningMethodHS256).SignedString([]byte(key))
	require.NoError(t, err)
	return token
}

func TestEmptyKeyOfKeyFuncIsRefused(t *testing.T) {
	keys := func(k any) echojwt.Config {
		return echojwt.Config{KeyFunc: func(*jwt.Token) (any, error) { return k, nil }}
	}
	set := jwt.VerificationKeySet{Keys: []jwt.VerificationKey{[]byte("secret"), []byte("")}}
	assert.Equal(t, http.StatusUnauthorized, serve(t, keys([]byte("")), "/", signed(t, "")))
	assert.Equal(t, http.StatusUnauthorized, serve(t, keys(set), "/", signed(t, "")))
	assert.Equal(t, http.StatusNoContent, serve(t, keys([]byte("secret")), "/", signed(t, "secret")))
}

func TestKeySetTakesEachOfItsKeys(t *testing.T) {
	config := echojwt.Config{SigningKey: jwt.VerificationKeySet{Keys: []jwt.VerificationKey{[]byte("new"), []byte("old")}}}
	for key, want := range map[string]int{"new": http.StatusNoContent, "old": http.StatusNoContent, "other": http.StatusUnauthorized} {
		assert.Equal(t, want, serve(t, config, "/", signed(t, key)), key)
	}
}

func TestLookupWithoutAKnownSourceIsRefused(t *testing.T) {
	mw, err := echojwt.Config{SigningKey: []byte("secret"), TokenLookup: "cookies:token"}.ToMiddleware()
	assert.ErrorContains(t, err, "cookies:token")
	assert.Nil(t, mw)
	nothing := func(*echo.Context) ([]string, middleware.ExtractorSource, error) { return nil, "", nil }
	_, err = echojwt.Config{SigningKey: []byte("secret"), TokenLookup: "cookies:token", TokenLookupFuncs: []middleware.ValuesExtractor{nothing}}.ToMiddleware()
	assert.Error(t, err)
}

// An error handler that returns the error it gets must refuse, also when no extractor said why it found nothing.
func TestErrorHandlerNeverGetsNil(t *testing.T) {
	var got error
	code := serve(t, echojwt.Config{
		SigningKey: []byte("secret"),
		TokenLookupFuncs: []middleware.ValuesExtractor{
			func(*echo.Context) ([]string, middleware.ExtractorSource, error) { return nil, "", nil },
		},
		ErrorHandler:           func(_ *echo.Context, err error) error { got = err; return err },
		ContinueOnIgnoredError: true,
	}, "/", "")
	assert.NotEqual(t, http.StatusNoContent, code)
	assert.ErrorIs(t, got, echojwt.ErrJWTMissing)
}

func TestSharedTokenLookupFuncsStayApart(t *testing.T) {
	funcs := make([]middleware.ValuesExtractor, 1, 4)
	funcs[0] = func(*echo.Context) ([]string, middleware.ExtractorSource, error) { return nil, "", nil }
	config := echojwt.Config{SigningKey: []byte("secret"), TokenLookupFuncs: funcs, TokenLookup: "header:Authorization:Bearer "}
	first, err := config.ToMiddleware()
	require.NoError(t, err)
	config.TokenLookup = "query:token"
	_, err = config.ToMiddleware()
	require.NoError(t, err)
	token := signed(t, "secret")
	assert.Equal(t, http.StatusNoContent, serveWith(first, "/", token))
	assert.Equal(t, http.StatusUnauthorized, serveWith(first, "/?token="+token, ""))
}
