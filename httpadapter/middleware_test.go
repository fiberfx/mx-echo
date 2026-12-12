// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package httpadapter_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/httpadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEchoWrapMiddleware(t *testing.T) {
	e := echo.New()

	var actualID string
	var actualPattern string
	e.Use(httpadapter.WrapMiddleware(func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actualID = r.PathValue("id")
			actualPattern = r.Pattern
			h.ServeHTTP(w, r)
		})
	}))

	e.GET("/:id", func(c *echo.Context) error {
		return c.String(http.StatusTeapot, "OK")
	})

	req := httptest.NewRequest(http.MethodGet, "/123", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusTeapot, rec.Code)
	assert.Equal(t, "OK", rec.Body.String())
	assert.Equal(t, "123", actualID)
	assert.Equal(t, "/:id", actualPattern)
}

func ExampleWrapMiddleware() {
	e := echo.New()
	e.Use(httpadapter.WrapMiddleware(func(next http.Handler) http.Handler {
		var count atomic.Int64
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Requests", strconv.FormatInt(count.Add(1), 10))
			next.ServeHTTP(w, r)
		})
	}))
	e.GET("/hello/:name", func(c *echo.Context) error {
		return c.String(http.StatusOK, "Hello "+c.Param("name"))
	})

	for _, name := range []string{"Ada", "Sam"} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/hello/"+name, nil))
		fmt.Println(rec.Header().Get("X-Requests"), rec.Body.String())
	}
	// Output:
	// 1 Hello Ada
	// 2 Hello Sam
}

func TestWrapMiddlewareLifetime(t *testing.T) {
	built := 0
	wrap := httpadapter.WrapMiddleware(func(next http.Handler) http.Handler {
		built++
		seen := 0
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen++
			assert.Equal(t, "/:id", r.Pattern)
			assert.Equal(t, "a%2Fb", r.PathValue("id"))
			w.Header().Set("X-Requests", strconv.Itoa(seen))
			next.ServeHTTP(w, r)
		})
	})
	assert.Equal(t, 1, built, "factory must run at WrapMiddleware")

	// Applying the wrapper directly exercises two different next functions.
	// Echo's global middleware alone sees only its prebuilt dispatcher.
	e := echo.New()
	first, second := errors.New("first"), errors.New("second")
	endpoint := func(err error) echo.HandlerFunc {
		return wrap(func(c *echo.Context) error {
			require.NoError(t, c.String(http.StatusOK, err.Error()))
			return err
		})
	}
	handlers := []echo.HandlerFunc{endpoint(first), endpoint(second)}
	assert.Equal(t, 1, built, "applying the wrapper must reuse the chain")
	for i, want := range []error{first, second} {
		rec := httptest.NewRecorder()
		c := e.NewContext(httptest.NewRequest(http.MethodGet, "/a%2Fb", nil), rec)
		c.SetPath("/:id")
		c.SetPathValues(echo.PathValues{{Name: "id", Value: "a%2Fb"}})
		assert.Same(t, want, handlers[i](c))
		assert.Equal(t, want.Error(), rec.Body.String())
		assert.Equal(t, strconv.Itoa(i+1), rec.Result().Header.Get("X-Requests"))
	}
	assert.Equal(t, 1, built)
}

type headerWriter struct {
	http.ResponseWriter
	value string
}

func (w headerWriter) WriteHeader(code int) {
	w.Header().Add("X-Writer", w.value)
	w.ResponseWriter.WriteHeader(code)
}

func TestWrapMiddlewareNestedNativeConflict(t *testing.T) {
	e := echo.New()
	type callerKey struct{}
	type nameKey struct{}
	built := 0
	e.Use(httpadapter.WrapMiddleware(func(next http.Handler) http.Handler {
		built++
		seen := 0
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen++
			w.Header().Set("X-Requests", strconv.Itoa(seen))
			ctx := context.WithValue(r.Context(), nameKey{}, r.PathValue("name"))
			next.ServeHTTP(headerWriter{w, "outer"}, r.WithContext(ctx))
		})
	}), httpadapter.WrapMiddleware(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			req := r.Clone(r.Context())
			req.Header.Set("X-Pattern", r.Pattern)
			next.ServeHTTP(headerWriter{w, "inner"}, req)
		})
	}))
	conflict := echo.NewHTTPError(http.StatusConflict, "native conflict")
	for _, prefix := range []string{"/native", "/other"} {
		e.GET(prefix+"/:name", func(c *echo.Context) error {
			r := c.Request()
			assert.Equal(t, prefix+"/:name", r.Header.Get("X-Pattern"))
			assert.Equal(t, prefix, r.Context().Value(callerKey{}))
			assert.Equal(t, "a%2Fb", r.Context().Value(nameKey{}))
			assert.ErrorIs(t, r.Context().Err(), context.Canceled)
			return conflict
		})
	}
	for i, prefix := range []string{"/native", "/other"} {
		ctx, cancel := context.WithCancel(context.WithValue(t.Context(), callerKey{}, prefix))
		cancel()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, prefix+"/a%2Fb", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Empty(t, req.Header.Get("X-Pattern"))
		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Contains(t, rec.Body.String(), "native conflict")
		assert.Equal(t, strconv.Itoa(i+1), rec.Result().Header.Get("X-Requests"))
		assert.Equal(t, []string{"inner", "outer"}, rec.Result().Header.Values("X-Writer"))
	}
	assert.Equal(t, 1, built)
}

