// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echoadapter_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/ecd/problem"
	"code.jonnify.com/mx-echo/v7/ecd/problem/echoadapter"
)

// ecdErr is an application error with a Problem method.
type ecdErr struct{ d problem.Details }

func (e ecdErr) Error() string            { return "ecd: " + e.d.Code }
func (e ecdErr) Problem() problem.Details { return e.d }

// bothErr implements Problem and echo.ProblemErrorer.
type bothErr struct{}

func (bothErr) Error() string { return "both" }
func (bothErr) Problem() problem.Details {
	return problem.Details{Type: "https://shop.example/p/both", Title: "Both", Status: 418, Code: "both"}
}
func (bothErr) ProblemError() *echo.ProblemError {
	return &echo.ProblemError{Type: "https://x.example/mx", Status: 409}
}

// wrapsMX is an ECD problem whose Unwrap returns an *echo.ProblemError.
type wrapsMX struct{}

func (wrapsMX) Error() string { return "wraps mx" }
func (wrapsMX) Problem() problem.Details {
	return problem.Details{Type: "https://shop.example/p/wrap", Title: "Wrap", Status: 422, Code: "wrap"}
}
func (wrapsMX) Unwrap() error { return &echo.ProblemError{Type: "https://x.example/mx", Status: 409} }

// mxErrorer implements echo.ProblemErrorer only.
type mxErrorer struct{}

func (mxErrorer) Error() string { return "mx errorer" }
func (mxErrorer) ProblemError() *echo.ProblemError {
	return &echo.ProblemError{Type: "https://x.example/errorer", Title: "Errorer", Status: 402, Detail: "pay"}
}

// newApp returns an app with the given handler installed over a plain fallback.
func newApp(t *testing.T, cfg echoadapter.ErrorHandlerConfig, fallback echo.HTTPErrorHandler) *echo.Echo {
	t.Helper()
	e := echo.New()
	if fallback == nil {
		fallback = e.HTTPErrorHandler
	}
	h, err := cfg.ToErrorHandler(fallback)
	if err != nil {
		t.Fatal(err)
	}
	e.HTTPErrorHandler = h
	return e
}

