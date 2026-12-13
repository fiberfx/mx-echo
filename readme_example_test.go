// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package echo_test

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/bind"
	"code.jonnify.com/mx-echo/v7/fibervisor"
	"code.jonnify.com/mx-echo/v7/httpadapter"
	"code.jonnify.com/mx-echo/v7/middleware"
	"code.jonnify.com/mx-echo/v7/observe"
	"code.jonnify.com/mx-echo/v7/observe/stdhttp"
	"code.jonnify.com/mx-echo/v7/route"
	"code.jonnify.com/mx-echo/v7/server"
)

// The Go blocks of README.md, each body verbatim, so that go vet and go test compile them. The examples that serve
// until they are stopped have no Output comment: they are compiled and not run. The two blocks under
// "Unreleased changes" print and finish, so they are run and their Output is the README's.

// Example_quickStart is the body of main in the README's quick start.
func Example_quickStart() {
	e := echo.New()
	e.Use(middleware.RequestLogger(), middleware.Recover())
	e.GET("/hello/:name", func(c *echo.Context) error {
		return c.String(http.StatusOK, "Hello, "+c.Param("name")+"!")
	})
	if err := e.Start(":8080"); err != nil {
		log.Fatal(err)
	}
}

// readmeServe is Serve of the README's package service, on the standard mux with bind and server.
func readmeServe(ctx context.Context, address string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /count", func(w http.ResponseWriter, r *http.Request) {
		count, err := bind.ParseValueOr[int](r.URL.Query().Get("n"), 1)
		if err != nil {
			http.Error(w, "n must be an integer", http.StatusBadRequest)
			return
		}
		fmt.Fprintln(w, count)
	})
	return (server.StartConfig{Address: address}).Start(ctx, mux)
}

// Example_standaloneServer calls the README's Serve as its own program would.
func Example_standaloneServer() {
	if err := readmeServe(context.Background(), ":8080"); err != nil {
		log.Fatal(err)
	}
}

// readmeRun is run of the README's supervised service; its main is os.Exit(run()).
func readmeRun() int {
	ctx, cancel := signal.NotifyContext(context.Background(), fibervisor.StopSignals()...)
	defer cancel()

	sup, _ := fibervisor.Read() // the zero Supervision when fv does not hold the process
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})
	h := stdhttp.Wrap(mux, observe.Observer{
		Sink:    fibervisor.LinesOf(os.Stderr, sup),
		Attempt: sup.Path,
		Build:   fibervisor.Build(),
	})

	var stop server.StopReport
	err := (server.StartConfig{
		Address: "127.0.0.1:8080",
		OnStop:  func(r server.StopReport) { stop = r },
	}).Start(ctx, h)
	return stop.ExitCode(err)
}

// Example_supervisedService is the README's main of the supervised service.
func Example_supervisedService() {
	os.Exit(readmeRun())
}

// readmeCountRequests is countRequests of the README's «Adapt HTTP middleware» block.
func readmeCountRequests(next http.Handler) http.Handler {
	var count atomic.Int64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Requests", strconv.FormatInt(count.Add(1), 10))
		next.ServeHTTP(w, r)
	})
}

// Example_adaptHTTPMiddleware is the body of main in the README's «Adapt HTTP middleware» block.
func Example_adaptHTTPMiddleware() {
	e := echo.New()
	e.Use(httpadapter.WrapMiddleware(readmeCountRequests))
	e.GET("/hello/:name", func(c *echo.Context) error {
		return c.String(http.StatusOK, "Hello "+c.Param("name"))
	})

	for _, name := range []string{"Ada", "Sam"} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/hello/"+name, nil))
		fmt.Println(rec.Header().Get("X-Requests"), rec.Body.String())
	}
	// Output:
	// 1 Hello Ada
	// 2 Hello Sam
}

// Example_routeMetadata is the body of main in the README's «Use route metadata» block.
func Example_routeMetadata() {
	user := route.Info{Path: "/users/:id"}
	fmt.Println(user.Reverse(42))
	// Output:
	// /users/42
}