func TestWrapMiddlewareBinding(t *testing.T) {
	var foreign http.Handler
	httpadapter.WrapMiddleware(func(next http.Handler) http.Handler {
		foreign = next
		return next
	})
	for _, tc := range []struct {
		name   string
		serve  func(http.Handler, http.ResponseWriter, *http.Request)
		status int
	}{
		{"short circuit", func(_ http.Handler, w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}, http.StatusForbidden},
		{"dropped context", func(next http.Handler, w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.Background()))
		}, http.StatusInternalServerError},
		{"wrong wrapper", func(_ http.Handler, w http.ResponseWriter, r *http.Request) {
			foreign.ServeHTTP(w, r)
		}, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wrap := httpadapter.WrapMiddleware(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					tc.serve(next, w, r)
				})
			})
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
			err := wrap(func(*echo.Context) error {
				t.Fatal("unexpected dispatch")
				return nil
			})(c)
			assert.NoError(t, err)
			assert.Equal(t, tc.status, rec.Code)
		})
	}
}

func TestWrapMiddlewareReplay(t *testing.T) {
	for _, panics := range []bool{false, true} {
		t.Run(fmt.Sprintf("panic=%t", panics), func(t *testing.T) {
			e := echo.New()
			c := e.AcquireContext()
			defer e.ReleaseContext(c)
			c.Reset(httptest.NewRequest(http.MethodGet, "/old", nil), httptest.NewRecorder())

			var saved http.Handler
			var req *http.Request
			var writer http.ResponseWriter
			wrap := httpadapter.WrapMiddleware(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					saved, writer, req = next, w, r
					next.ServeHTTP(w, r)
				})
			})
			calls := 0
			sentinel := errors.New("old")
			handle := wrap(func(c *echo.Context) error {
				calls++
				if panics {
					panic(sentinel)
				}
				return sentinel
			})
			if panics {
				require.PanicsWithValue(t, sentinel, func() { _ = handle(c) })
			} else {
				require.Same(t, sentinel, handle(c))
			}
			saved.ServeHTTP(writer, req)
			assert.Equal(t, 1, calls)

			// Reset the same object explicitly instead of relying on sync.Pool reuse.
			fresh := httptest.NewRequest(http.MethodGet, "/new", nil)
			rec := httptest.NewRecorder()
			c.Reset(fresh, rec)
			saved.ServeHTTP(writer, req)
			assert.Equal(t, 1, calls)
			assert.Same(t, fresh, c.Request())
			assert.Same(t, writer, c.Response())
			require.NoError(t, c.String(http.StatusCreated, "new"))
			assert.Equal(t, http.StatusCreated, rec.Code)
			assert.Equal(t, "new", rec.Body.String())
		})
	}
}

func TestWrapMiddlewareConcurrent(t *testing.T) {
	type key struct{}
	e := echo.New()
	const requests = 32
	var ready, group sync.WaitGroup
	ready.Add(requests)
	wrap := httpadapter.WrapMiddleware(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.URL.Path
			ctx := context.WithValue(r.Context(), key{}, id)
			ready.Done()
			ready.Wait()
			next.ServeHTTP(headerWriter{w, id}, r.WithContext(ctx))
		})
	})
	errorsByEndpoint := []error{errors.New("one"), errors.New("two")}
	var handlers []echo.HandlerFunc
	for _, sentinel := range errorsByEndpoint {
		handlers = append(handlers, wrap(func(c *echo.Context) error {
			ctx := c.Request().Context()
			assert.Equal(t, c.Request().URL.Path, ctx.Value(key{}))
			assert.NoError(t, c.String(http.StatusOK, sentinel.Error()+c.Request().URL.Path))
			return sentinel
		}))
	}
	for i := range requests {
		group.Go(func() {
			id := "/" + strconv.Itoa(i)
			rec := httptest.NewRecorder()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if i%3 == 0 {
				cancel()
			}
			c := e.NewContext(httptest.NewRequestWithContext(ctx, http.MethodGet, id, nil), rec)
			idx := i % len(handlers)
			assert.Same(t, errorsByEndpoint[idx], handlers[idx](c))
			assert.ErrorIs(t, c.Request().Context().Err(), ctx.Err())
			assert.Equal(t, errorsByEndpoint[idx].Error()+id, rec.Body.String())
			assert.Equal(t, id, rec.Result().Header.Get("X-Writer"))
		})
	}
	group.Wait()
}
