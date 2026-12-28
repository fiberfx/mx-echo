// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package middleware

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"code.jonnify.com/mx-echo/v7"
	"github.com/stretchr/testify/assert"
)

// plainRateLimiterStore implements only Allow, so the contract tests exercise
// the fallback path without depending on a particular limiter or clock.
type plainRateLimiterStore struct {
	limit      int
	calls      int
	identifier string
	err        error
}

func (s *plainRateLimiterStore) Allow(identifier string) (bool, error) {
	s.calls++
	s.identifier = identifier
	return s.calls <= s.limit, s.err
}

func TestRateLimiter_plainStoreUsesAllow(t *testing.T) {
	store := &plainRateLimiterStore{err: errors.New("store unavailable")}
	mw := RateLimiterWithConfig(RateLimiterConfig{
		Store:               store,
		IdentifierExtractor: func(*echo.Context) (string, error) { return "client", nil },
		DenyHandler: func(_ *echo.Context, identifier string, err error) error {
			assert.Equal(t, "client", identifier)
			return err
		},
	})
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder())
	err := mw(func(*echo.Context) error {
		t.Fatal("denied request reached the handler")
		return nil
	})(c)
	assert.ErrorIs(t, err, store.err)
	assert.Equal(t, 1, store.calls)
	assert.Equal(t, "client", store.identifier)
}

