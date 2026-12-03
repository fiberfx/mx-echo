// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echoadapter

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"

	"github.com/fiberfx/mx-echo/v7"
	"github.com/fiberfx/mx-echo/v7/ecd/problem"
)

// ErrorHandlerConfig configures the error handler ToErrorHandler returns.
type ErrorHandlerConfig struct {
	// Render chooses the language of the title of the ECD problems the
	// handler writes. The zero value is English.
	Render problem.RenderConfig
}

// ToErrorHandler returns an echo.HTTPErrorHandler that renders ECD problems
// (errors with a Problem() problem.Details method), answers mx-echo's own
// problems (*echo.ProblemError and echo.ProblemErrorer) exactly as mx-echo's
// own problem handler does (made with exposeError false), and passes every other
// error, unchanged, to fallback. See the package documentation.
//
// It returns a nil handler and a *problem.ConfigError with Field "fallback"
// when fallback is nil, and with Field "Render.Language" when the language is
// neither problem.English nor problem.Japanese.
func (c ErrorHandlerConfig) ToErrorHandler(fallback echo.HTTPErrorHandler) (echo.HTTPErrorHandler, error) {
	if fallback == nil {
		return nil, &problem.ConfigError{Field: "fallback", Reason: "must not be nil"}
	}
	lang := c.Render.Language
	if lang != problem.English && lang != problem.Japanese {
		return nil, &problem.ConfigError{Field: "Render.Language", Reason: "not problem.English or problem.Japanese"}
	}
	mx := echo.ProblemDetailsHTTPErrorHandler(false)
	return func(ec *echo.Context, err error) {
		if r, _ := echo.UnwrapResponse(ec.Response()); r != nil && r.Committed {
			return
		}
		var ecd interface{ Problem() problem.Details }
		if errors.As(err, &ecd) {
			if writeProblem(ec, ecd.Problem(), lang) {
				return
			}
			fallback(ec, err)
			return
		}
		var pe *echo.ProblemError
		var pder echo.ProblemErrorer
		if errors.As(err, &pe) || errors.As(err, &pder) {
			mx(ec, err)
			return
		}
		fallback(ec, err)
	}, nil
}

// writeProblem writes d as ECD's problem and reports whether it did. It
// writes nothing, and reports false, when the body cannot be encoded.
func writeProblem(c *echo.Context, d problem.Details, lang problem.Language) bool {
	h := c.Response().Header()
	status := d.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}
	title, language := d.Title, "en"
	if lang == problem.Japanese && d.TitleJA != "" {
		title, language = d.TitleJA, "ja"
	}
	if title == "" {
		title = http.StatusText(status)
	}
	body, err := encodeBody(d, title, status)
	if err != nil {
		return false
	}
	h.Del(echo.HeaderContentEncoding)
	h.Del(echo.HeaderContentLength)
	h.Del(echo.HeaderContentDisposition)
	h.Set(echo.HeaderContentType, echo.MIMEApplicationProblemJSON)
	h.Set("Content-Language", language)
	h.Set(echo.HeaderCacheControl, "no-store")
	h.Set(echo.HeaderContentLength, strconv.Itoa(len(body)))
	c.Response().WriteHeader(status)
	if c.Request().Method == http.MethodHead {
		return true
	}
	if _, err := c.Response().Write(body); err != nil {
		c.Logger().Error("ecd problem adapter failed to send error to client", "error", err)
	}
	return true
}

// reserved are the member names an extension may not use.
var reserved = map[string]bool{
	"type": true, "title": true, "status": true, "detail": true, "instance": true, "code": true,
}

// encodeBody returns the body: a compact JSON object ending in a newline.
func encodeBody(d problem.Details, title string, status int) ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	first := true
	member := func(name string, v any) error {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if !first {
			b.WriteByte(',')
		}
		first = false
		key, _ := json.Marshal(name)
		b.Write(key)
		b.WriteByte(':')
		b.Write(raw)
		return nil
	}
	if err := member("type", d.Type); err != nil {
		return nil, err
	}
	if err := member("title", title); err != nil {
		return nil, err
	}
	if err := member("status", status); err != nil {
		return nil, err
	}
	if d.Detail != "" {
		if err := member("detail", d.Detail); err != nil {
			return nil, err
		}
	}
	if err := member("code", d.Code); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(d.Extensions))
	for name := range d.Extensions {
		if !reserved[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		if err := member(name, d.Extensions[name]); err != nil {
			return nil, err
		}
	}
	b.WriteString("}\n")
	return b.Bytes(), nil
}
