// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"code.jonnify.com/mx-echo/v7/outcome"
)

// HandlerFunc is a route's function: it answers, or it returns the error that says why it did not. It returns an
// error only before it has written anything. As an http.Handler it answers the error with WriteError.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// ServeHTTP calls f and answers its error.
func (f HandlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := f(w, r); err != nil {
		WriteError(w, err)
	}
}

// Refusal is an error written for the client: WriteError answers Status and shows Reason.
type Refusal struct {
	Status int
	Reason string
	Err    error // the cause, or nil: for errors.Is and errors.As, never shown
}

// Refuse returns the refusal of a request with status and a reason the client may read.
func Refuse(status int, reason string) Refusal { return Refusal{Status: status, Reason: reason} }

// Error returns the reason.
func (r Refusal) Error() string { return r.Reason }

// StatusCode returns the status, the method package outcome reads.
func (r Refusal) StatusCode() int { return r.Status }

// Unwrap returns the cause.
func (r Refusal) Unwrap() error { return r.Err }

// Unavailable returns err as the error of something this service needs and cannot reach. WriteError answers it with
// 503 and does not show err; to show it, return Refusal{Status: 503, Reason: err.Error(), Err: err}.
func Unavailable(err error) error { return unavailable{err} }

type unavailable struct{ err error }

func (u unavailable) Error() string   { return u.err.Error() }
func (u unavailable) Unwrap() error   { return u.err }
func (u unavailable) StatusCode() int { return http.StatusServiceUnavailable }

// WriteError is the one error rule: it answers err as {"reason": "..."}. The status is the one err states with a
// method StatusCode() int, as Refusal does, and 500 when it states none. The reason is a Refusal's Reason. The text
// of any other error is not shown, since it may name what the client must not learn: the reason is then the status's
// own text. Nothing may be written before it.
func WriteError(w http.ResponseWriter, err error) {
	d := outcome.Decide(outcome.StatusOf(err), false)
	reason := http.StatusText(d.Status)
	// The reason comes from the error that states the status: a Refusal below an Unavailable is not shown.
	var stated interface{ StatusCode() int }
	if errors.As(err, &stated) {
		if refusal, ok := stated.(Refusal); ok {
			reason = refusal.Reason
		}
	}
	_ = WriteJSON(w, d.Status, map[string]string{"reason": reason}) // a map of strings always encodes
}

// WriteJSON answers status with v as JSON. The answer is not cached unless the handler set Cache-Control before.
//
// It encodes v before it writes, so the error it returns, that v has no JSON form, is one a HandlerFunc may return.
// An answer the client did not take is not an error.
func WriteJSON(w http.ResponseWriter, status int, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	if h.Get("Cache-Control") == "" {
		h.Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
	return nil
}

// ReadJSON reads the request's body, one JSON value of at most limit bytes, into v. The error is a Refusal: 413 for
// a longer body; 400 for a body that is not JSON, does not fit v, names a field v does not have, or holds more than
// one value.
func ReadJSON(w http.ResponseWriter, r *http.Request, limit int64, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if tooLarge(err) {
			return refuseSize(limit, err)
		}
		return Refusal{http.StatusBadRequest, "the body is not the JSON this route takes: " + err.Error(), err}
	}
	switch _, err := dec.Token(); {
	case errors.Is(err, io.EOF):
		return nil
	case tooLarge(err):
		return refuseSize(limit, err)
	}
	return Refuse(http.StatusBadRequest, "the body holds more than one JSON value")
}

// ReadEmpty accepts a request with no body, or with {}, which is what a page's POST without arguments sends. The
// error is a Refusal: 413 for a body longer than limit, 400 for any other.
func ReadEmpty(w http.ResponseWriter, r *http.Request, limit int64) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	switch {
	case tooLarge(err):
		return refuseSize(limit, err)
	case err != nil:
		return Refusal{http.StatusBadRequest, "the body could not be read", err}
	case len(body) == 0:
		return nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || fields == nil || len(fields) != 0 {
		return Refuse(http.StatusBadRequest, "this route takes no body, or {}")
	}
	return nil
}

func tooLarge(err error) bool {
	var large *http.MaxBytesError
	return errors.As(err, &large)
}

func refuseSize(limit int64, err error) Refusal {
	size := fmt.Sprintf("%d bytes", limit)
	switch {
	case limit >= 1<<20 && limit%(1<<20) == 0:
		size = fmt.Sprintf("%d MiB", limit>>20)
	case limit >= 1<<10 && limit%(1<<10) == 0:
		size = fmt.Sprintf("%d KiB", limit>>10)
	}
	return Refusal{http.StatusRequestEntityTooLarge, "the body is larger than " + size, err}
}
