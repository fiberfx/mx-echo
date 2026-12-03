// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// The plant of row A14-02 (rows/rung4.rows.sh): in a scratch copy of ecd/problem/echoadapter the row replaces
// echo.ProblemDetailsHTTPErrorHandler(false) with plantedMX(), a handler that answers mx-echo's problems as mx-echo
// does but adds a code member. Row A14-02 must turn red. Never compiled in the tree (Go skips testdata folders).

package echoadapter

import (
	"errors"
	"net/http"

	"github.com/fiberfx/mx-echo/v7"
)

func plantedMX() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		var pe *echo.ProblemError
		if !errors.As(err, &pe) {
			var pder echo.ProblemErrorer
			if errors.As(err, &pder) {
				pe = pder.ProblemError()
			}
		}
		if pe == nil {
			pe = &echo.ProblemError{}
		}
		p := *pe
		if p.Status == 0 {
			p.Status = http.StatusInternalServerError
		}
		if p.Type == "" {
			p.Type = "about:blank"
		}
		if p.Title == "" {
			p.Title = http.StatusText(p.Status)
		}
		c.Response().Header().Set(echo.HeaderContentType, echo.MIMEApplicationProblemJSON)
		_ = c.JSON(p.Status, struct {
			echo.ProblemError
			Code string `json:"code"`
		}{p, "planted"})
	}
}
