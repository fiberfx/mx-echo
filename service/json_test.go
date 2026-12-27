// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package service_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"code.jonnify.com/mx-echo/v7/service"
)

// teapot is an error of a service's own that states its status.
type teapot struct{}

func (teapot) Error() string   { return "the pot at 10.0.0.7 is empty" }
func (teapot) StatusCode() int { return http.StatusTeapot }

func TestWriteError(t *testing.T) {
	cause := errors.New("dial tcp 10.0.0.7:6379: refused")
	for name, c := range map[string]struct {
		err    error
		status int
		reason string
	}{
		"a refusal is shown":                      {service.Refuse(409, "the queue is full"), 409, "the queue is full"},
		"a wrapped refusal shows its reason only": {fmt.Errorf("seed 10.0.0.7: %w", service.Refuse(422, "n must be 1 to 1000")), 422, "n must be 1 to 1000"},
		"a refusal with 503 is shown":             {service.Refusal{Status: 503, Reason: "the node did not answer", Err: cause}, 503, "the node did not answer"},
		"an unavailable error is not shown":       {service.Unavailable(cause), 503, "Service Unavailable"},
		"nor is a refusal below it":               {service.Unavailable(service.Refuse(409, "at 10.0.0.7")), 503, "Service Unavailable"},
		"an error with a status of its own":       {teapot{}, 418, "I'm a teapot"},
		"an error with no status":                 {cause, 500, "Internal Server Error"},
	} {
		rec := httptest.NewRecorder()
		service.HandlerFunc(func(http.ResponseWriter, *http.Request) error { return c.err }).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if want := fmt.Sprintf("{\"reason\":%q}\n", c.reason); rec.Code != c.status || rec.Body.String() != want {
			t.Errorf("%s: answered %d %q, want %d %q", name, rec.Code, rec.Body, c.status, want)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/json" {
			t.Errorf("%s: Content-Type %q", name, got)
		}
	}
	if err := service.Unavailable(cause); !errors.Is(err, cause) {
		t.Error("Unavailable does not wrap its cause")
	}
	if err := (service.Refusal{Status: 503, Err: cause}); !errors.Is(err, cause) {
		t.Error("a Refusal does not wrap its cause")
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := service.WriteJSON(rec, http.StatusCreated, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusCreated || rec.Body.String() != "[1,2]\n" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("answered %d %q %v", rec.Code, rec.Body, rec.Header())
	}
	rec = httptest.NewRecorder()
	rec.Header().Set("Cache-Control", "max-age=60")
	if err := service.WriteJSON(rec, http.StatusOK, nil); err != nil || rec.Header().Get("Cache-Control") != "max-age=60" {
		t.Errorf("error %v, Cache-Control %q: the handler's own did not hold", err, rec.Header().Get("Cache-Control"))
	}
	// A value with no JSON form writes nothing, so its error is still answered as one.
	rec = httptest.NewRecorder()
	service.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) error {
		return service.WriteJSON(w, http.StatusOK, make(chan int))
	}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusInternalServerError || rec.Body.String() != "{\"reason\":\"Internal Server Error\"}\n" {
		t.Errorf("a value with no JSON form was answered %d %q", rec.Code, rec.Body)
	}
}

// failing is a body whose read fails.
type failing struct{}

func (failing) Read([]byte) (int, error) {
	return 0, errors.New("read tcp 10.0.0.7:8080->10.0.0.9:51234: connection reset by peer")
}

// day is a type whose own decoding fails with an error that is not for the client.
type day struct{}

func (*day) UnmarshalJSON([]byte) error { return errors.New("calendar at 10.0.0.7: no such day") }

// checkRefusal reports the test failed unless err is a Refusal of status whose reason starts with reason; status 0
// wants no error.
func checkRefusal(t *testing.T, name string, err error, status int, reason string) {
	t.Helper()
	var refusal service.Refusal
	if status == 0 {
		if err != nil {
			t.Errorf("%s: %v, want no error", name, err)
		}
		return
	}
	if !errors.As(err, &refusal) || refusal.Status != status || !strings.HasPrefix(refusal.Reason, reason) {
		t.Errorf("%s: %#v, want %d %q", name, err, status, reason)
	}
}

