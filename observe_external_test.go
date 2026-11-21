// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package echo_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fiberfx/mx-echo/v6"
	"github.com/fiberfx/mx-echo/v6/middleware"
	"github.com/fiberfx/mx-echo/v6/observe"
	"github.com/fiberfx/mx-echo/v6/outcome"
	"github.com/fiberfx/mx-echo/v6/reqid"
)

// observations keeps every observation an Echo made. Every string in an Observation may be kept.
type observations struct {
	seen []observe.Observation
}

func (s *observations) Observe(o observe.Observation) { s.seen = append(s.seen, o) }

// observeOne serves one request and returns the response with the one observation the request produced.
func observeOne(t *testing.T, e *echo.Echo, sink *observations, req *http.Request) (*httptest.ResponseRecorder, observe.Observation) {
	t.Helper()
	before := len(sink.seen)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if got := len(sink.seen) - before; got != 1 {
		t.Fatalf("%s %s: %d observations, want 1", req.Method, req.URL.Path, got)
	}
	return rec, sink.seen[before]
}

type admissionWant struct {
	admission observe.Admission
	pattern   string
	handler   string
	kind      outcome.Kind
	status    int
}

// checkAdmission is the assertion of TestAdmission: where routing ended, with which pattern and handler.
func checkAdmission(o observe.Observation, want admissionWant) error {
	if o.ID.IsZero() {
		return errors.New("the request has no name")
	}
	if o.Admission != want.admission || o.Pattern != want.pattern || o.Handler != want.handler {
		return fmt.Errorf("admission %s, pattern %q, handler %q; want %s, %q, %q",
			o.Admission, o.Pattern, o.Handler, want.admission, want.pattern, want.handler)
	}
	if o.Kind != want.kind || o.Status != want.status {
		return fmt.Errorf("kind %s, status %d; want %s, %d", o.Kind, o.Status, want.kind, want.status)
	}
	return nil
}