// serve runs one request through ServeHTTP.
func serve(e *echo.Echo, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

// route registers a GET and a HEAD route returning err after set runs.
func route(e *echo.Echo, path string, set func(h http.Header), err error) {
	f := func(c *echo.Context) error {
		if set != nil {
			set(c.Response().Header())
		}
		return err
	}
	e.GET(path, f)
	e.HEAD(path, f)
}

func mustNew(t *testing.T, code, detail string) *problem.Error {
	t.Helper()
	pe, err := problem.NewError(code, detail)
	if err != nil {
		t.Fatal(err)
	}
	return pe
}

func TestApplicationCodes(t *testing.T) {
	const base = "https://code.jonnify.com/mx-echo/problems/"
	cases := []struct {
		code, slug, title string
		status            int
	}{
		{"binding_failed", "binding-failed", "Bad Request", 400},
		{"body_too_large", "body-too-large", "Request Entity Too Large", 413},
		{"forbidden", "forbidden", "Forbidden", 403},
		{"unauthenticated", "unauthenticated", "Unauthorized", 401},
		{"unsupported_media_type", "unsupported-media-type", "Unsupported Media Type", 415},
		{"validation_failed", "validation-failed", "Bad Request", 400},
	}
	e := newApp(t, echoadapter.ErrorHandlerConfig{}, nil)
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			route(e, "/"+tc.code, nil, mustNew(t, tc.code, ""))
			rec := serve(e, http.MethodGet, "/"+tc.code)
			if rec.Code != tc.status {
				t.Errorf("status %d, want %d", rec.Code, tc.status)
			}
			for k, want := range map[string]string{
				"Content-Type":     "application/problem+json",
				"Cache-Control":    "no-store",
				"Content-Language": "en",
			} {
				if got := rec.Header().Get(k); got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
			want := fmt.Sprintf(`{"type":%q,"title":%q,"status":%d,"code":%q}`+"\n", base+tc.slug, tc.title, tc.status, tc.code)
			if got := rec.Body.String(); got != want {
				t.Errorf("body %q, want %q", got, want)
			}
		})
	}

	t.Run("detail", func(t *testing.T) {
		route(e, "/detail", nil, mustNew(t, "forbidden", "no <way> & \"so\""))
		got := serve(e, http.MethodGet, "/detail").Body.String()
		bs := string(rune(92))
		want := `{"type":"https://code.jonnify.com/mx-echo/problems/forbidden","title":"Forbidden","status":403,"detail":"no ` + bs + `u003cway` + bs + `u003e ` + bs + `u0026 ` + bs + `"so` + bs + `"","code":"forbidden"}` + "\n"
		if got != want {
			t.Errorf("body %q, want %q", got, want)
		}
	})

	t.Run("extensions", func(t *testing.T) {
		route(e, "/ext", nil, ecdErr{problem.Details{
			Type: "https://shop.example/p/x", Title: "X", Status: 429, Code: "x_limited", Detail: "slow down",
			Extensions: map[string]any{
				"zeta": 1, "alpha": []string{"a", "b"}, "mid": map[string]any{"k": true},
				"type": "bad", "title": "bad", "status": 1, "detail": "bad", "instance": "bad", "code": "bad",
			},
		}})
		got := serve(e, http.MethodGet, "/ext").Body.String()
		want := `{"type":"https://shop.example/p/x","title":"X","status":429,"detail":"slow down","code":"x_limited","alpha":["a","b"],"mid":{"k":true},"zeta":1}` + "\n"
		if got != want {
			t.Errorf("body %q, want %q", got, want)
		}
	})

	t.Run("zero status and title", func(t *testing.T) {
		route(e, "/zero", nil, ecdErr{problem.Details{Type: "https://shop.example/p/z", Code: "z"}})
		rec := serve(e, http.MethodGet, "/zero")
		want := `{"type":"https://shop.example/p/z","title":"Internal Server Error","status":500,"code":"z"}` + "\n"
		if rec.Code != 500 || rec.Body.String() != want {
			t.Errorf("got %d %q, want 500 %q", rec.Code, rec.Body.String(), want)
		}
	})

	t.Run("unencodable extension goes to the fallback", func(t *testing.T) {
		var seen error
		e2 := newApp(t, echoadapter.ErrorHandlerConfig{}, func(c *echo.Context, err error) {
			seen = err
			_ = c.String(599, "fallback")
		})
		bad := ecdErr{problem.Details{Type: "t", Title: "T", Status: 400, Code: "c", Extensions: map[string]any{"f": func() {}}}}
		route(e2, "/bad", func(h http.Header) { h.Set("X-Keep", "1") }, bad)
		rec := serve(e2, http.MethodGet, "/bad")
		if seen == nil || !reflect.DeepEqual(seen, error(bad)) && fmt.Sprint(seen) != fmt.Sprint(bad) {
			t.Errorf("fallback saw %v", seen)
		}
		if rec.Code != 599 || rec.Header().Get("Cache-Control") != "" || rec.Header().Get("Content-Language") != "" {
			t.Errorf("adapter wrote ECD shape: %d %v", rec.Code, rec.Header())
		}
	})
}

func TestMXProblemUnchanged(t *testing.T) {
	errs := map[string]error{
		"value":        &echo.ProblemError{Type: "https://x.example/p", Status: 409, Detail: "d", Instance: "/i/1"},
		"zero":         &echo.ProblemError{},
		"errorer":      mxErrorer{},
		"errorer wrap": fmt.Errorf("wrapped: %w", mxErrorer{}),
		"value wrap":   fmt.Errorf("wrapped: %w", &echo.ProblemError{Type: "https://x.example/p", Status: 409}),
	}
	for name, err := range errs {
		t.Run(name, func(t *testing.T) {
			set := func(h http.Header) { h.Set("X-Custom", "kept"); h.Set("Content-Length", "99") }
			mine := newApp(t, echoadapter.ErrorHandlerConfig{}, nil)
			route(mine, "/p", set, err)
			ref := echo.New()
			ref.HTTPErrorHandler = echo.ProblemDetailsHTTPErrorHandler(false)
			route(ref, "/p", set, err)
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				got, want := serve(mine, method, "/p"), serve(ref, method, "/p")
				if got.Code != want.Code {
					t.Errorf("%s status %d, want %d", method, got.Code, want.Code)
				}
				if !reflect.DeepEqual(got.Header(), want.Header()) {
					t.Errorf("%s headers %v, want %v", method, got.Header(), want.Header())
				}
				if got.Body.String() != want.Body.String() {
					t.Errorf("%s body %q, want %q", method, got.Body.String(), want.Body.String())
				}
				if got.Header().Get("Cache-Control") != "" || got.Header().Get("Content-Language") != "" {
					t.Errorf("%s: ECD headers added: %v", method, got.Header())
				}
				if strings.Contains(got.Body.String(), `"code"`) {
					t.Errorf("%s: code member in %q", method, got.Body.String())
				}
			}
			if serve(mine, http.MethodGet, "/p").Body.Len() == 0 {
				t.Error("empty GET body")
			}
		})
	}
}

