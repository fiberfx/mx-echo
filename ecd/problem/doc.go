// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// Package problem defines the ECD problem catalogue: the Details of a problem
// (RFC 9457 members plus the ECD code, a Japanese title and extensions), the
// 46 built-in codes with their type URIs, English and Japanese titles and
// HTTP statuses, and the Error that application code uses for the six
// application codes.
//
// The package uses the standard library only and renders nothing: a later
// package turns Details into a response, using a RenderConfig to choose the
// language.
//
// # Application problems
//
// Any application type with a method
//
//	Problem() problem.Details
//
// is an ECD problem. The package imposes no rule on the Type of such a value
// (any absolute URI) or on its Code (any snake_case name), and an application
// may use a built-in code, such as forbidden, under its own type. Only
// NewError is restricted: it accepts the six application codes binding_failed,
// body_too_large, forbidden, unauthenticated, unsupported_media_type and
// validation_failed, and a detail of at most 256 bytes of valid UTF-8.
package problem