// TestAdmission is row FC-3: a request refused before a handler was attributed can be told from one that was
// routed, and its observation names no handler.
func TestAdmission(t *testing.T) {
	sink := &observations{}
	e := echo.NewWithConfig(echo.Config{Observer: observe.Observer{Sink: sink}})
	e.Pre(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().Host == "foreign.example" {
				return echo.NewHTTPError(http.StatusForbidden, "foreign host")
			}
			return next(c)
		}
	})
	passThrough := func(next echo.HandlerFunc) echo.HandlerFunc { return next }
	found := func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) }
	e.GET("/users/:id", found)
	e.Group("/api", passThrough).GET("/things", found)
	if _, err := e.AddRoute(echo.Route{Method: http.MethodGet, Path: "/named", Name: "the-named-route", Handler: found}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		method string
		host   string
		path   string
		want   admissionWant
	}{
		{"a Pre refusal", http.MethodGet, "foreign.example", "/users/42", admissionWant{observe.BeforeRouting, observe.None, observe.None, outcome.AdmissionRefusal, http.StatusForbidden}},
		{"an unknown path", http.MethodGet, "", "/nowhere", admissionWant{observe.NotFound, observe.None, observe.None, outcome.AdmissionRefusal, http.StatusNotFound}},
		{"a wrong method", http.MethodPost, "", "/users/42", admissionWant{observe.MethodNotAllowed, "/users/:id", observe.None, outcome.AdmissionRefusal, http.StatusMethodNotAllowed}},
		{"an unknown path under a group with middleware", http.MethodGet, "", "/api/unknown", admissionWant{observe.NotFound, "/api/*", observe.None, outcome.AdmissionRefusal, http.StatusNotFound}},
		{"a match", http.MethodGet, "", "/users/42", admissionWant{observe.Routed, "/users/:id", "GET:/users/:id", outcome.OK, http.StatusNoContent}},
		{"a match under the group", http.MethodGet, "", "/api/things", admissionWant{observe.Routed, "/api/things", "GET:/api/things", outcome.OK, http.StatusNoContent}},
		{"a match of a named route", http.MethodGet, "", "/named", admissionWant{observe.Routed, "/named", "the-named-route", outcome.OK, http.StatusNoContent}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.host != "" {
				req.Host = tc.host
			}
			rec, o := observeOne(t, e, sink, req)
			if rec.Code != tc.want.status {
				t.Errorf("the response's status is %d, want %d", rec.Code, tc.want.status)
			}
			if err := checkAdmission(o, tc.want); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestAdmissionViolation feeds the assertion the observations a hollow hook would make of an unknown path
// under a group with middleware: the group's not-found route reported as a handler.
func TestAdmissionViolation(t *testing.T) {
	want := admissionWant{observe.NotFound, "/api/*", observe.None, outcome.AdmissionRefusal, http.StatusNotFound}
	good := observe.Observation{
		ID:        reqid.New(1, 1),
		Admission: observe.NotFound,
		Pattern:   "/api/*",
		Handler:   observe.None,
		Kind:      outcome.AdmissionRefusal,
		Status:    http.StatusNotFound,
	}
	if err := checkAdmission(good, want); err != nil {
		t.Fatalf("the true observation was refused: %v", err)
	}

	asHandler := good
	asHandler.Handler = "echo_route_not_found:/api/*"
	asRouted := asHandler
	asRouted.Admission = observe.Routed
	asRouted.Kind = outcome.BusinessRefusal
	unnamed := good
	unnamed.ID = reqid.ID{}
	violations := []struct {
		name string
		o    observe.Observation
	}{
		{"the not-found route named as the handler", asHandler},
		{"the not-found route taken for a match", asRouted},
		{"a request with no name", unnamed},
	}
	for _, v := range violations {
		if checkAdmission(v.o, want) == nil {
			t.Errorf("%s passed the check", v.name)
		}
	}
}

type kindWant struct {
	status   int
	kind     outcome.Kind
	panicked bool
}

// checkKind is the assertion of TestKinds: how the request ended.
func checkKind(o observe.Observation, want kindWant) error {
	if o.Kind != want.kind || o.Panicked != want.panicked || o.Status != want.status {
		return fmt.Errorf("kind %s, panicked %v, status %d; want %s, %v, %d",
			o.Kind, o.Panicked, o.Status, want.kind, want.panicked, want.status)
	}
	return nil
}

// TestKinds is row FC-6: an admission refusal, a business refusal, a worker failure and a lost contact are
// four kinds, and a panic that nothing recovers still reaches the caller.
func TestKinds(t *testing.T) {
	errBoom := errors.New("boom")
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	routes := func(e *echo.Echo) {
		e.GET("/refused", func(c *echo.Context) error {
			return echo.NewHTTPError(http.StatusBadRequest, "refused")
		})
		e.GET("/panics", func(c *echo.Context) error { panic(errBoom) })
		e.GET("/gone", func(c *echo.Context) error {
			stop() // the client goes away while the handler runs
			return c.NoContent(http.StatusOK)
		})
	}

	sink := &observations{}
	e := echo.NewWithConfig(echo.Config{Observer: observe.Observer{Sink: sink}})
	routes(e)

	recoveringSink := &observations{}
	recovering := echo.NewWithConfig(echo.Config{Observer: observe.Observer{Sink: recoveringSink}})
	recovering.Use(middleware.Recover())
	routes(recovering)

	t.Run("an unknown path", func(t *testing.T) {
		_, o := observeOne(t, e, sink, httptest.NewRequest(http.MethodGet, "/nowhere", nil))
		if err := checkKind(o, kindWant{kind: outcome.AdmissionRefusal, status: http.StatusNotFound}); err != nil {
			t.Error(err)
		}
	})
	t.Run("a handler's 400", func(t *testing.T) {
		_, o := observeOne(t, e, sink, httptest.NewRequest(http.MethodGet, "/refused", nil))
		if err := checkKind(o, kindWant{kind: outcome.BusinessRefusal, status: http.StatusBadRequest}); err != nil {
			t.Error(err)
		}
	})
	t.Run("a panic under middleware.Recover", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/panics", nil)
		rec, o := observeOne(t, recovering, recoveringSink, req)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("the response's status is %d, want 500", rec.Code)
		}
		if err := checkKind(o, kindWant{kind: outcome.WorkerFailure, status: http.StatusInternalServerError}); err != nil {
			t.Error(err)
		}
	})
	t.Run("a panic that nothing recovers", func(t *testing.T) {
		before := len(sink.seen)
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			e.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/panics", nil))
		}()
		if recovered != errBoom {
			t.Fatalf("the caller recovered %v, want the handler's own panic value", recovered)
		}
		if got := len(sink.seen) - before; got != 1 {
			t.Fatalf("%d observations of the panic, want 1", got)
		}
		o := sink.seen[before]
		if err := checkKind(o, kindWant{kind: outcome.WorkerFailure, panicked: true, status: http.StatusOK}); err != nil {
			t.Error(err)
		}
		if o.Committed {
			t.Error("the observation says a status line was written; the handler wrote none")
		}
	})
	t.Run("a client that goes away", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/gone", nil).WithContext(ctx)
		_, o := observeOne(t, e, sink, req)
		if err := checkKind(o, kindWant{kind: outcome.LostContact, status: http.StatusOK}); err != nil {
			t.Error(err)
		}
	})
}