// roundTrip sends one request to a real server.
func roundTrip(t *testing.T, url, method string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, b
}

func TestHeadAndKeptHeaders(t *testing.T) {
	kept := func(h http.Header) {
		h.Set("WWW-Authenticate", `Bearer realm="x"`)
		h.Set("Allow", "GET, HEAD")
		h.Set("Retry-After", "30")
		h.Set("Content-Disposition", "attachment")
		h.Set("Content-Encoding", "gzip")
	}
	check := func(t *testing.T, resp *http.Response) {
		t.Helper()
		for k, want := range map[string]string{"Www-Authenticate": `Bearer realm="x"`, "Allow": "GET, HEAD", "Retry-After": "30"} {
			if got := resp.Header.Get(k); got != want {
				t.Errorf("%s %s = %q, want %q", resp.Request.Method, k, got, want)
			}
		}
	}

	t.Run("ecd", func(t *testing.T) {
		e := newApp(t, echoadapter.ErrorHandlerConfig{}, nil)
		route(e, "/kept", kept, mustNew(t, "unauthenticated", ""))
		route(e, "/plain", nil, mustNew(t, "unauthenticated", ""))
		srv := httptest.NewServer(e)
		defer srv.Close()

		get, getBody := roundTrip(t, srv.URL+"/kept", http.MethodGet)
		head, headBody := roundTrip(t, srv.URL+"/kept", http.MethodHead)
		check(t, get)
		check(t, head)
		for _, r := range []*http.Response{get, head} {
			if r.StatusCode != 401 || r.Header.Get("Content-Encoding") != "" || r.Header.Get("Content-Disposition") != "" {
				t.Errorf("%s: status %d, headers %v", r.Request.Method, r.StatusCode, r.Header)
			}
		}
		if len(headBody) != 0 {
			t.Errorf("HEAD body %q", headBody)
		}
		if got, want := head.Header.Get("Content-Length"), fmt.Sprint(len(getBody)); got != want || len(getBody) == 0 {
			t.Errorf("HEAD Content-Length %q, GET body length %s", got, want)
		}
		if get.Header.Get("Content-Length") != fmt.Sprint(len(getBody)) {
			t.Errorf("GET Content-Length %q for body of %d", get.Header.Get("Content-Length"), len(getBody))
		}

		plain, _ := roundTrip(t, srv.URL+"/plain", http.MethodGet)
		if v := plain.Header.Get("Retry-After"); v != "" {
			t.Errorf("Retry-After %q added", v)
		}
	})

	t.Run("mx-echo", func(t *testing.T) {
		e := newApp(t, echoadapter.ErrorHandlerConfig{}, nil)
		route(e, "/kept", kept, &echo.ProblemError{Type: "https://x.example/p", Status: 401, Detail: "d"})
		srv := httptest.NewServer(e)
		defer srv.Close()

		get, getBody := roundTrip(t, srv.URL+"/kept", http.MethodGet)
		head, headBody := roundTrip(t, srv.URL+"/kept", http.MethodHead)
		check(t, get)
		check(t, head)
		if len(headBody) != 0 {
			t.Errorf("HEAD body %q", headBody)
		}
		// Finding for mx-echo's owner, not asserted: its writeError answers HEAD with NoContent.
		t.Logf("mx-echo shape: GET body length %d, HEAD Content-Length header %q", len(getBody), head.Header.Get("Content-Length"))
	})
}

func TestFallback(t *testing.T) {
	for name, err := range map[string]error{
		"ErrUnauthorized": echo.ErrUnauthorized,
		"plain":           errors.New("x"),
	} {
		t.Run(name, func(t *testing.T) {
			var seen error
			calls := 0
			e := newApp(t, echoadapter.ErrorHandlerConfig{}, func(c *echo.Context, got error) {
				seen = got
				calls++
			})
			route(e, "/f", nil, err)
			rec := serve(e, http.MethodGet, "/f")
			if calls != 1 || seen != err {
				t.Errorf("fallback calls %d, saw %v, want the same value %v", calls, seen, err)
			}
			if rec.Header().Get("Cache-Control") != "" || rec.Header().Get("Content-Language") != "" || rec.Body.Len() != 0 {
				t.Errorf("adapter wrote: %v %q", rec.Header(), rec.Body.String())
			}
		})
	}
}

