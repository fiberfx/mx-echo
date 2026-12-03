// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echoadapter_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/fiberfx/mx-echo/v7"
	"github.com/fiberfx/mx-echo/v7/ecd/problem"
	"github.com/fiberfx/mx-echo/v7/ecd/problem/echoadapter"
)

// orderRejectedError is an application error; any type with Problem() qualifies.
type orderRejectedError struct{}

func (orderRejectedError) Error() string { return "order rejected" }
func (orderRejectedError) Problem() problem.Details {
	return problem.Details{
		Type:    "https://shop.example/problems/order-rejected",
		Title:   "Order rejected",
		TitleJA: "注文は受け付けられません",
		Status:  422,
		Code:    "order_rejected",
	}
}

// Example_problemAdapter installs the adapter as Echo's error handler, keeping
// the previous handler as the fallback, and renders a typed application
// problem.
func Example_problemAdapter() {
	e := echo.New()
	h, err := echoadapter.ErrorHandlerConfig{
		Render: problem.RenderConfig{Language: problem.English},
	}.ToErrorHandler(e.HTTPErrorHandler)
	if err != nil {
		panic(err)
	}
	e.HTTPErrorHandler = h
	e.POST("/write", func(c *echo.Context) error {
		return orderRejectedError{}
	})
	show := func(w *httptest.ResponseRecorder) {
		h := w.Header()
		fmt.Println(w.Code, h.Get("Content-Type"), h.Get("Content-Language"),
			h.Get("Cache-Control"), h.Get("Idempotent-Replayed") == "true")
		var body bytes.Buffer
		if err := json.Indent(&body, w.Body.Bytes(), "", "  "); err != nil {
			panic(err)
		}
		fmt.Print(body.String())
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/write", nil))
	show(w)
	// Output:
	// 422 application/problem+json en no-store false
	// {
	//   "type": "https://shop.example/problems/order-rejected",
	//   "title": "Order rejected",
	//   "status": 422,
	//   "code": "order_rejected"
	// }
}