func TestReadJSON(t *testing.T) {
	const notJSON = "the body is not the JSON this route takes"
	for name, c := range map[string]struct {
		body   io.Reader
		limit  int64
		status int
		reason string
	}{
		"one value":                     {strings.NewReader(`{"n":7}`), 1 << 10, 0, ""},
		"one value and white space":     {strings.NewReader("{\"n\":7}\n "), 1 << 10, 0, ""},
		"a body of exactly the limit":   {strings.NewReader(`{"n":7}`), 7, 0, ""},
		"no body":                       {nil, 1 << 10, 400, notJSON + ": it is empty"},
		"not JSON":                      {strings.NewReader(`n=7`), 1 << 10, 400, notJSON + ": invalid character"},
		"a value cut short":             {strings.NewReader(`{"n":`), 1 << 10, 400, notJSON + ": it ends early"},
		"a value of another type":       {strings.NewReader(`{"n":"7"}`), 1 << 10, 400, notJSON + ": a string does not fit \"n\""},
		"a list":                        {strings.NewReader(`[7]`), 1 << 10, 400, notJSON + ": an array does not fit"},
		"a field the route has not":     {strings.NewReader(`{"n":7,"m":8}`), 1 << 10, 400, notJSON + ": unknown field \"m\""},
		"a type's own error":            {strings.NewReader(`{"d":1}`), 1 << 10, 400, notJSON},
		"two values":                    {strings.NewReader(`{"n":7}{"n":8}`), 1 << 10, 400, "the body holds more than one JSON value"},
		"a value and rubbish":           {strings.NewReader(`{"n":7}]`), 1 << 10, 400, "the body holds more than one JSON value"},
		"a body that cannot be read":    {failing{}, 1 << 10, 400, "the body could not be read"},
		"a value, then no more to read": {io.MultiReader(strings.NewReader(`{"n":7} `), failing{}), 1 << 10, 400, "the body could not be read"},
		"longer than 4 KiB":             {strings.NewReader(`{"n":` + strings.Repeat(" ", 4<<10) + `7}`), 4 << 10, 413, "the body is larger than 4 KiB"},
		"longer than 1 MiB after value": {strings.NewReader(`{"n":7}` + strings.Repeat(" ", 1<<20)), 1 << 20, 413, "the body is larger than 1 MiB"},
		"longer than 5 bytes":           {strings.NewReader(`{"n":7}`), 5, 413, "the body is larger than 5 bytes"},
	} {
		var v struct {
			N int `json:"n"`
			D day `json:"d"`
		}
		err := service.ReadJSON(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", c.body), c.limit, &v)
		checkRefusal(t, name, err, c.status, c.reason)
		// The reason is about the body: it shows neither an address nor a Go name.
		if err != nil && (strings.Contains(err.Error(), "10.0.0.") || strings.Contains(err.Error(), "Go ") || strings.Contains(err.Error(), "json:")) {
			t.Errorf("%s: the client reads %q", name, err)
		}
		if err == nil && v.N != 7 {
			t.Errorf("%s: read %+v", name, v)
		}
	}
}

func TestReadEmpty(t *testing.T) {
	for name, c := range map[string]struct {
		body   io.Reader
		status int
		reason string
	}{
		"no body":                    {nil, 0, ""},
		"an empty object":            {strings.NewReader(" {} \n"), 0, ""},
		"an object with a field":     {strings.NewReader(`{"n":7}`), 400, "this route takes no body"},
		"null":                       {strings.NewReader(`null`), 400, "this route takes no body"},
		"a list":                     {strings.NewReader(`[]`), 400, "this route takes no body"},
		"not JSON":                   {strings.NewReader(`x`), 400, "this route takes no body"},
		"a body that cannot be read": {failing{}, 400, "the body could not be read"},
		"longer than the limit":      {strings.NewReader(strings.Repeat(" ", 1025)), 413, "the body is larger than 1 KiB"},
	} {
		err := service.ReadEmpty(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", c.body), 1<<10)
		checkRefusal(t, name, err, c.status, c.reason)
	}
}