func TestConfigErrors(t *testing.T) {
	noop := func(*echo.Context, error) {}
	h, err := echoadapter.ErrorHandlerConfig{}.ToErrorHandler(nil)
	var ce *problem.ConfigError
	if h != nil || !errors.As(err, &ce) || ce.Field != "fallback" {
		t.Errorf("nil fallback: handler nil %v, err %v", h == nil, err)
	}
	h, err = echoadapter.ErrorHandlerConfig{Render: problem.RenderConfig{Language: problem.Language(99)}}.ToErrorHandler(noop)
	ce = nil
	if h != nil || !errors.As(err, &ce) || ce.Field != "Render.Language" {
		t.Errorf("Language(99): handler nil %v, err %v", h == nil, err)
	}
	for _, l := range []problem.Language{problem.English, problem.Japanese} {
		if h, err := (echoadapter.ErrorHandlerConfig{Render: problem.RenderConfig{Language: l}}).ToErrorHandler(noop); h == nil || err != nil {
			t.Errorf("language %d refused: %v", l, err)
		}
	}
}

func TestJapanese(t *testing.T) {
	cfg := echoadapter.ErrorHandlerConfig{Render: problem.RenderConfig{Language: problem.Japanese}}
	e := newApp(t, cfg, nil)
	route(e, "/ja", nil, ecdErr{problem.Details{Type: "https://shop.example/p/o", Title: "Order rejected", TitleJA: "注文は受け付けられません", Status: 422, Code: "o"}})
	route(e, "/noja", nil, ecdErr{problem.Details{Type: "https://shop.example/p/o", Title: "Order rejected", Status: 422, Code: "o"}})

	rec := serve(e, http.MethodGet, "/ja")
	want := `{"type":"https://shop.example/p/o","title":"注文は受け付けられません","status":422,"code":"o"}` + "\n"
	if rec.Header().Get("Content-Language") != "ja" || rec.Body.String() != want {
		t.Errorf("ja: %q %q", rec.Header().Get("Content-Language"), rec.Body.String())
	}
	rec = serve(e, http.MethodGet, "/noja")
	want = `{"type":"https://shop.example/p/o","title":"Order rejected","status":422,"code":"o"}` + "\n"
	if rec.Header().Get("Content-Language") != "en" || rec.Body.String() != want {
		t.Errorf("no TitleJA: %q %q", rec.Header().Get("Content-Language"), rec.Body.String())
	}
}

func TestPrecedence(t *testing.T) {
	e := newApp(t, echoadapter.ErrorHandlerConfig{}, nil)
	route(e, "/both", nil, bothErr{})
	route(e, "/wrap", nil, wrapsMX{})
	route(e, "/outer", nil, fmt.Errorf("ctx: %w", bothErr{}))
	for path, want := range map[string]string{
		"/both":  `{"type":"https://shop.example/p/both","title":"Both","status":418,"code":"both"}`,
		"/wrap":  `{"type":"https://shop.example/p/wrap","title":"Wrap","status":422,"code":"wrap"}`,
		"/outer": `{"type":"https://shop.example/p/both","title":"Both","status":418,"code":"both"}`,
	} {
		rec := serve(e, http.MethodGet, path)
		if rec.Body.String() != want+"\n" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %q %v", path, rec.Code, rec.Body.String(), rec.Header())
		}
	}
}

func TestCommitted(t *testing.T) {
	e := newApp(t, echoadapter.ErrorHandlerConfig{}, func(*echo.Context, error) { t.Error("fallback called") })
	e.GET("/c", func(c *echo.Context) error {
		if err := c.String(200, "ok"); err != nil {
			return err
		}
		return mustNew(t, "forbidden", "")
	})
	e.GET("/cmx", func(c *echo.Context) error {
		if err := c.String(200, "ok"); err != nil {
			return err
		}
		return &echo.ProblemError{Status: 409}
	})
	for _, p := range []string{"/c", "/cmx"} {
		rec := serve(e, http.MethodGet, p)
		if rec.Code != 200 || rec.Body.String() != "ok" || rec.Header().Get("Cache-Control") != "" {
			t.Errorf("%s: %d %q %v", p, rec.Code, rec.Body.String(), rec.Header())
		}
	}
}
