// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package service_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"code.jonnify.com/mx-echo/v7/service"
)

// greeting is the body of POST /api/greetings.
type greeting struct {
	Name string `json:"name"`
}

func greet(w http.ResponseWriter, r *http.Request) error {
	var in greeting
	if err := service.ReadJSON(w, r, 4<<10, &in); err != nil {
		return err
	}
	if in.Name == "" {
		return service.Refuse(http.StatusUnprocessableEntity, "name is missing")
	}
	return service.WriteJSON(w, http.StatusCreated, map[string]string{"text": "hello, " + in.Name})
}

// The whole main of a service: it stops on fv's signals, drains, and reports how it ended.
func Example() {
	main := func() {
		ctx, cancel := service.Signals()
		defer cancel()
		mux := http.NewServeMux()
		mux.Handle("POST /api/greetings", service.HandlerFunc(greet))
		os.Exit(service.Config{Address: "127.0.0.1:8080"}.Run(ctx, service.HostGuard(mux)))
	}
	_ = main
}

func ExampleHandlerFunc() {
	h := service.HostGuard(service.HandlerFunc(greet))
	for _, body := range []string{`{"name":"Ada"}`, `{"name":""}`, `{"nom":"Ada"}`} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/greetings", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		fmt.Print(rec.Code, " ", rec.Body)
	}
	// Output:
	// 201 {"text":"hello, Ada"}
	// 422 {"reason":"name is missing"}
	// 400 {"reason":"the body is not the JSON this route takes: json: unknown field \"nom\""}
}