func TestRateLimiter(t *testing.T) {
	e := echo.New()

	handler := func(c *echo.Context) error {
		return c.String(http.StatusOK, "test")
	}

	store := &plainRateLimiterStore{limit: 3}

	mw := RateLimiterWithConfig(RateLimiterConfig{Store: store})

	testCases := []struct {
		id        string
		expectErr string
	}{
		{id: "127.0.0.1"},
		{id: "127.0.0.1"},
		{id: "127.0.0.1"},
		{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
		{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
		{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
		{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
	}

	for _, tc := range testCases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Add(echo.HeaderXRealIP, tc.id)

		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := mw(handler)(c)
		if tc.expectErr != "" {
			assert.EqualError(t, err, tc.expectErr)
		} else {
			assert.NoError(t, err)
		}
		assert.Equal(t, http.StatusOK, rec.Code)
	}
}

func TestMustRateLimiterWithConfig_panicBehaviour(t *testing.T) {
	store := &plainRateLimiterStore{limit: 3}

	assert.Panics(t, func() {
		RateLimiterWithConfig(RateLimiterConfig{})
	})

	assert.NotPanics(t, func() {
		RateLimiterWithConfig(RateLimiterConfig{Store: store})
	})
}

func TestRateLimiterWithConfig(t *testing.T) {
	store := &plainRateLimiterStore{limit: 3}

	e := echo.New()

	handler := func(c *echo.Context) error {
		return c.String(http.StatusOK, "test")
	}

	mw, err := RateLimiterConfig{
		IdentifierExtractor: func(c *echo.Context) (string, error) {
			id := c.Request().Header.Get(echo.HeaderXRealIP)
			if id == "" {
				return "", errors.New("invalid identifier")
			}
			return id, nil
		},
		DenyHandler: func(ctx *echo.Context, identifier string, err error) error {
			return ctx.JSON(http.StatusForbidden, nil)
		},
		ErrorHandler: func(ctx *echo.Context, err error) error {
			return ctx.JSON(http.StatusBadRequest, nil)
		},
		Store: store,
	}.ToMiddleware()
	assert.NoError(t, err)

	testCases := []struct {
		id   string
		code int
	}{
		{"127.0.0.1", http.StatusOK},
		{"127.0.0.1", http.StatusOK},
		{"127.0.0.1", http.StatusOK},
		{"127.0.0.1", http.StatusForbidden},
		{"", http.StatusBadRequest},
		{"127.0.0.1", http.StatusForbidden},
		{"127.0.0.1", http.StatusForbidden},
	}

	for _, tc := range testCases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Add(echo.HeaderXRealIP, tc.id)

		rec := httptest.NewRecorder()

		c := e.NewContext(req, rec)

		err := mw(handler)(c)

		assert.NoError(t, err)
		assert.Equal(t, tc.code, rec.Code)
	}
}

func TestRateLimiterWithConfig_defaultDenyHandler(t *testing.T) {
	store := &plainRateLimiterStore{limit: 3}

	e := echo.New()

	handler := func(c *echo.Context) error {
		return c.String(http.StatusOK, "test")
	}

	mw, err := RateLimiterConfig{
		IdentifierExtractor: func(c *echo.Context) (string, error) {
			id := c.Request().Header.Get(echo.HeaderXRealIP)
			if id == "" {
				return "", errors.New("invalid identifier")
			}
			return id, nil
		},
		Store: store,
	}.ToMiddleware()
	assert.NoError(t, err)

	testCases := []struct {
		id        string
		expectErr string
	}{
		{id: "127.0.0.1"},
		{id: "127.0.0.1"},
		{id: "127.0.0.1"},
		{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
		{expectErr: "code=403, message=error while extracting identifier, err=invalid identifier"},
		{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
		{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
	}

	for _, tc := range testCases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Add(echo.HeaderXRealIP, tc.id)

		rec := httptest.NewRecorder()

		c := e.NewContext(req, rec)

		err := mw(handler)(c)
		if tc.expectErr != "" {
			assert.EqualError(t, err, tc.expectErr)
		} else {
			assert.NoError(t, err)
		}
		assert.Equal(t, http.StatusOK, rec.Code)
	}
}

func TestRateLimiterWithConfig_defaultConfig(t *testing.T) {
	{
		store := &plainRateLimiterStore{limit: 3}

		e := echo.New()

		handler := func(c *echo.Context) error {
			return c.String(http.StatusOK, "test")
		}

		mw, err := RateLimiterConfig{
			Store: store,
		}.ToMiddleware()
		assert.NoError(t, err)

		testCases := []struct {
			id        string
			expectErr string
		}{
			{id: "127.0.0.1"},
			{id: "127.0.0.1"},
			{id: "127.0.0.1"},
			{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
			{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
			{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
			{id: "127.0.0.1", expectErr: "code=429, message=rate limit exceeded"},
		}

		for _, tc := range testCases {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Add(echo.HeaderXRealIP, tc.id)

			rec := httptest.NewRecorder()

			c := e.NewContext(req, rec)

			err := mw(handler)(c)
			if tc.expectErr != "" {
				assert.EqualError(t, err, tc.expectErr)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, http.StatusOK, rec.Code)
		}
	}
}

func TestRateLimiterWithConfig_skipper(t *testing.T) {
	e := echo.New()

	var beforeFuncRan bool
	handler := func(c *echo.Context) error {
		return c.String(http.StatusOK, "test")
	}
	store := &plainRateLimiterStore{limit: 5}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Add(echo.HeaderXRealIP, "127.0.0.1")

	rec := httptest.NewRecorder()

	c := e.NewContext(req, rec)

	mw, err := RateLimiterConfig{
		Skipper: func(c *echo.Context) bool {
			return true
		},
		BeforeFunc: func(c *echo.Context) {
			beforeFuncRan = true
		},
		Store: store,
		IdentifierExtractor: func(ctx *echo.Context) (string, error) {
			return "127.0.0.1", nil
		},
	}.ToMiddleware()
	assert.NoError(t, err)

	err = mw(handler)(c)

	assert.NoError(t, err)
	assert.False(t, beforeFuncRan)
	assert.Zero(t, store.calls)
}

func TestRateLimiterWithConfig_skipperNoSkip(t *testing.T) {
	e := echo.New()

	var beforeFuncRan bool
	handler := func(c *echo.Context) error {
		return c.String(http.StatusOK, "test")
	}
	store := &plainRateLimiterStore{limit: 5}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Add(echo.HeaderXRealIP, "127.0.0.1")

	rec := httptest.NewRecorder()

	c := e.NewContext(req, rec)

	mw, err := RateLimiterConfig{
		Skipper: func(c *echo.Context) bool {
			return false
		},
		BeforeFunc: func(c *echo.Context) {
			beforeFuncRan = true
		},
		Store: store,
		IdentifierExtractor: func(ctx *echo.Context) (string, error) {
			return "127.0.0.1", nil
		},
	}.ToMiddleware()
	assert.NoError(t, err)

	assert.NoError(t, mw(handler)(c))
	assert.True(t, beforeFuncRan)
	assert.Equal(t, 1, store.calls)
}

func TestRateLimiterWithConfig_beforeFunc(t *testing.T) {
	e := echo.New()

	handler := func(c *echo.Context) error {
		return c.String(http.StatusOK, "test")
	}

	var beforeRan bool
	store := &plainRateLimiterStore{limit: 3}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Add(echo.HeaderXRealIP, "127.0.0.1")

	rec := httptest.NewRecorder()

	c := e.NewContext(req, rec)

	mw, err := RateLimiterConfig{
		BeforeFunc: func(c *echo.Context) {
			beforeRan = true
		},
		Store: store,
		IdentifierExtractor: func(ctx *echo.Context) (string, error) {
			return "127.0.0.1", nil
		},
	}.ToMiddleware()
	assert.NoError(t, err)

	err = mw(handler)(c)

	assert.NoError(t, err)
	assert.Equal(t, true, beforeRan)
}

func TestIdentifyByNetwork(t *testing.T) {
	for _, tc := range []struct{ remote, want string }{
		{"192.0.2.7:1234", "192.0.2.7"},
		{"[::ffff:192.0.2.7]:1234", "192.0.2.7"},
		{"[2001:db8:1:2:3:4:5:6]:1234", "2001:db8:1:2::/64"},
		{"[2001:db8:1:2:ffff::]:1234", "2001:db8:1:2::/64"},
		{"[2001:db8:1:3::1]:1234", "2001:db8:1:3::/64"},
		{"[fe80::1%eth0]:1234", "fe80::/64"},
		{"[64:ff9b::192.0.2.7]:1234", "192.0.2.7"},
		{"[64:ff9b::1:c000:207]:1234", "64:ff9b::/64"}, // past the /96
		{"a-socket", "a-socket"},
	} {
		e := echo.New()
		var got string
		e.IPExtractor = func(r *http.Request) string {
			if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				return host
			}
			return r.RemoteAddr
		}
		e.GET("/", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) }, RateLimiterWithConfig(RateLimiterConfig{
			IdentifierExtractor: IdentifyByNetwork,
			Store:               storeFunc(func(identifier string) (bool, error) { got = identifier; return true, nil }),
		}))
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tc.remote
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		assert.Equal(t, http.StatusNoContent, w.Code)
		assert.Equal(t, tc.want, got, tc.remote)
	}
}

type storeFunc func(identifier string) (bool, error)

func (f storeFunc) Allow(identifier string) (bool, error) { return f(identifier) }
