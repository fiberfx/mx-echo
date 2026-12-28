# Working on MX Echo

Open the module root in GoLand or use the Go tools from that directory. The module is `code.jonnify.com/mx-echo/v7`. Its minimum Go version is 1.27.4. The [README](README.md) includes a tested server example and the steps for developing Echo and an application in the same Go workspace.

## Development commands

- `go list ./...` lists the framework and its subpackages.
- `go test ./...` runs the tests. Use `go test -race ./...` when changing request handling or shared state.
- `go vet ./...` checks the module. `make check` also runs the configured linter and race suite.
- `go test -run='^$' -bench=. -benchmem ./...` runs the benchmarks.
- `GOWORK=off go mod tidy -diff` checks the dependency manifest independently of a contributor workspace.

## Where to make a change

| Responsibility | Source |
| --- | --- |
| Route registration, middleware composition, request dispatch | `echo.go`, `group.go`, `router.go` |
| Request and response state | `context.go`, `response.go` |
| Standalone string conversion | `bind/` |
| HTTP listener, TLS and shutdown | `server/`, with the root adapter in `server.go` |
| One call that runs a small service over any `http.Handler`, loopback rules, JSON in and out | `service/` (imports no Echo type; `service/imports_test.go` holds the list) |
| Serving a built page: cache rules, content tags, compressed files, private names, page policy | `site/` (imports the standard library only; `site/imports_test.go` holds the rule) |
| An MCP endpoint: tools, sign-in and scopes, revisions, argument checks | `mcp/` (imports the standard library, `internal/jsonrpc` and `internal/mcprule`; `mcp/imports_test.go` holds the rule) |
| Body and parameter binding | `bind.go`, `binder.go`, `binder_generic.go` |
| Middleware implementations | `middleware/` |
| Public testing helpers | `echotest/` |
| Route metadata without the server | `route/` |
| `net/http` middleware and handlers around Echo (`WrapMiddleware`, `WrapHandler`) | `echo.go` |
| In-memory rate limiter store and the owner store (nested modules: run the Go commands in their folders, or `make check` from the root) | `middleware/ratemem/`, `ownerstore/` |
| JWT, Prometheus and OpenTelemetry on the types of MX Echo, derived from LabStack's add-ons (nested modules) | `middleware/echojwt/`, `middleware/echoprometheus/`, `middleware/echootel/` |
| ECD packages | `ecd/`, with `ecd/README.md` |

Handlers have the signature `func(*echo.Context) error`. Middleware wraps an `echo.HandlerFunc`. Preserve the order of pre-routing, group and route middleware when changing the request path. Keep package imports under the v7 module path and retain upstream attribution in inherited files.