// TestKindsViolation feeds the assertion a cancelled request classified as a worker failure, and a panic
// reported as none.
func TestKindsViolation(t *testing.T) {
	lost := kindWant{kind: outcome.LostContact, status: http.StatusOK}
	if checkKind(observe.Observation{Kind: outcome.WorkerFailure, Status: http.StatusOK}, lost) == nil {
		t.Error("a cancelled request classified worker-failure passed the check")
	}
	failed := kindWant{kind: outcome.WorkerFailure, panicked: true, status: http.StatusOK}
	if checkKind(observe.Observation{Kind: outcome.WorkerFailure, Status: http.StatusOK}, failed) == nil {
		t.Error("a panic reported as none passed the check")
	}
	if err := checkKind(observe.Observation{Kind: outcome.LostContact, Status: http.StatusOK}, lost); err != nil {
		t.Errorf("the true observation was refused: %v", err)
	}
}

// TestObservedRouteName pins how the observation comes to name a matched route. With no observer the route a
// request matched has the name it was registered with, empty for an unnamed route, as at v6.1.0. With an
// observer an unnamed route is given the name Routes reports for it, and a route added through Router()
// directly keeps what it has.
func TestObservedRouteName(t *testing.T) {
	found := func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) }
	matchedName := func(e *echo.Echo) (registered, listed, matched string) {
		ri := e.GET("/users/:id", func(c *echo.Context) error {
			matched = c.RouteInfo().Name
			return c.NoContent(http.StatusNoContent)
		})
		e.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/users/42", nil))
		return ri.Name, e.Router().Routes()[0].Name, matched
	}

	registered, listed, matched := matchedName(echo.New())
	if registered != "GET:/users/:id" || listed != "GET:/users/:id" || matched != "" {
		t.Errorf("no observer: registered %q, listed %q, matched %q; want GET:/users/:id twice and an empty name",
			registered, listed, matched)
	}

	sink := &observations{}
	e := echo.NewWithConfig(echo.Config{Observer: observe.Observer{Sink: sink}})
	registered, listed, matched = matchedName(e)
	if registered != "GET:/users/:id" || listed != "GET:/users/:id" || matched != "GET:/users/:id" {
		t.Errorf("an observer: registered %q, listed %q, matched %q; want GET:/users/:id three times",
			registered, listed, matched)
	}

	if _, err := e.Router().Add(echo.Route{Method: http.MethodGet, Path: "/direct", Handler: found}); err != nil {
		t.Fatal(err)
	}
	_, o := observeOne(t, e, sink, httptest.NewRequest(http.MethodGet, "/direct", nil))
	if o.Admission != observe.Routed || o.Pattern != "/direct" || o.Handler != observe.None {
		t.Errorf("a route added through Router(): admission %s, pattern %q, handler %q; want routed, /direct, none",
			o.Admission, o.Pattern, o.Handler)
	}
}
