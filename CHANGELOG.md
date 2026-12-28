# Changelog

## MX Echo v7.7.1 — 2026-12-28

The first release after v7.6.0: v7.7.0 was prepared and never published.

The fixes of LabStack Echo v5.5.0, and JWT, Prometheus and OpenTelemetry on the types of MX Echo.

- `code.jonnify.com/mx-echo/v7`: Fixed, as in LabStack Echo v5.5.0. A read error before the first byte of `Context.Stream`, and a serializer that fails in `Context.JSONP`, reach the error handler instead of ending an answer with status 200. CORS answers an allowed origin as the request sent it: a browser refuses the configured spelling when the case differs. `Response.Flush` in a `Before` callback no longer runs the callbacks again without end. `BindBody` reads the media type without regard to case, and a nil embedded pointer to a scalar is bound instead of panicking. `Context.SetRequest` drops the query parameters it had parsed. `CSRFConfig.ErrorHandler` also gets a rejection by `Sec-Fetch-Site`. Two rewrite middlewares that share a map of regular expressions no longer see each other's rules; here the same holds for two proxies. `Decompress` reads `x-gzip`. `BodyDump` keeps the bytes of a short write. A negative `RecoverConfig.StackSize` is refused when the middleware is made. A pooled context keeps no path parameters of an earlier request in memory; a slice from `Context.PathValues` that is read after the handler has returned is empty now, so copy it first.
- `code.jonnify.com/mx-echo/v7`: Changed with these fixes. `StartTLS` no longer writes the certificate into the caller's `TLSConfig`: a listener that the caller made from the same config needs its own certificate. With `AutoHandleHEAD`, `Allow` lists `HEAD` and a `HEAD` answer has the `Content-Type` of `GET`. `Router.Remove` keeps the `RouteNotFound` route of a path when another route of it is removed, and removes it by the method `echo.RouteNotFound`. A `CSRFConfig.ErrorHandler` that returns nil for a `Sec-Fetch-Site` rejection now gives an empty 200. During `JSONP` a custom `JSONSerializer` gets a wrapped writer from `c.Response()`: use `echo.UnwrapResponse`.
- `code.jonnify.com/mx-echo/v7`: Fixed beyond LabStack Echo v5.5.0. `Context.Stream` keeps its status when the reader flushes the response before the first byte, as server-sent events do. After `Router.Remove`, a 405 no longer has the path of the removed route.
- `code.jonnify.com/mx-echo/v7`: Fixed, package `fibervisor`: a line for fv's call channel fits the channel's byte limit, its newline included. On macOS a call with a caller and a correlation id could pass the limit and was lost. A reader of these lines must allow [optional fields to be absent](README.md#run-under-the-fv-supervisor-opt-in). `Supervision.Env` and `LinkEnv` remove `FV_CALLS_MAX` along with `FV_CALLS`. Added: `observe.Observation.AppendBoundedJSON`, the same size rule for the JSON alone.
- `code.jonnify.com/mx-echo/v7`: Changed: the types of `ecd/problem` begin with `https://code.jonnify.com/mx-echo/problems/`. Up to v7.6.0 they began with `https://echo.jonnify.com/ecd/problems/`, a host that no longer exists. A client that compares `type` needs the new address; `code` is as it was. [PROBLEMS.md](ecd/problem/PROBLEMS.md) describes each type.
- `code.jonnify.com/mx-echo/middleware/echojwt/v7`: the first release: LabStack's echo-jwt v5.0.2 on the types of MX Echo ([how to change over](README.md#add-jwt-prometheus-or-opentelemetry)). An empty `[]byte` as a signing key is refused, also in a `jwt.VerificationKeySet` or from `KeyFunc`, and so is a key of zero bytes only, which HMAC pads to the same. So is a `TokenLookup` that names no known source. `ErrorHandler` never gets a nil error: LabStack's gives it one when nothing looked for a token, and a handler that returns it with `ContinueOnIgnoredError` lets the request through.
- `code.jonnify.com/mx-echo/ownerstore/v7`: requires `code.jonnify.com/mx-echo/v7` v7.7.1; no other change.
- `code.jonnify.com/mx-echo/middleware/ratemem/v7`: requires `code.jonnify.com/mx-echo/v7` v7.7.1; no other change.
- `code.jonnify.com/mx-echo/middleware/echoprometheus/v7`: the first release: LabStack's echo-prometheus v0.0.1 on the types of MX Echo. `RunPushGatewayGatherer` goes on when the gateway cannot be reached, where LabStack's ends the process. It gives up a push that the gateway does not answer, where LabStack's waits for good, closes each answer, and uses no buffer twice. A host, method or label value that is no UTF-8 is counted with its bytes replaced; LabStack's answers such a request with 500 and does not count it.
- `code.jonnify.com/mx-echo/middleware/echootel/v7`: the first release: LabStack's echo-otel v5.0.0 on the types of MX Echo. Its scope name, its version and `TracerKey`'s value are its own.

## MX Echo v7.6.0 — 2026-12-28

Package `mcp` offers a server's tools to a model over MCP. The rate limiter can hold a limited number of clients and count an IPv6 network as one. Nothing that v7.5.0 had changes, but for a `ratemem.Config` built without field names, which no longer compiles.

- `code.jonnify.com/mx-echo/v7`: Added: package `mcp`, which serves an MCP endpoint over any `http.Handler` ([example](README.md#offer-tools-to-a-model)). `New` takes a table of tools with their schemas and scopes and serves revision 2026-07-28 and the earlier 2025-11-25 and 2025-06-18. It checks the origin, the host, the headers the protocol asks for and the arguments, answers 401 and 403 with the challenge from which a client signs in, and shows the model only the errors written for it with `Errorf`. It is opt-in: the root package does not import it, and it needs the standard library only.
- `code.jonnify.com/mx-echo/v7`: Added: `middleware.IdentifyByNetwork`, an `IdentifierExtractor` for the rate limiter that names an IPv6 client by its /64 and an IPv4 client by its address, also one that a translator wrote into `64:ff9b::/96`. The default names each address, and one IPv6 host has 2^64 of them.
- `code.jonnify.com/mx-echo/ownerstore/v7`: requires `code.jonnify.com/mx-echo/v7` v7.6.0; no other change.
- `code.jonnify.com/mx-echo/middleware/ratemem/v7`: Added: `Config.MaxVisitors`, how many visitors the store remembers at most ([when to set it](README.md#choose-a-rate-limiter-store)). A client that keeps changing its identifier could fill the memory: a million hold about 200 MB until they have been idle for `ExpiresIn`. When the store is full, the visitor seen longest ago is forgotten. Without it there is no limit, as before. A `Config` built without field names no longer compiles: name them. Requires `code.jonnify.com/mx-echo/v7` v7.6.0.

## MX Echo v7.5.0 — 2026-12-28

Package `site` serves a built page with one set of rules for caching, tags, compressed files and private names. Nothing that v7.4.0 had changes.

- `code.jonnify.com/mx-echo/v7`: Added: package `site`, which serves the built page of a web application over any `http.Handler` ([example](README.md#serve-a-built-page)). `Dir` serves a directory and follows a symbolic link that a publish step repoints, `FS` serves an `embed.FS` without a copy in memory. Each file has a tag made of its content, one of three cache rules, and its `.br` or `.gz` file when the client accepts it; hidden names and the addresses of compressed files are 404. `Options.Routes` answers the page's own paths with `index.html`, and `Policy` makes a Content-Security-Policy that admits the page's inline scripts by hash.
- `code.jonnify.com/mx-echo/ownerstore/v7`: requires `code.jonnify.com/mx-echo/v7` v7.5.0; no other change.
- `code.jonnify.com/mx-echo/middleware/ratemem/v7`: requires `code.jonnify.com/mx-echo/v7` v7.5.0; no other change.

## MX Echo v7.4.0 — 2026-12-27

A request's line says when it began, how long it took and whose flow it is, and goes to fv's call channel where there is one. Package `service` is stricter about what a client reads and who may write to it.

- `code.jonnify.com/mx-echo/v7`: Added: `observe.Observation` gains `Correlation`, the COR of the request's headers by `reqid.CorrelationOf`, and `StartMilli` and `DurMicro`, when the request reached the edge and how long it took until the error handler had returned. Both edges, `Config.Observer` and `observe/stdhttp`, fill them. `AppendJSON`, and so `fibervisor.Lines` and `LinesOf`, writes them after the twelve keys as `cor`, `start_ms` and `dur_us`, each only when known: a reader that refuses an unknown key must learn the three. An `Observation` built without field names no longer compiles. Added: `fibervisor.Supervision.Calls` returns the call channel fv gives a service under `fv run --calls lines`, when the descriptor `FV_CALLS` names is a pipe the process may write to. `Supervision.Env` and `LinkEnv` leave `FV_CALLS` out of a child's environment, whose descriptor the child does not get. Changed: `service.Config` with no `Stderr` writes its request lines to that channel when there is one, and to standard error otherwise, as before.
- `code.jonnify.com/mx-echo/v7`: Fixed, package `service`: `ReadJSON` no longer shows a client the text of an error it did not write. A body whose read failed was answered with the connection's own error, the addresses of both ends in it, and a value of another type with the name of the Go type. The reason now says in its own words what is wrong with the body, and a failed read answers `the body could not be read`. `HostGuard` also answers 403 to a write that a page of another origin made the browser send, by `http.CrossOriginProtection`: such a page can post plain text to 127.0.0.1 with no preflight, and the Host is then right. A page on another port of this machine counts as another origin; tools, which send neither header, pass. `Config.Run` refuses an empty `Address` with `ExitFailed`: it listened on a free port of every interface.
- `code.jonnify.com/mx-echo/ownerstore/v7`: requires `code.jonnify.com/mx-echo/v7` v7.4.0; no other change.
- `code.jonnify.com/mx-echo/middleware/ratemem/v7`: requires `code.jonnify.com/mx-echo/v7` v7.4.0; no other change.

## MX Echo v7.3.0 — 2026-12-26

One package is added and nothing else changes: `service` holds the start, the stop, the loopback rules and the JSON answers that small services copied from each other.

- `code.jonnify.com/mx-echo/v7`: Added: package `service`, which runs a small service with one call over any `http.Handler` ([example](README.md#run-a-small-service-with-one-call)). `Config.Run` binds the address, names and observes each request, drains before fv's kill, runs and stops `Config.Work`, and returns the exit status (0 drained, 1 failed, 2 forced); `Signals` is the context to give it. `LoopbackPort` and `HostGuard` hold a service to this machine. `HandlerFunc`, `Refusal`, `Refuse`, `Unavailable`, `WriteError`, `WriteJSON`, `ReadJSON` and `ReadEmpty` read and answer JSON, and show a client only the reasons written for it. Nothing else changes, and the root package does not import it.
- `code.jonnify.com/mx-echo/ownerstore/v7`: requires `code.jonnify.com/mx-echo/v7` v7.3.0; no other change.
- `code.jonnify.com/mx-echo/middleware/ratemem/v7`: requires `code.jonnify.com/mx-echo/v7` v7.3.0; no other change.

## MX Echo v7.2.1 — 2026-12-13

One routing fix, found by MX Code's router differential.

- `code.jonnify.com/mx-echo/v7`: Fixed: `DefaultRouter` routes a request whose path a wildcard route matches but whose method it lacks to a route of an ancestor that serves the method, as `net/http` and chi do; up to v7.2.0 the answer was 405. With `GET /w/raw/*` and `POST /w/*`, `POST /w/raw/x` now reaches `POST /w/*` with `*` = `raw/x`. A request that no route serves for its method is still 405. 0 allocations per request.
- `code.jonnify.com/mx-echo/ownerstore/v7`: requires `code.jonnify.com/mx-echo/v7` v7.2.1; no other change.
- `code.jonnify.com/mx-echo/middleware/ratemem/v7`: requires `code.jonnify.com/mx-echo/v7` v7.2.1; no other change.

## MX Echo v7.2.0 — 2026-12-13

The router takes MX Code's path grammar: brace parameters, with a regular expression or without, alone or sharing a segment with literal text. Every v7.1.1 route keeps its behaviour, except that a route path holding `{` now means a parameter.

- `code.jonnify.com/mx-echo/v7`: Added: `DefaultRouter` routes `{name}`, the same as `:name`, and `{name:expr}`, which matches one whole, non-empty path segment against the anchored regular expression `expr`, compiled when the route is added; at a node, literal text wins, then the brace patterns, then `:name`, then `*`, and a failed branch resumes at the next. `pattern.Part` gains `Expr`. A bad brace or expression is an `*AddRouteError`. A route path that holds `{` now means a parameter. Brace parameters and literal text share a path segment, as in `/pkg/{name}_{version}_{arch}.deb` or `/commit/{sha:[a-f0-9]{4,64}}.{ext:diff|patch}`. A parameter that literal text follows ends at the first byte of that text, with no retry, and the last takes the rest of the segment; an unconstrained value may be empty except at the end of the path, a constrained one never. Brace patterns at one node are tried part by part from the left: longer literal text first, a constrained parameter first, then more parts, then the order added. Two parameters with no literal text between them, and a wildcard in the segment of a brace parameter, are an `*AddRouteError`. 0 allocations per request for a compound route.
- `code.jonnify.com/mx-echo/ownerstore/v7`: requires `code.jonnify.com/mx-echo/v7` v7.2.0; no other change.
- `code.jonnify.com/mx-echo/middleware/ratemem/v7`: requires `code.jonnify.com/mx-echo/v7` v7.2.0; no other change.

## MX Echo v7.1.1 — 2026-12-13

Examples and release tooling only: no API or behaviour changes. Each module's examples live beside its package, so `go test` runs them and `go doc` shows them.

- `code.jonnify.com/mx-echo/v7`: Added: runnable examples for `ecd/problem` (`Lookup`, `NewError` and its refusal). Changed: `rows/lockstep.sh` and the release rows gate only the released modules; an example module moves to a release after it is published.
- `code.jonnify.com/mx-echo/ownerstore/v7`: Added: a package example of the store's flow (create, open, insert, update, a stale update that meets `Conflict`, a second owner refused). Requires `code.jonnify.com/mx-echo/v7` v7.1.1.
- `code.jonnify.com/mx-echo/middleware/ratemem/v7`: requires `code.jonnify.com/mx-echo/v7` v7.1.1; no other change.

## MX Echo v7.1.0 — 2026-12-13

One import changes: the in-memory rate-limiter store is a module of its own. `WrapMiddleware` keeps its name and now builds its chain once. Everything else is added and opt-in.

- `code.jonnify.com/mx-echo/v7`: Changed: `echo.WrapMiddleware(m)` calls `m` once per wrapper and shares the handler across requests (up to v7.0.3 it called `m` on every request), so `m`'s state must be safe for concurrent use; middleware must keep the request context when it calls `next`, or `next` answers 500 ([example](README.md#adapt-http-middleware)). Changed, breaking: the in-memory store of `middleware.RateLimiter` moved to `ratemem` (below), and the root no longer requires `golang.org/x/time`; `middleware.RateLimiter` and custom stores are unchanged. Added: package `route` with `Info`, `Routes`, `PathValue` and `PathValues` (the `echo` names stay as aliases); `RouterConfig.ParamsMatchOneSegment`, which makes a parameter that ends a route match one segment, as `{name}` does in `net/http` (off by default); `fibervisor.Supervision.DrainFor(want)`, a graceful timeout within fv's grace (the grace less 500 ms, at least 100 ms, at most a positive `want`); package `ecd/redact` ([ecd/README.md](ecd/README.md)).
- `code.jonnify.com/mx-echo/ownerstore/v7`: requires `code.jonnify.com/mx-echo/v7` v7.1.0; its API and behaviour are v7.0.3's.
- `code.jonnify.com/mx-echo/middleware/ratemem/v7`: the first release, as a module of its own: the in-memory token bucket per identifier for `middleware.RateLimiter`. `middleware.NewRateLimiterMemoryStore(20)` becomes `ratemem.New(20)`; the other names are `NewWithConfig`, `Store`, `Config`, `DefaultConfig` and `Visitor` ([table](README.md#choose-a-rate-limiter-store)). A zero or negative `ExpiresIn` uses the default.
- `example.com/bookmarks`: (`examples/bookmarks`, not published) a read-later service on this release: Echo with problem details, `ownerstore` under Ecd IDs, and a per-client write limit with `ratemem`.

## MX Echo v7.0.3 — 2026-12-12

- `code.jonnify.com/mx-echo/v7`: Changed, breaking: the module path is `code.jonnify.com/mx-echo/v7` (it was `github.com/fiberfx/mx-echo/v7` up to v7.0.2); an importer replaces `github.com/fiberfx/mx-echo/` with `code.jonnify.com/mx-echo/` in its import paths. Every import, row script, test vector and document follows; the path change alters no package's API or behaviour, and the old `github.com/fiberfx/mx-echo` path stays at v7.0.2. Changed: the root module no longer requires `modernc.org/sqlite`, `golang.org/x/sys` or the nine modules that came with them, because `ownerstore` is now a module of its own. Added: the MIT `LICENSE` (Copyright Jonnify) and `NOTICE.txt`, which credits Echo v5 by LabStack; the ECD packages `ecd/problem` (`Details`, `Language`, `RenderConfig`, `Lookup` over the 46-code catalogue, `NewError`, `Error` and `ConfigError`; standard library only) and `ecd/problem/echoadapter` (`ErrorHandlerConfig.ToErrorHandler` renders an error that has a `Problem()` as `application/problem+json` and passes every other error to the fallback unchanged); and `ecd/paths.tsv`, the table of the 32 ECD import paths, with `ecd/README.md`.
- `code.jonnify.com/mx-echo/ownerstore/v7`: the first release at this path, as its own module that requires `code.jonnify.com/mx-echo/v7` v7.0.3. Up to v7.0.2 it was the package `ownerstore` of the root module; its API and behaviour are those of v7.0.2.

## MX Echo v7.0.2 — 2026-11-24

- Added: `rows/mx-echo.rows.sh` row `mutant-old-draw`: a copy whose detached draw is the one before v7.0.1 turns `TestDetachedDrawLastAccepted` red; row `store-name`: the Ecd store contract is named so outside this file, and a planted line turns the scan red.
- Changed: the documentation names the Ecd store contract (`ROADMAP.md`, the `ownerstore` package comment, `ownerstore/testdata/contract/SOURCE.txt`); the entries below keep their wording.
- No package's API or behaviour changes; go.mod and go.sum are v7.0.1's, so the module graph is unchanged.

## MX Echo v7.0.1 — 2026-11-24

- Changed: the vendored conformance vectors of the ECD store contract in `ownerstore/testdata/contract` follow jonnify 6c9a32228: `outcomes.tsv` has 13 cases and 36 steps (it had 34); `retry_after_unknown_same_id` writes on the poisoned handle, which refuses with the first cause (step 2), reads back (step 3), then retries (steps 4 and 5), and the `full-open` fault is named as made through a test hook at commit. `rows.tsv` is unchanged (22 checks, 16 required).
- Changed: the `ownerstore` test harness no longer reads back on its own before a retry; each read-back is a `get` step of the vectors.
- The behaviour of `ownerstore` is unchanged, already as the contract states it at `ecd_stores.contract.md:69`: a poisoned handle refuses writes with the first cause, and a read on the handle first reopens the store.
- Fixed: `reqid`'s detached minting draws its system code as ecd-id v0.8.0 does (one 16-bit draw, r >= 61440 drawn again, code 1024 + r mod 5120): each detached code stays equally likely, and a refusal after 64 draws no longer occurs in practice (before: about once in 53,000). The same random bytes now give a different code than in v7.0.0.

## MX Echo v7.0.0 — 2026-11-23

- Changed, breaking: the module path is `github.com/fiberfx/mx-echo/v7`; an importer replaces `/v6/` with `/v7/` in its import paths.
- Added: package `ownerstore`, the SQLite owner store of a service: one file in WAL mode, keyed by `reqid.EID`, with values of at most `MaxValue` (65,536) bytes. It uses `modernc.org/sqlite` v1.37.0, which is pure Go, so a service still builds with `CGO_ENABLED=0` for linux, darwin and windows. `Create(path, storeID, class)` writes a new store under a temporary name, syncs it and gives it its final name without replacing a store; `Open(path)` never creates, initialises, repairs or migrates, and refuses with `ErrNoStore`, `ErrHeld` (a second owner, in this process or another), `ErrSettings` (the settings read back differ from the store's durability class, D1 `synchronous=NORMAL` or D2 `synchronous=FULL` with fullfsync) or `ErrSchema`.
- Added: `Insert`, `Update`, `Get`, `Scan` (pages of 1 to 1,000, one snapshot each), `Feed` (the changefeed, read from a `Cursor` of store, lineage and seq), `Health`, `Identity`, `Report` and `Close`. A write answers one of four outcomes, carried by `Result.Outcome` and, for every outcome but `Committed`, by an error that matches `ErrConflict`, `ErrRefused` or `ErrUnknown` and its cause (`ErrTooLarge`, `ErrBusy`, `ErrPoisoned`, the driver's error). After an unknown outcome the handle is poisoned: writes answer refused with the first cause, and the next read reopens the store before it reads. Once COMMIT has begun, a call's context no longer bounds it. `SQLITE_FULL` is refused only when the transaction rolled back, and unknown otherwise. `Report` gives `_store.seq`, the length of the log at open, the unacknowledged tail the log held after its last committed frame and the reopen count.
- Added: the ECD store contract's conformance vectors (version 1, status proposed) in `ownerstore/testdata/contract`, and `rows/ownerstore.rows.sh`, which runs them with the class, open, feed and recovery rows, the cross-compile of five targets and 11 planted faults.
- Removed, breaking: package `mxdb`, the Go client of `mxdbd`, which is no longer maintained in this module. Nothing else in the module imported it.

## MX Echo v6.10.0 — 2026-11-23

- Added: `reqid.ReadCorrelation(baggage, header)` returns a `CorrelationRead`: the COR, the carrier that gave it (`CorrelationSource`: `CorrelationFromNone`, `CorrelationFromBaggage`, `CorrelationFromHeader`) and, for each carrier, why it gave or did not give one (`CorrelationReason`: `ReasonOK`, `ReasonAbsent`, `ReasonEscape`, `ReasonCorKind`, `ReasonCorSystem`, or the name of the strict-parse `Refusal`: length, separator, alphabet, pad, reserved, system-reserved, kind). It allocates nothing. A decoded Baggage value of the wrong length is `length`, and a malformed percent escape is `escape`.
- Changed: `CorrelationOf` is `ReadCorrelation(...).Correlation`, so there is one implementation of the rule; its result is unchanged.
- Added: the vector table of the COR ingress rule, `reqid/testdata/correlation/correlation_of.tsv` (47 rows), is canonical in this module, and `TestCorrelationVectors` holds `ReadCorrelation` and `CorrelationOf` to it.

## MX Echo v6.9.2 — 2026-11-23

- Fixed: earlier versions accepted a COR of any registered system, which the registry does not allow. `reqid.Correlation` is an eid of kind `cor` from a detached-class system, or from a registered system that has a live `cor` row in the ecd-id registry, which today is `mxe` alone. `ParseCorrelation`, `NewCorrelation`, `UnmarshalText`, `CorrelationOf` (Baggage, header, environment and `_meta` alike) and `Minter.Correlation` apply that one rule and refuse a COR of any other registered system, `ecd` and the retired `brd` among them; a minter on such a system returns the zero Correlation.
- The accepted set is fixed in `reqid`, derived from the registry at ecd-id 1fcc0f1 (go/v0.6.1): a system not retired, with a `cor` row not retired. The two registry files are vendored in `reqid/testdata/eid`, and a test fails unless the set derived from them equals the compiled one.

## MX Echo v6.9.1 — 2026-11-23

- `mxdb`: a status 4 reply is a `ProtocolError`, and a rejected update carries the code byte of the rejection (`Rejected`). An update is retried on a fresh connection only when writing the request fails, for a pooled connection the server has reset; once the whole frame is written, a failure is an unknown outcome (`ErrOutcomeUnknown`) and is not retried. `ScanAll` restarts when the commit it reads is gone (`NoSuchCommit`).

## MX Echo v6.9.0 — 2026-11-22

- Changed, breaking: `reqid` ids are Ecd IDs (eids) and nothing else; the branded-id contract of v6.7.0 is removed, with no compatibility path. An eid is 16 bytes of system, kind, time, writer and count, written as 28 lowercase characters such as `mxe_cor_23obzcbapvupu2272222`; its layout and strict parse are those of `spec/id.md` of the ecd-id repository. `EncodeBranded`, `DecodeBranded`, `BrandedUnixMilli`, `NodeFrom`, `Minter.Next` and `NewMinter(node, clock)` are gone.
- Added `reqid.EID` with `ParseEID`, `EIDFromBytes` and `EIDFromParts`, which refuse with a named `Refusal` (`length`, `separator`, `alphabet`, `pad`, `reserved`, `system-reserved`, `kind`, `range`); `Code` and `ParseCode` for a system code or a kind; `Lease`, `NewLease` and `ParseLease` for the lease text of `EID_LEASE` (`LeaseEnv`), with `lease-syntax`, `lease-system`, `lease-writer` and `lease-window`.
- `reqid.NewMinter(lease, clock, pids)` returns a `Minter` that mints on a lease with an injected `Clock` and `PidSource`: the time never goes back, a burst borrows the next millisecond, no id is stamped outside the lease (`lease-ended`), a minter made under another process id refuses (`fork`), and `Switch` takes a fresh lease. `reqid.NewDetached(random, clock, pids)` mints with no lease, on a detached system code and a random writer, and draws a new writer at half its 24-hour window. A failed random source is `random`: there is no fallback. `reqid` still imports only `context` and `sync/atomic`.
- `reqid.Correlation` is an eid of kind `cor`, from any system, a detached one included. `ParseCorrelation` and `UnmarshalText` accept that text only, `NewCorrelation` takes an `EID`, `Correlation.EID` returns it, and `Minter.Correlation` mints one. The four carrier names, `CorrelationOf` and its Baggage and header rule are unchanged. The text is 28 bytes, not 14.
- Conformance: the vectors of ecd-id at 8518ea7 (`reqid/testdata/eid`) are read both ways, and every invalid row is refused with its reason.
- Added package `mxdb`, the Go client of `mxdbd`, the mxdb sidecar (protocol version 1), using the standard library only. `New(Config)` returns a `Client` with `Update`, `Snapshot`, `Get`, `Scan`, `ScanAll`, `Health` and `Close`. An update declares its databases, preconditions and operations, and returns a `Result` whose outcome is ok, aborted, rejected or unknown, with errors matched by `errors.Is` against `ErrAborted`, `ErrRejected`, `ErrOutcomeUnknown` and `ErrNotSent`: after an unknown outcome the caller reads back before retrying. Nothing in the existing packages imports it.

## MX Echo v6.8.0 — 2026-11-21

- README rewritten; its Go examples are compiled by the test suite (`readme_example_test.go`).
- Added `server.StopReport.ExitCode(err)`, the exit status of a server's `main`: 0 after a requested, drained stop; 2 after a requested, forced one; 1 otherwise (a failed start, a Serve that ended on its own, or the zero report `Start` leaves when `OnStop` is unset). It exits nothing. `examples/reference` uses it, with the same three statuses as before.
- Added `reqid.(*Correlation).UnmarshalText`, so `encoding/json`, `flag.TextVar` and `log/slog` read back the text `MarshalText` writes. Empty text reads as the zero `Correlation`; other text that is not a COR leaves the value unchanged and returns an error.
- Added four opt-in methods on `fibervisor.Supervision`. `RequestNode(id)` returns the node id fv would derive for a request under the attempt: derived, not recorded, so `fv show` refuses it. `Transport(next)` sends each outgoing request whose context names a request with a `traceparent` naming that node. `Env(base)` gives a child process the environment under which `fv run` records it as a child of the attempt, and `LinkEnv(base, id)` one under which fv records a new root in the same trace, linked to the request. Each returns a new value and changes nothing it is given. A nil base is `os.Environ()`, as with `os/exec`, so a variable already in this process's environment, `FV_CRASH` among them, reaches the child through a nil base; that matters only to fv's crash-point test build and is a known limit.
- Added `fibervisor.Supervision.Grace`, the stop grace fv gives the attempt from `FV_GRACE_MS`. `"0"` is a known grace (fv kills right after the stop signal); a value a `time.Duration` cannot hold, or any other text, reads as unknown. fv does not set the variable until its train 2b, so until then `Grace` reports false: the grace is unknown, not zero.
- Not run under a real fv: `Env`, `LinkEnv`, `Transport` and a forced stop's exit status. The stand's fv row checks the reference service's run, `fv show` of the attempt node from a log line, its refusal of a request's id, and a drained stop with exit 0. Nothing is called unless a service calls it: with none of these used, the request path and every default are those of v6.7.1.

## MX Echo v6.7.1 — 2026-11-21

- Behaviour restored: `fibervisor.LinesOf` again writes `trace` and `attempt_node` only when both values have fv's shapes, and otherwise exactly what `Lines` writes, as in v6.6.0. v6.7.0 wrote `none` for a hand-built `Supervision` such as `Supervision{Path: "local"}`; that change is undone, so the defaults stay bit for bit those of v6.6.0.
- `reqid.CorrelationOf` percent-decodes the Baggage value, as W3C Baggage allows, so `bcs.correlation.id=%43OR…` names the same COR as its plain spelling. A malformed escape, or a value that does not decode to 14 bytes, is refused as before. It still allocates nothing.
- Documentation: the zero `reqid.Minter` is not usable (use `NewMinter`).
- Internal: a legacy MCP `initialize` is refused unless a legacy revision is served, and a narrow of served revisions with no known entry serves none; the JSON-RPC id's equality and the response kind are documented as they behave. No public MCP API yet, and no new require.
- No API change: every exported identifier of v6.7.0 is present with the same type, and nothing was added or moved.

## MX Echo v6.7.0 — 2026-11-21

- `reqid` gains the branded-id contract and the COR value, a correlation id that can cross processes. `EncodeBranded`, `DecodeBranded` (with a named class for each refusal), `BrandedUnixMilli` and `NodeFrom` read and write branded ids; `NewMinter` returns a `Minter` whose clock the caller injects, and `Minter.Correlation` mints a `Correlation`. `ParseCorrelation`, `NewCorrelation` and `CorrelationOf` (from W3C Baggage or the `X-Correlation-ID` header) read one, and four constants name its carriers. `reqid` still imports only the standard library and reads no clock. Not yet checked: that `msh id parse` decodes a minted COR to the same time, node and sequence.
- `fibervisor.LinesOf` now writes `trace` and `attempt_node` for every `Supervision` but the zero one, as `none` when a hand-built value is not in fv's shape, never as an empty string. For the zero `Supervision`, which `Read` returns when fv does not hold the process, it still writes exactly what `Lines` writes. Tests now hold that the package calls no `os.Exit`, `signal.Notify`, `signal.NotifyContext` or `log.Fatal*`, and that a `LinesOf` line allocates no more than a `Lines` line.
- Two internal packages prepare an MCP endpoint: JSON-RPC 2.0 framing, and MCP's protocol decisions as pure functions. There is no public MCP API yet: no public package uses them, and the root package and the middleware are unchanged. They add no require, by the Operator's "No new require for mcp": `go.mod` and `go.sum` are the same as in v6.5.0.

## MX Echo v6.6.2 — 2026-11-21

- The reflection engine of request binding moved from the root package into an internal package, where it is tested on its own. `Binder`, `DefaultBinder`, the `Bind*` functions and methods, and every error text are unchanged: the engine's error texts, a golden test through `ServeHTTP` and an allocation guard, all measured on v6.5.0 before the move, hold.
- No API change: every exported identifier of v6.6.1 is present with the same type, and nothing was added or moved.

## MX Echo v6.6.1 — 2026-11-21

- The bodies of the client IP and scheme extractors moved from the root package into an internal package, where they are tested on their own. `ExtractIPDirect`, `ExtractIPFromRealIPHeader`, `ExtractIPFromXFFHeader`, `LegacyIPExtractor`, `ExtractSchemeDirect`, `ExtractSchemeFromHeaders`, `LegacySchemeExtractor`, the `Trust*` options and their types are unchanged and behave as before: a golden test through `ServeHTTP` and an allocation guard, both measured on v6.5.0 before the move, hold.
- No API change: every exported identifier of v6.6.0 is present with the same type, and nothing was added or moved.

## MX Echo v6.6.0 — 2026-11-21

- Added `fibervisor.Read`, which returns the attempt fv runs the service in as a `Supervision`: the trace, the attempt's path and `AttemptNode`, fv's node id of the attempt, the value `fv show` and `fv stop` accept. It applies `Attempt`'s test once, and `Attempt` is unchanged.
- Added `fibervisor.LinesOf`, the sink `Lines` returns with `trace` and `attempt_node` added to each line, so that `fv show` can be run from any line. For a process fv does not hold it writes exactly what `Lines` writes.
- Added `fibervisor.StopSignals`, the signals fv stops a leaf with: SIGTERM and an interrupt. A service hands them to `signal.NotifyContext`; the package installs no handler and exits nothing.
- `examples/reference` reads the supervision once, writes its lines with `LinesOf` and stops on `StopSignals`. Its exit statuses are unchanged.
- `TestRootImports` now reads every package of the module that the root imports, directly or through another, so code moved into an internal package is held to the same rule: no import of `fibervisor` or `observe/stdhttp`, and no read of fv's environment. The root package and the middleware are unchanged.
- Checked under a real fv, built from jonnify 9328679 by the stand's G-FV row: `fv run` starts the reference service; `fv show` given the `attempt_node` of one of its lines exits 0 and names the service's pid, and that node is the attempt in fv's tree; `fv show` refuses a request's id, since a request is not an fv node; after `fv stop` the service drains, exits 0 and leaves no process of its group.

## MX Echo v6.5.0 — 2026-11-21

- Added `fibervisor`, the opt-in join with the fv supervisor. `fibervisor.Attempt` returns the attempt path fv gave the process when `TRACEPARENT`, `FV_PATH` and `FV_TRACE` describe one fv attempt, and `none` otherwise; a service calls it once at start and hands the value to its observer. `fibervisor.Build` returns the main module's identity from the binary's build information. `fibervisor.Lines` is a sink that writes each observation as one JSON line. The package writes no fv record and reaches fv over nothing, and the root package does not import it.
- Added `observe/stdhttp`. `stdhttp.Wrap` names and observes the requests of any `http.Handler`: the pattern is the standard mux's, and the name is in the request's context (`reqid.FromContext`). `reqid` gains `NewContext` and `FromContext`.
- Added `examples/reference`, a service on `http.ServeMux` with no Echo type that composes `server`, `observe/stdhttp`, `fibervisor` and `outcome`: one JSON line per request on standard error, exit 0 after a drained stop, 2 after a forced one and 1 when it could not serve.
- Added `mx.yml`, the MX project manifest: the contributor checks (`make check` as the workflow `check`) and the reference service (build, serve, probe) as MX jobs that today's `mx run --plan` reads. The Go jobs run under mx once job environment inheritance (mx-exec A4.3) lands.
- The root package and the middleware are unchanged in this release. The join is checked against the environment fv's code writes, not under a running fv.

## MX Echo v6.4.0 — 2026-11-21

- A server can say how it stopped. `server.StartConfig` and `echo.StartConfig` gain `OnStop`, called once after the listener closed and the stop ended, before `Start` returns. Its `server.StopReport` says whether the stop was requested, whether the grace expired first (`Forced`) and how many owned functions were still running (`Abandoned`). Setting `OnStop` also makes `Start` close the remaining connections when the grace expires. With `OnStop` unset, `Start` behaves as in v6.1.0 and still returns nil after a stop.
- Added `server.Owner` for work that outlives a request. `Owner.Go` runs a function under a context that ends when the stop begins, and the server waits for the owner's functions within `GracefulTimeout`. A hijacked connection is neither waited for nor closed by the stop: give its work to an owner.
- Added `Echo.Freeze`. After it, `AddRoute` returns `ErrRoutesFrozen`, and `Add`, `Pre`, `Use` and a group's `Use` panic with it, so the route table and the middleware chains cannot change while serving. `Freeze` returns an error and freezes nothing for a router made by `NewConcurrentRouter`. Routes added through `Router()` directly are not held. Without `Freeze` nothing changes.
- The decisions of the redirect, compression, trailing-slash, static, CORS and CSRF middleware are pure functions kept once, in an internal package, and the root's static file handler uses the same code. No response changes. This release adds no public package for them.

## MX Echo v6.3.0 — 2026-11-21

- Added `Config.Observer`. With a sink set, every request is named before the first middleware and the sink receives one `observe.Observation` after the error handler ran: the name, an incoming `traceparent` kept as a link, the method, where routing ended, the registered pattern, the matched route's name, how the request ended and the status as written. `Context.RequestID` returns the name. With no sink the request path is the one of v6.1.0, and a routed request allocates nothing more.
- Added `reqid`, a request's name as a 10-byte value ordered by time, with a strict parser of `traceparent`, and `observe`, the observation, its JSON form and the sink interface. Both are pure. An observation is the service's own report and is written where the service chooses.
- With an observer set, `middleware.RequestID` and the request logger's `LogRequestID` use the request's name and ignore an incoming `X-Request-Id`, and a route registered with an empty name takes the name `Routes` already reports for it, `METHOD:PATH`, so `Context.RouteInfo().Name` is no longer empty for it. Without an observer all three behave as before.
- Limits of the observation. A refusal by a `Use`, group or route middleware on a matched route is reported as that route's. A panic recovered by `middleware.Recover` is a `worker-failure` with `Panicked` false. An `OPTIONS` request the router answers itself is `method-not-allowed` with its 204. A hijacked connection reports the status the response last held. A route added through `Router()` directly is reported by the name it has.

## MX Echo v6.2.0 — 2026-11-21

- Added `bind` for standalone typed value conversion and `server` for the lifecycle of an `http.Handler`. Both packages use the Go standard library.
- The root conversion functions and `echo.StartConfig` remain available. The root `TimeOpts` and `TimeLayout` aliases work with either parser. Programs inspecting their defining package through reflection now see `github.com/fiberfx/mx-echo/v6/bind`.
- Added `route/pattern`, which reads a route pattern into its static, parameter and wildcard parts without a router, and `outcome`, which classifies how a request ended and gives the status of an error response as a value. Both are pure: they import only the Go standard library and read no clock, environment or network.
- The two built-in error handlers and `RouteInfo.Reverse` use these packages. Their statuses, headers, bodies and reversed URLs are the same as in v6.1.0.

## MX Echo v6.1.0 — 2026-11-21

- The module moves to `github.com/fiberfx/mx-echo/v6`. Update imports of the framework, middleware and test helpers together. The Go package name remains `echo`.
- The startup banner identifies MX Echo and links to the renamed repository.

## MX Echo v6.0.0 — 2026-11-21

- The module path is `github.com/fiberfx/echo/v6`. The core framework, middleware and test helpers require Go 1.27.4. Update all three imports together when moving from LabStack v5.4.6.
- Grouped routes combine group and route middleware in one allocation. Forwarded scheme parsing uses `strings.CutLast`. The RFC 9457 handler uses `errors.AsType` to recognize concrete error types.
- The standard Go commands run from the module root. See the [workspace guide](README.md#open-the-workspace) to test a local application against v6.
