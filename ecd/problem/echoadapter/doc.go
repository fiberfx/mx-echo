// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// Package echoadapter turns ECD problems into responses through one
// echo.HTTPErrorHandler.
//
// ErrorHandlerConfig.ToErrorHandler returns a handler that chooses by the
// error it receives:
//
//  1. An error that is, or wraps, a value with a method
//     Problem() problem.Details is rendered as ECD's problem. The outermost
//     such error wins, even when it also implements echo.ProblemErrorer or
//     wraps an *echo.ProblemError.
//  2. Otherwise an error that is, or wraps, an *echo.ProblemError or
//     implements echo.ProblemErrorer is answered by
//     mx-echo's own problem handler (exposeError false), so the response is the one
//     mx-echo itself writes: no code member, no Cache-Control, no
//     Content-Language.
//  3. Every other error goes to the fallback handler with the same error
//     value, and the adapter writes nothing.
//
// A response that is already committed is left alone, as mx-echo's own
// handlers leave it.
//
// # ECD rendering
//
// The status is Details.Status (500 when zero). The title is Title with
// Content-Language en, or TitleJA with Content-Language ja when the language
// is problem.Japanese and TitleJA is not empty. An empty Title becomes the
// status text of the status. The body is a compact JSON object whose members
// are type, title, status, detail (only when not empty), code, and then the
// Extensions by name, skipping the names type, title, status, detail,
// instance and code; values are encoded with encoding/json's defaults, and
// the body ends with a newline. The response has Content-Type
// application/problem+json, Cache-Control no-store, Content-Language and
// Content-Length.
//
// Of the headers already set, Content-Encoding, Content-Length and
// Content-Disposition (those of the replaced representation) are dropped;
// all others stay, in particular WWW-Authenticate, Allow and Retry-After. The
// adapter adds no Retry-After. On HEAD it writes the status and headers, with
// the Content-Length of the body a GET would send, and no body.
//
// If an extension value cannot be encoded as JSON, nothing is written by the
// adapter and the fallback receives the original error.
package echoadapter
