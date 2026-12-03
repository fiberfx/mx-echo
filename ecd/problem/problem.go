// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package problem

import (
	"unicode/utf8"
)

// maxDetail is the longest detail, in bytes, that NewError accepts.
const maxDetail = 256

// applicationCodes are the codes NewError accepts.
var applicationCodes = map[string]bool{
	"binding_failed":         true,
	"body_too_large":         true,
	"forbidden":              true,
	"unauthenticated":        true,
	"unsupported_media_type": true,
	"validation_failed":      true,
}

// Details is one problem: the RFC 9457 members and the ECD additions.
//
// Extensions names must not be a standard member (type, title, status,
// detail, instance) or code; the renderer, a later package, skips such names.
type Details struct {
	// Type is the problem type URI.
	Type string
	// Title is the English summary of the problem type.
	Title string
	// TitleJA is the Japanese summary of the problem type.
	TitleJA string
	// Status is the HTTP status code.
	Status int
	// Code is the snake_case ECD problem code.
	Code string
	// Detail explains this occurrence; it may be empty.
	Detail string
	// Extensions holds additional members; see the type documentation.
	Extensions map[string]any
}

// Language selects the language of the title a renderer writes.
type Language int

const (
	// English selects Title. It is the zero value.
	English Language = iota
	// Japanese selects TitleJA.
	Japanese
)

// RenderConfig configures how a renderer writes a problem.
type RenderConfig struct {
	// Language is the language of the title.
	Language Language
}

// Lookup returns the catalogue entry of a built-in code, with an empty Detail
// and no Extensions, and false for an unknown code. The result is a copy:
// changing it does not change the catalogue.
func Lookup(code string) (Details, bool) {
	e, ok := catalogue[code]
	if !ok {
		return Details{}, false
	}
	return Details{
		Type:    typeFor(code),
		Title:   e.Title,
		TitleJA: e.TitleJA,
		Status:  e.Status,
		Code:    code,
	}, true
}

// Error is a problem raised by application code with one of the six
// application codes. Make one with NewError.
type Error struct {
	d Details
}

// Error returns "problem: " and the code, followed by ": " and the detail
// when there is one.
func (e *Error) Error() string {
	if e.d.Detail == "" {
		return "problem: " + e.d.Code
	}
	return "problem: " + e.d.Code + ": " + e.d.Detail
}

// Problem returns the catalogue entry of the error's code with the error's
// detail.
func (e *Error) Problem() Details {
	return e.d
}

// ConfigError reports a refused argument of NewError.
type ConfigError struct {
	// Field names the refused argument: "code" or "detail".
	Field string
	// Reason says why the argument was refused.
	Reason string
}

// Error returns "problem: ", the field, ": " and the reason.
func (e *ConfigError) Error() string {
	return "problem: " + e.Field + ": " + e.Reason
}

// NewError returns an Error for one of the six application codes
// binding_failed, body_too_large, forbidden, unauthenticated,
// unsupported_media_type and validation_failed. It returns a nil *Error and a
// *ConfigError for any other code (Field "code"), and for a detail longer than
// 256 bytes or not valid UTF-8 (Field "detail").
func NewError(code, detail string) (*Error, error) {
	if !applicationCodes[code] {
		return nil, &ConfigError{Field: "code", Reason: "not an application code: " + code}
	}
	if len(detail) > maxDetail {
		return nil, &ConfigError{Field: "detail", Reason: "longer than 256 bytes"}
	}
	if !utf8.ValidString(detail) {
		return nil, &ConfigError{Field: "detail", Reason: "not valid UTF-8"}
	}
	d, _ := Lookup(code)
	d.Detail = detail
	return &Error{d: d}, nil
}
