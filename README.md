# MX Echo v7

[![Go Reference](https://pkg.go.dev/badge/code.jonnify.com/mx-echo/v7.svg)](https://pkg.go.dev/code.jonnify.com/mx-echo/v7)
[![Go 1.27.4](https://img.shields.io/badge/go-1.27.4-00ADD8)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

MX Echo is a Go HTTP framework derived from LabStack Echo v5.4.6, with the fixes of v5.4.7 (since v6.0.0) and v5.5.0 (since v7.7.1). Its router, middleware and request-test helpers ship together as one module, `code.jonnify.com/mx-echo/v7`. Beside the framework, the module holds standalone packages for typed binding, server lifecycle, route patterns, request outcomes, request names and observation. They use no Echo type, so any `http.Handler` can use them. A service that the fv supervisor holds can opt into the `fibervisor` package to state its attempt, name its requests in fv's terms and report how it stopped. Each feature added since v6.3.0 is opt-in: with none of them used, the request path and every default stay as they were, but for the changes that the [changelog](CHANGELOG.md) names.

The minimum Go version is **1.27.4**. Build with 1.27.5 or later: it fixes security faults of the standard library that a server reaches. The latest release is **v7.7.1**.

## Install

**HTTP.** The router and middleware need only the root module, `code.jonnify.com/mx-echo/v7`. It has no SQLite dependency. Run this command in the directory containing your application's `go.mod`.

```sh
go get code.jonnify.com/mx-echo/v7@v7.7.1
```

Add the imports from the HTTP example below, then run `go mod tidy` in your application.

**Optional SQLite storage.** Import `code.jonnify.com/mx-echo/ownerstore/v7` from its own module. To try it from source, [add the store to your workspace](#develop-with-an-application).

**In-memory rate limiting.** The memory store is the separate module `code.jonnify.com/mx-echo/middleware/ratemem/v7` (`go get code.jonnify.com/mx-echo/middleware/ratemem/v7@v7.7.1`); then [choose a rate limiter store](#choose-a-rate-limiter-store). A custom store needs only the root module.

Before each release, the offline release trial (`rows/trial-proxy.sh`) serves every module on a local Go proxy.

## Serve a request

```go
package main

import (
	"log"
	"net/http"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/middleware"
)

func main() {
	e := echo.New()
	e.Use(middleware.RequestLogger(), middleware.Recover())
	e.GET("/hello/:name", func(c *echo.Context) error {
		return c.String(http.StatusOK, "Hello, "+c.Param("name")+"!")
	})
	if err := e.Start(":8080"); err != nil {
		log.Fatal(err)
	}
}
```

Run the program with `go run .`. A request to `http://localhost:8080/hello/Ada` returns `Hello, Ada!`. Pre-routing middleware registered with `e.Pre` runs before the router. Once a route matches, Echo calls its middleware and handler. Returned errors go to `HTTPErrorHandler`. Handlers have the signature `func(*echo.Context) error`, and `Context` is a concrete struct.

**Path parameters.** `:name` and `{name}` capture a path segment, and `*` captures the rest of the path. A parameter that ends a route takes the rest of the path too, unless `RouterConfig.ParamsMatchOneSegment` is set. `{name:expr}` captures a non-empty value that matches the regular expression `expr`, which is anchored at both ends and compiled when the route is added: `/users/{id:[0-9]+}` matches `/users/42` and not `/users/ada`. Brace parameters and literal text can share a segment: `/pkg/{name}_{version}_{arch}.deb` matches `/pkg/libfoo_2.0_arm64.deb`, and `/commit/{sha:[a-f0-9]{4,64}}.{ext:diff|patch}` matches `/commit/abcd.patch`. A parameter that literal text follows ends at the first byte of that text, and the last one takes the rest of the segment, so `/{p}.json` matches `/my.json` but not `/my.pkg.json`. At each point of the path the router tries literal text first, then the brace patterns, then `:name` and `{name}`, then `*`, and it moves on to the next of them when a branch fails. Brace patterns at the same point are tried from the left, part by part: longer literal text first, then a parameter with an expression, then more parts, then the order they were added. `c.Param`, `Routes()`, `Reverse`, 405 and automatic `HEAD` treat all of them alike. A brace that does not close or holds no name, an expression that does not compile, two parameters with no literal text between them in one segment, or a wildcard in the segment of a brace parameter makes `AddRoute` return an `*AddRouteError`, and makes `GET` and the other route methods panic.

## Compose a handler without the framework root

This example uses the standalone packages. The caller supplies a context for shutdown. The request handler uses the same integer conversion as an Echo handler.

```go
package service

import (
	"context"
	"fmt"
	"net/http"

	"code.jonnify.com/mx-echo/v7/bind"
	"code.jonnify.com/mx-echo/v7/server"
)

func Serve(ctx context.Context, address string) error {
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
```

Fibervisor's responses service composes an Echo router with the same lifecycle through `echo.StartConfig`. The supervisor starts one executable, probes its HTTP readiness, and cancels it by process identity. A listener error should reach the command's exit status. [HTTP handler and shutdown contracts](https://pkg.go.dev/net/http#Server.Shutdown)

## Packages

The eight standalone packages added from v6.2.0 to v6.5.0 belong to the root module. [examples/reference](examples/reference/) combines several of them without using Echo types.

The separate `ownerstore` module uses `code.jonnify.com/mx-echo/v7/reqid` for its keys and `modernc.org/sqlite` for storage. Importing `reqid` alone does not pull in the SQLite driver.

| Import | Responsibility |
| --- | --- |
| `code.jonnify.com/mx-echo/v7` | Route registration, request context, binding, responses and server lifecycle |
| `code.jonnify.com/mx-echo/v7/bind` | Convert strings and slices with pure functions, including defaults and typed time options |
| `code.jonnify.com/mx-echo/v7/server` | Serve any `http.Handler` with a caller-owned cancellation context, listener and shutdown policy, report how the stop ended and own work that outlives a request |
| `code.jonnify.com/mx-echo/v7/route` (since v7.1.0) | [Inspect routes and build paths](#use-route-metadata) without importing Echo |
| `code.jonnify.com/mx-echo/v7/route/pattern` | Read a route pattern into its static, parameter and wildcard parts with pure functions |
| `code.jonnify.com/mx-echo/v7/outcome` | Classify how a request ended and decide the status of an error response with pure functions |
| `code.jonnify.com/mx-echo/v7/reqid` | Name a request with a small value ordered by time, parse an incoming `traceparent`, and mint and read Ecd IDs (eids), the COR correlation value among them |
| `code.jonnify.com/mx-echo/ownerstore/v7` (its own module) | Keep a service's state in one SQLite file under Ecd ID keys, with the four outcomes of a write (committed, conflict, refused, unknown), a changefeed, durability classes D1 and D2 and one owner at a time |
| `code.jonnify.com/mx-echo/v7/observe` | Describe one finished request as a value, write it as JSON and hand it to a sink |
| `code.jonnify.com/mx-echo/v7/observe/stdhttp` | Name and observe the requests of any `http.Handler`, with the standard mux's pattern |
| `code.jonnify.com/mx-echo/v7/fibervisor` | Read the attempt the fv supervisor gave the process, state the build, and write observations as JSON lines |
| `code.jonnify.com/mx-echo/v7/service` (since v7.3.0) | [Run a small service with one call](#run-a-small-service-with-one-call): start, stop, exit status, the loopback rules, and reading and answering JSON |
| `code.jonnify.com/mx-echo/v7/site` (since v7.5.0) | [Serve a built page](#serve-a-built-page): cache rules, content tags, compressed files, private names and a page policy over any `http.Handler` |
| `code.jonnify.com/mx-echo/v7/mcp` (since v7.6.0) | [Offer tools to a model over MCP](#offer-tools-to-a-model): a table of tools, sign-in and scopes, and the checks the protocol asks for, as an `http.Handler` |
| `code.jonnify.com/mx-echo/v7/middleware` | HTTP middleware, including request logging, recovery, compression and the rate limiter with its store interfaces |
| `code.jonnify.com/mx-echo/middleware/ratemem/v7` (separate module, since v7.1.0) | Keep a token bucket per identifier in this process using `golang.org/x/time/rate` |
| `code.jonnify.com/mx-echo/middleware/echojwt/v7`, `echoprometheus/v7`, `echootel/v7` (separate modules, since v7.7.1) | [JWT, Prometheus and OpenTelemetry](#add-jwt-prometheus-or-opentelemetry) as middleware |
| `code.jonnify.com/mx-echo/v7/echotest` | Request contexts, response recorders and fixtures for handler tests |

The root package imports none of `fibervisor`, `mcp`, `observe/stdhttp`, `service` and `site`, and reads no fv environment. A test holds that rule for every package the root imports.

The root module also holds `ecd/problem`, `ecd/problem/echoadapter` and `ecd/redact`, documented in [ecd/README.md](ecd/README.md).

## Run a small service with one call

Package `service` (since v7.3.0) holds what small services wrote again around their routes. It composes `server`, `observe/stdhttp`, `fibervisor` and `outcome`, takes any `http.Handler`, and names no Echo type.

```go
package main

import (
	"net/http"
	"os"

	"code.jonnify.com/mx-echo/v7/service"
)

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

func main() {
	ctx, cancel := service.Signals()
	defer cancel()
	mux := http.NewServeMux()
	mux.Handle("POST /api/greetings", service.HandlerFunc(greet))
	os.Exit(service.Config{Address: "127.0.0.1:8080"}.Run(ctx, service.HostGuard(mux)))
}
```

- **One start.** `Config.Run` writes the bound address to standard output once it accepts connections, then its log as JSON lines. Standard error holds one line per finished request, or fv's call channel does when fv gave the process one (since v7.4.0).
- **One stop.** It drains when the context ends. Under fv the drain ends before fv's kill, so a held request ends the service with status 2 instead of being killed.
- **One exit status.** 0 after a drained stop, 2 after a forced one, 1 when the service could not serve or its work failed.
- **Work beside the server.** `Config.Work` runs a worker loop once the address is bound. The stop cancels it and waits for it. An error it returns ends the service, so a service whose work is dead does not look healthy.
- **This machine only.** `LoopbackPort` refuses an address that other hosts could reach, and `HostGuard` refuses a request whose Host is not this machine's, as a page with a rebound DNS name sends it, and (since v7.4.0) a write that a page of another origin made the browser send. `Run` applies neither by itself; it refuses an empty address (since v7.4.0), which would listen on every interface.
- **JSON.** `HandlerFunc` answers the error a handler returns. The client reads the reason of a `Refusal` and nothing of any other error: `Unavailable(err)` is a 503 that hides its cause. `ReadJSON` refuses unknown fields, a second value and a body over the limit, and says what is wrong with the body in words of its own.

The package does not serve pages or assets ([package `site`](#serve-a-built-page) does), terminate TLS, or answer problem details (`ecd/problem` does). A service that needs another composition uses the packages below it, as [examples/reference](examples/reference/) does.

## Serve a built page

Package `site` serves the files of one built tree, such as the `dist/` that `mx build --bundle` writes. It needs the standard library only and names no Echo type.

```go
package main

import (
	"net/http"
	"os"

	"code.jonnify.com/mx-echo/v7/service"
	"code.jonnify.com/mx-echo/v7/site"
)

func main() {
	ctx, cancel := service.Signals()
	defer cancel()
	page := site.Dir("dist", site.Options{
		Routes: true,
		Policy: func(html []byte) string { return site.Policy(html, "style-src 'self'") },
	})
	mux := http.NewServeMux()
	mux.Handle("/", page)
	os.Exit(service.Config{Address: "127.0.0.1:8080"}.Run(ctx, service.HostGuard(mux)))
}
```

- **Two sources.** `site.Dir` opens the directory on each request. It may be a symbolic link that a publish step points at a new tree, and it may be missing at the start: the page then answers 503 until it is there. `site.FS` serves an `embed.FS` or another `fs.FS` without a copy of its files in memory.
- **Caching.** A page is asked for again each time and answered with 304 when it is the same. A file below `assets/` whose name ends in the hash of its content, as in `main-CSqQ-_HI.js` or `Inter-Bold-d1093da8.woff2`, is kept for a year, any other file for a minute. A name that only looks like one, as `Inter-SemiBold.woff2`, gets a minute; the rule knows no acronyms, so give a script or a style of your own no name such as `core-UIModule.js`. The tag comes from the bytes that are sent, so it is the same on every machine. It changes with each publish that changes the file; where a build sets fixed file times, this holds on Linux and macOS, whose file systems also note when a file changed.
- **Compressed files.** The build writes `app.js.br` and `app.js.gz` beside `app.js`, or below a folder of their own (`Options.Encoded`). The client gets the one it accepts and likes best. Nothing is compressed on a request.
- **Paths of the page.** With `Options.Routes`, a path that names no file, and has no dot in its last segment, is answered with `index.html`, so the page's own routes work when they are opened directly. A missing `/assets/app.js` stays a 404.
- **Private names.** A name with a segment that starts with a dot is a 404, and so is the address of a compressed file. No name and no symbolic link leads out of a directory.
- **Page policy.** `site.Policy` makes a Content-Security-Policy that admits the inline scripts the page holds, each by its hash, and no other. A directive you give takes the place of the policy's own of that name, and `script-src` keeps the page's scripts beside your sources. A page has no policy unless `Options.Policy` is set.
- **Your own rules.** A `Cache-Control`, `Content-Type` or `Content-Security-Policy` that the handler set before the call stays. `Site.File` answers one file for a server that routes for itself:

```go
e.GET("/assets/*", func(c *echo.Context) error {
	page.File(c.Response(), c.Request(), "assets/"+c.Param("*"))
	return nil
})
```

The package does not compress, bundle or watch files, and does not proxy to `mx dev`. `middleware.Static` stays as it is, for a server that needs its folder listing or its place in an Echo chain.

## Offer tools to a model

Package `mcp` serves an MCP endpoint, through which a client such as Claude finds a server's tools and calls them. It needs the standard library only, and is an `http.Handler`.

```go
package main

import (
	"context"
	"log"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/mcp"
)

type city struct {
	Name string `json:"name"`
}

type forecast struct {
	Celsius int `json:"celsius"`
}

func lookUp(ctx context.Context, in city) (forecast, error) {
	if in.Name != "Oslo" {
		return forecast{}, mcp.Errorf("there is no station in %s; try Oslo", in.Name)
	}
	return forecast{Celsius: -4}, nil
}

func main() {
	endpoint, err := mcp.New(mcp.Config{
		Name: "weather", Version: "1.0.0",
		Hosts: []string{"weather.example.com"}, // behind a proxy on this machine
		Tools: []mcp.Tool{{
			Name:        "forecast",
			Description: "The temperature tomorrow in a city, in degrees Celsius.",
			Input:       mcp.Object(map[string]any{"name": map[string]any{"type": "string"}}, "name"),
			Hints:       &mcp.Hints{ReadOnly: true, Closed: true},
			Run:         mcp.Func(lookUp),
		}},
	})
	if err != nil {
		log.Fatal(err)
	}
	e := echo.New()
	e.Any("/mcp", echo.WrapHandler(endpoint))
	log.Fatal(e.Start("127.0.0.1:8080"))
}
```

- **Revisions.** The endpoint serves 2026-07-28, which has no handshake and no sessions, and 2025-11-25 and 2025-06-18, which begin with `initialize`. `Versions` narrows them or adds 2025-03-26. Every answer is one JSON object.
- **Tools.** The first level of the arguments is checked against the schema before the tool runs: what is required, unknown names, types and enums. The tool gets the arguments as they were checked. A string answers as text, any other value as JSON, and `mcp.Result` holds pictures and several items.
- **Errors.** The model reads an error made by `mcp.Errorf` and can try again. Of any other error it learns only that something failed; `Observe` gets the text, and without `Observe` the log does.
- **Sign-in.** `Auth.Check` finds the caller by the token (`mcp.BearerToken`) and says which scopes it holds. `tools/list` shows every tool to every caller. A caller without a token gets 401, and one without a tool's scope 403, both with the `WWW-Authenticate` header from which a client starts the sign-in. The server that issues the tokens and the document at `Auth.Metadata` (RFC 9728) are yours.
- **Pages and local servers.** A request from a page of another origin is 403 unless `Origins` lists it. A request that arrives on a loopback address must name this machine, a host of `Origins` or one of `Hosts`, so a page with a rebound DNS name does not reach a server on localhost. Behind a proxy on the same machine, put the public name in `Hosts`.
- **A page that calls from another origin** also needs CORS: put `middleware.CORSWithConfig` in front with the same origins, the request headers `Authorization`, `Content-Type`, `MCP-Protocol-Version`, `Mcp-Method` and `Mcp-Name`, and `WWW-Authenticate` exposed.
- **Clients that leave out metadata.** Revision 2026-07-28 wants its version, method and name in headers too, and a request without them is 400. `AllowMissingMetadata` accepts it, and `Observation.Missing` says what was missing. A header that disagrees with the body is always refused.
- **Resources, prompts and extensions.** `Modern` adds methods of your own for clients of 2026-07-28, such as `resources/list`.

The package does not stream: no progress messages, change notifications or questions to the person while a tool runs. It does not recover a tool's panic; `middleware.Recover` does. A server that needs those, or the client side of MCP, uses the official Go SDK.

## Add JWT, Prometheus or OpenTelemetry

Three modules (since v7.7.1) bring LabStack's add-ons to the types of MX Echo. LabStack's own take a `*echo.Context` of `github.com/labstack/echo/v5`, which is another type to Go, so they do not compile with MX Echo. The package names and their API are the same: change the import path and nothing else in the code.

| In place of | Import |
| --- | --- |
| `github.com/labstack/echo-jwt/v5` | `code.jonnify.com/mx-echo/middleware/echojwt/v7` |
| `github.com/labstack/echo-prometheus` | `code.jonnify.com/mx-echo/middleware/echoprometheus/v7` |
| `github.com/labstack/echo-otel/v5` | `code.jonnify.com/mx-echo/middleware/echootel/v7` |

```go
e.Use(echootel.NewMiddleware("api.example.com")) // a span and the HTTP metrics of each request
e.Use(echoprometheus.NewMiddleware("myapp"))     // counts and times each request, also a refused one
e.GET("/metrics", echoprometheus.NewHandler())   // serves what it counted, without a token
api := e.Group("/api", echojwt.JWT(secret))      // 401 without a valid token; the token is in the context as "user"
```

What differs from LabStack's:

- **`echojwt`** refuses an empty `[]byte` as a signing key, as a secret that is not set gives, also inside a `jwt.VerificationKeySet`, and a key of zero bytes only, which HMAC pads to the same: when the middleware is made, or, for a key from `KeyFunc`, when a token comes. Anybody can sign a token with the empty key. It also refuses a `TokenLookup` that names no known source, such as `cookies:token`, and `ErrorHandler` never gets a nil error.
- **`echoprometheus`** goes on when the push gateway cannot be reached; LabStack's `RunPushGatewayGatherer` ends the process with a nil pointer then. It gives a push up when the gateway does not answer within the interval, or 10 seconds if that is longer, and closes each answer. `PushGatewayURL` includes the job: `http://gateway:9091/metrics/job/myapp`. A client that sends a host or method that is no UTF-8 changes neither the answer nor the count.
- **`echootel`** names itself in traces and metrics: the scope is `code.jonnify.com/mx-echo/middleware/echootel/v7` and the version that of MX Echo. A dashboard that selects LabStack's scope needs the new name.

**Metrics and panics.** `echoprometheus` counts a request that panics only when `middleware.Recover` runs after it: `e.Use(echoprometheus.NewMiddleware("myapp"), middleware.Recover())`. `echootel` records the panic itself, in either order.

**Metrics on a public server.** Each new value of a Prometheus label is a series that stays in memory, and by default three of them come from the client: the path of an unknown route, the `Host` and the method. Set `DoNotUseRequestPathFor404`, and replace the other two:

```go
e.Use(echoprometheus.NewMiddlewareWithConfig(echoprometheus.MiddlewareConfig{
	DoNotUseRequestPathFor404: true,
	LabelFuncs: map[string]echoprometheus.LabelValueFunc{
		"host": func(*echo.Context, error) string { return "api.example.com" },
		"method": func(c *echo.Context, _ error) string {
			switch m := c.Request().Method; m {
			case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
				return m
			}
			return "other"
		},
	},
}))
```

## Run under the fv supervisor (opt-in)

`fibervisor` is for a service that fv holds. A service that does not import it carries none of it. The package writes no fv record, and reaches fv over nothing but the call channel a service asks it for: it starts no process, no goroutine and no `init`. Under fv, a service reads its supervision once at start:

```go
package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/signal"

	"code.jonnify.com/mx-echo/v7/fibervisor"
	"code.jonnify.com/mx-echo/v7/observe"
	"code.jonnify.com/mx-echo/v7/observe/stdhttp"
	"code.jonnify.com/mx-echo/v7/server"
)

func main() {
	os.Exit(run())
}

func run() int {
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
```

What each piece gives:

- `fibervisor.Read` returns the attempt as a `Supervision`: the trace, the attempt's path and `AttemptNode`, the node id that `fv show` and `fv stop` accept. When fv does not hold the process it returns the zero `Supervision` and false.
- `fibervisor.LinesOf` adds `trace` and `attempt_node` to each JSON line when the supervision has fv's shapes and both keys fit. For the zero `Supervision`, or a value outside those shapes, it writes exactly what `fibervisor.Lines` writes.
- `Supervision.Calls` (since v7.4.0) returns the call channel fv gives a service under `fv run --calls lines`, or `calls: lines` in a stack, and false without one. Give the writer directly to `fibervisor.Lines` or `LinesOf`. The service in `service.Config` does this by default. An explicit `Stderr` still takes precedence.
- Each line says what became of one request: its name, the route's pattern, the method, the status. Since v7.4.0 it also holds `start_ms` and `dur_us`, when the request reached the service and how long it took, and `cor`, the correlation id its headers carried, when they carried a valid one.
- `fibervisor.StopSignals` names the signals fv stops a leaf with: SIGTERM and an interrupt. The package installs no handler.
- `server.StopReport.ExitCode(err)` is the exit status of `main`: 0 after a requested, drained stop; 2 after a requested, forced one; 1 otherwise. It exits nothing. With `OnStop` unset, the report is zero and the status is 1.
- `Supervision.RequestNode(id)` returns the node id fv would derive for a request under the attempt. It is derived, not recorded, so `fv show` refuses it, unless the request's line went to fv's call channel: then `fv show` answers with that line.
- `Supervision.Transport(next)` sends each outgoing request whose context names a request with a `traceparent` naming that node. Use it as `&http.Client{Transport: sup.Transport(nil)}`.
- `Supervision.Env(base)` gives a child process the environment under which `fv run` records it as a child of the attempt. `Supervision.LinkEnv(base, id)` gives one under which fv records a new root in the same trace, linked to the request. Both remove `FV_CALLS` and `FV_CALLS_MAX` because the child gets no call channel. A nil base is `os.Environ()`, as with `os/exec`.
- `Supervision.Grace` returns the stop grace fv gives the attempt, from `FV_GRACE_MS`, which fv sets for every leaf. It reports false when the process is not under fv, or is under an fv older than mx `335936bd` (21 Nov 2026): the grace is unknown, not zero.
- `Supervision.DrainFor(want)` returns the drain to give `server.StartConfig.GracefulTimeout`, so that fv's kill does not land in the middle of a drain: `want` while the grace is unknown, otherwise the grace less 500 ms, raised to 100 ms if lower, then capped by a positive `want`, which is never lengthened. Under a known grace a `want` of 0 or less is read as no want. The reference service passes it as its `GracefulTimeout`.

**Call size.** `Lines` and `LinesOf`, given the channel itself, write each call at once, including the final LF. The channel reads `FV_CALLS_MAX` once as a positive decimal byte count. The ceiling is 512 bytes on macOS and 4,096 on Linux. An older fv that omits the variable, malformed text or zero uses the same ceiling. Any other write passes as it is, also from a buffer around the channel: `Lines` then does not see the limit, and fv drops a longer line and counts it as bad.

On that channel only, `Lines` and `LinesOf` keep a fitting line byte for byte. To fit a longer observation they omit whole fields in order, first `attempt`, then `build`, then `handler`, and finally `start_ms` and `dur_us` together. `LinesOf` spends any remaining space on the pair `trace` and `attempt_node`. The channel already identifies the attempt. Use the `node` from `fv calls REF --json` with `fv show NODE` to see the trace, attempt and call even when those fields are absent.

If the request id, caller link, correlation, method, route, admission and outcome still cannot fit, no call is written. Standard error names the dropped request and the byte limit. An ordinary writer gets the full observation regardless of `FV_CALLS_MAX`.

**Checked under a real fv** (the stand's fv row): `fv run` starts the reference service; `fv show` given the `attempt_node` of one of its lines exits 0 and names the service's pid; `fv show` refuses a request's id; after `fv stop` the service drains, exits 0 and leaves no process of its group. `rows/fibervisor-fv.rows.sh` also runs the reference under fv 0.1.0 with `--grace 1000` and a request held open: `DrainFor` gives a 500 ms drain, and the service exits 2 before fv's kill. By hand, on Linux with fv of mx `0c9c6f53`: a service on `service.Config` under `fv run --calls lines` answered five requests, a panic among them, and `fv calls` gave back five lines with their start and duration, and the correlation id on the one request that carried a valid one.

**Not yet run under a real fv:** `Env`, `LinkEnv` and `Transport`. The tests of `Grace` and `DrainFor` set `FV_GRACE_MS` themselves, as fv's door does.

## Compatibility

- **Moving from v6.** The v7.0.0 release changed the module suffix from `/v6` to `/v7` and removed `mxdb`. Use the full paths in [Packages](#packages). v6 stayed source-compatible from v6.1.0 on. Identifiers that moved into a standalone package remain in the root as aliases, such as `TimeOpts` and `ErrInvalidCertOrKeyType`, and `echo.StartConfig` remains available. Reflection reports `code.jonnify.com/mx-echo/v7/bind` as the defining package of `TimeOpts`. Each patch release from v6.6.1 to v6.7.1 keeps every exported identifier with the same type, and adds or moves nothing.
- **New behaviour is opt-in.** `Config.Observer`, `OnStop`, `server.Owner`, `Echo.Freeze` and the `fibervisor` methods change nothing until a service uses them.
- **Defaults are unchanged.** With none of the v6.8.0 additions used, the request path and every default are those of v6.7.1.
- **No cost when off.** With no observer set, the request path is the one of v6.1.0, and a routed request allocates nothing more.

MX Echo follows semantic versioning under the `/v7` module path. Minor releases add API, and where one changes what existing code does, as v7.4.0 does, the changelog says so. Patch releases fix behaviour and change no exported identifier.

### Upgrading

The published v6.0.0 tag declares the historical module path `github.com/fiberfx/echo/v6`. When upgrading from v6.0.0, update the imports of the framework, middleware and test helpers together. The Go package name remains `echo`.

For an application moving from v5, change Echo imports in handlers, middleware and tests together. Go treats types from the two module paths as distinct. A dependency that accepts `*echo.Context` or returns `echo.MiddlewareFunc` must use the same module path as its caller. Standard `http.Handler` implementations can be mounted with `echo.WrapHandler`.

## Changes in v7.1.0

Up to v7.0.3, `echo.WrapMiddleware` built its middleware on every request and the route types were defined only in `echo`. Both examples below run against v7.1.0. Try one at a time in an empty application module. Save it as `main.go` and run `go run .` there.

### Adapt HTTP middleware

For middleware of type `func(http.Handler) http.Handler`, use `e.Use(echo.WrapMiddleware(m))`. Use `echo.WrapHandler(h)` when the endpoint itself is an `http.Handler`.

Up to v7.0.3 the wrapper called `m` on every request. From v7.1.0 it calls `m` once, when you create the wrapper. All routes using that wrapper share the resulting handler, so protect shared state against concurrent access. Keep per-request work inside `ServeHTTP`.

Middleware can respond directly or call `next.ServeHTTP(w, r)` synchronously. Derive any new context from `r.Context()`, for example with `r.WithContext(context.WithValue(r.Context(), key, value))`. Replacing it with `context.Background()` loses the link to the Echo handler. Calling `next` then produces HTTP 500.

```go
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"

	"code.jonnify.com/mx-echo/v7"
)

func countRequests(next http.Handler) http.Handler {
	var count atomic.Int64
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Requests", strconv.FormatInt(count.Add(1), 10))
		next.ServeHTTP(w, r)
	})
}

func main() {
	e := echo.New()
	e.Use(echo.WrapMiddleware(countRequests))
	e.GET("/hello/:name", func(c *echo.Context) error {
		return c.String(http.StatusOK, "Hello "+c.Param("name"))
	})

	for _, name := range []string{"Ada", "Sam"} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/hello/"+name, nil))
		fmt.Println(rec.Header().Get("X-Requests"), rec.Body.String())
	}
}
```

The two requests print `1 Hello Ada` and `2 Hello Sam`. Up to v7.0.3 both counts were `1`.

**Custom routers.** `echo.WrapMiddleware` copies the route pattern from `c.Path()` to `r.Pattern` and the values from `c.PathValues()` to the HTTP request before running middleware. If your router rejects a preliminary match, check fallback routes and automatic `HEAD` handling first. Keep the selected endpoint’s values. If no endpoint matches, remove the rejected path values from the Echo context before returning a 404 or 405 handler. Otherwise, middleware on a parent route can read a discarded value through `r.PathValue("name")`. By default a parameter that ends a route, such as `:name` in `/items/:name`, takes the rest of the path. Set `RouterConfig.ParamsMatchOneSegment` to make it match one segment, as `{name}` does in `net/http`. `/items/a/b` then answers 404 unless another route such as `/items/*` matches, so no capture has to be rejected. With `UseEscapedPathForMatching` an encoded slash (`%2F`) separates segments. With `UnescapePathParamValues` a matched `a%2Fb` is returned as `a/b`.

### Use route metadata

Import `code.jonnify.com/mx-echo/v7/route` to inspect routes or build paths without importing the server. Route registration still uses `echo.Route`.

Existing code can keep `echo.RouteInfo`. It is an alias for `route.Info`, so values pass between the two packages without conversion. The aliases `echo.Routes`, `echo.PathValue` and `echo.PathValues` refer to types of the same name in `route`.

For `t := reflect.TypeOf(echo.RouteInfo{})`, `t.Name()` now returns `Info` and `t.PkgPath()` returns `code.jonnify.com/mx-echo/v7/route`.

```go
package main

import (
	"fmt"

	"code.jonnify.com/mx-echo/v7/route"
)

func main() {
	user := route.Info{Path: "/users/:id"}
	fmt.Println(user.Reverse(42))
}
```

This prints `/users/42`. `Reverse` substitutes values in path order without URL escaping.

### Choose a rate limiter store

If you supply your own `middleware.RateLimiterStore`, keep `e.Use(middleware.RateLimiter(store))`. The store must implement `Allow(string) (bool, error)`. If it also implements `middleware.RateLimiterStoreContext`, the middleware calls `AllowContext` instead so the store can set response headers.

Up to v7.0.3 the memory store was `middleware.NewRateLimiterMemoryStore(20)`. From v7.1.0, import `code.jonnify.com/mx-echo/middleware/ratemem/v7` and use `ratemem.New(20)`. Keep `middleware.RateLimiter` and `middleware.RateLimiterWithConfig`. The other names moved to `ratemem` under shorter names, since the package already says "rate limiter memory store":

| Up to v7.0.3 (`middleware`) | From v7.1.0 (`ratemem`) |
|---|---|
| `NewRateLimiterMemoryStore` | `New` |
| `NewRateLimiterMemoryStoreWithConfig` | `NewWithConfig` |
| `RateLimiterMemoryStore` | `Store` |
| `RateLimiterMemoryStoreConfig` | `Config` |
| `DefaultRateLimiterMemoryStoreConfig` | `DefaultConfig` |
| `Visitor` | `Visitor` |

**Clients that change their address (since v7.6.0).** The memory store remembers each client until it has been idle for `ExpiresIn`, 3 minutes by default. A client with many addresses can fill the memory in that time: a million hold about 200 MB. It also gets a new limit with each address. On a public server, set both of these:

```go
e.Use(middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
	Store:               ratemem.NewWithConfig(ratemem.Config{Rate: 20, MaxVisitors: 10_000}),
	IdentifierExtractor: middleware.IdentifyByNetwork,
}))
```

- `MaxVisitors` is how many clients the store remembers at most; 10,000 hold about 3 MB. When a new one comes and the store is full, the one seen longest ago is forgotten, and has a full bucket should it come back. Choose more than the clients you expect within `ExpiresIn`: a client with more addresses than `MaxVisitors` that takes them in turn meets no limit at all, which matters for a strict limit such as one on sign-in attempts. Without it there is no limit, as before.
- `middleware.IdentifyByNetwork` names an IPv6 client by its /64, which one host usually holds whole, and an IPv4 client by its address. An IPv4 address that a translator wrote into `64:ff9b::/96` counts as that IPv4 address. The extractor works with any store and takes the address from `c.RealIP()`, so behind a proxy set `Echo.IPExtractor` first, or all clients share the proxy's limit.

## Open the workspace

Open the directory containing [go.mod](go.mod) in GoLand or another Go editor. The commands below cover the root module. Go stops at nested module boundaries. Repeat the commands in `ownerstore/` and in each folder of `middleware/` that has a `go.mod`.

```sh
go version
go list ./...
go test ./...
go vet ./...
go test -race ./...
```

The `go` directive sets the minimum supported toolchain. To check every module from the repository root, use `GOTOOLCHAIN=go1.27.4 make check`. `make init` downloads the module dependencies and installs the pinned linter. Put the Go binary installation directory on your `PATH` before running `make check`.

| Target | What it runs |
| --- | --- |
| `make check` | Run `lint`, `vet`, `race` and `tidy` in each module (default target) |
| `make init` | Download module dependencies and install golangci-lint v2.15.0 |
| `make lint` | golangci-lint with the repository's [configuration](.golangci.yaml) |
| `make vet` | `go vet ./...` |
| `make test` | Short tests, `go test -short ./...` |
| `make race` | The full suite with the race detector |
| `make benchmark` | Benchmarks with allocation reports |
| `make test_version` | `vet` and `race` in a `golang:1.27.4` container |
| `make help` | List the targets |

`GOWORK=off go mod tidy -diff` checks the dependency manifest independently of a contributor workspace.

### Develop with an application

Place the `mx-echo` and `myapp` checkouts side by side. From their parent directory, create a workspace for the HTTP module and your application.

```sh
go work init ./mx-echo ./myapp
```

If a workspace already exists, use `go work use ./mx-echo ./myapp` instead. Add only the optional modules your application imports.

| Your application uses | Run from the parent directory |
| --- | --- |
| In-memory rate limiting | `go work use ./mx-echo/middleware/ratemem` |
| SQLite storage | `go work use ./mx-echo/ownerstore` |
| JWT, Prometheus or OpenTelemetry | `go work use ./mx-echo/middleware/echojwt` (or `echoprometheus`, `echootel`) |

Test your application from the same directory.

```sh
go -C myapp test ./...
```

## Contributing

Run `make check` before proposing a change. Use `go test -race ./...` when changing request handling or shared state. Preserve the order of pre-routing, group and route middleware when changing the request path. Use the module paths in [Packages](#packages) and retain upstream attribution in inherited files. [CLAUDE.md](CLAUDE.md) maps each responsibility to its source files.

## Changes and roadmap

The [changelog](CHANGELOG.md) records every MX Echo release from v6.0.0; LabStack's history to v5.4.6 and the v5.4.7 changes adopted in v6.0.0 are in `CHANGELOG.md` at the tag `v7.0.2`. The [roadmap](ROADMAP.md) describes the FiberFX line.

## Origins and license

MX Echo builds on the work of Vishal Rana, Nitin Rana, Martti T., Roland Lammel, Pablo Andres Fuente and the [LabStack Echo contributors](https://github.com/labstack/echo/graphs/contributors). It is released under the MIT terms in [LICENSE](LICENSE), Copyright (c) 2026 Jonnify; [NOTICE.txt](NOTICE.txt) credits Echo v5 by LabStack and keeps LabStack's notice for the portions derived from it.
