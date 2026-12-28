// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// Package mcp serves an MCP endpoint, the one address through which a model's client finds a server's tools and calls
// them, as an http.Handler.
//
// The endpoint speaks Streamable HTTP without sessions: every message is a POST, and every answer is one JSON object.
// It serves revision 2026-07-28, where each request says its revision and its client's capabilities, and the earlier
// revisions 2025-11-25 and 2025-06-18, which begin with initialize. The application gives a table of tools and, where
// callers must sign in, a function that knows them by their token; the endpoint does the rest:
//
//   - A request from a web page of another origin is refused, and so is one that reached this machine under a name
//     that is not its own, which is how a page would reach a server on localhost.
//   - The headers of a request must say what its body says, as the revision demands.
//   - A caller without a token, or without the scope a tool needs, is told in WWW-Authenticate what to ask for.
//   - The arguments of a call are checked against the tool's schema before the tool runs.
//   - The model reads the errors written for it with Errorf. The text of any other error goes to Config.Observe.
//
// It does not stream: there are no progress messages, no change notifications and no requests from the server to the
// client. The client's leaving ends the context of its call.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"code.jonnify.com/mx-echo/v7/internal/jsonrpc"
	"code.jonnify.com/mx-echo/v7/internal/mcprule"
)

// Config describes an endpoint. Name, Version and one tool are enough for a server that anyone may call.
type Config struct {
	// Name and Version identify the server to its clients. Title is the name to show a person, if it differs.
	Name, Title, Version string
	// Instructions tell the model how to use the server as a whole. They may be empty.
	Instructions string
	// Tools are listed in this order.
	Tools []Tool

	// Origins are the origins whose pages may call the endpoint, each as a browser writes it: scheme, host and port,
	// such as "https://app.example.com". A request that carries another origin is 403. Clients that are not a page
	// send no origin and pass, and so does a page this server itself shows on localhost. There is no wildcard. A
	// browser asks for more before it lets a page of another origin call: put a CORS middleware in front that names
	// the same origins. This endpoint does not answer a preflight.
	Origins []string
	// Hosts are the names, without a port, that a request may carry in Host when it arrives on a loopback address,
	// besides localhost and the hosts of Origins. A server behind a proxy on the same machine needs its public name
	// here. On any other address every Host passes.
	Hosts []string
	// Auth says who may call. The zero Auth lets everyone.
	Auth Auth

	// Versions narrows the revisions the endpoint serves. When empty they are 2026-07-28, 2025-11-25 and 2025-06-18.
	// 2025-03-26 is served only when named here: a client of that revision does not say which one it speaks, so every
	// request without an MCP-Protocol-Version header is then taken for one of it. Its batches are refused.
	Versions []string
	// AllowMissingMetadata accepts a request of revision 2026-07-28 that leaves out a header or a _meta field the
	// revision requires. Some clients do. A value that is there and disagrees with the body is refused all the same.
	// Observation.Missing says what was left out.
	AllowMissingMetadata bool

	// Cache says how long a client may keep the list of tools and what the server says of itself.
	Cache Cache
	// Modern is what the endpoint offers, besides its tools, to clients of revision 2026-07-28.
	Modern Modern

	// MaxBody is the size of the largest request in bytes, 1 MiB when it is 0.
	MaxBody int64
	// Observe is called at the end of each request, to log and to count. The client may wait for it, so it should be
	// quick. It is the only place that learns of every error the client was not told; without Observe, slog gets those
	// of which the client read no more than "internal error", unless the client had left. A panic in a tool is left to
	// the server, and that request is not observed.
	Observe func(ctx context.Context, o Observation)
}

// Cache is a hint to the client in revision 2026-07-28: how long it may keep an answer, and for whom. The zero Cache
// asks it to come back each time.
type Cache struct {
	For time.Duration
	// Public says that the answer is the same for every caller, so that one shared cache may serve it to all of them,
	// also to those that did not sign in.
	Public bool
}

// Modern is what clients of revision 2026-07-28 are offered besides tools: the methods of resources, prompts or an
// extension. Clients of earlier revisions learn nothing of it.
type Modern struct {
	// Instructions replace Config.Instructions, for a server whose instructions name such a method.
	Instructions string
	// Capabilities announce the methods, such as {"resources": {}}. The endpoint announces the tools itself.
	Capabilities map[string]any
	Methods      []Method
}

// Method is one further method.
type Method struct {
	Name string
	// Scopes are those a caller needs, all of them.
	Scopes []string
	// Cache is set for a method whose answer a client may keep. The lists and resources/read always carry one. An
	// answer that holds its own "ttlMs" or "cacheScope" keeps it.
	Cache *Cache
	// Run answers with the fields of the result, to which the endpoint adds those that every result has; a "_meta" of
	// its own must be a map[string]any. An error made by Errorf says that the parameters are wrong, in 256 bytes at
	// most; any other is an internal error.
	Run func(ctx context.Context, params json.RawMessage) (map[string]any, error)
}

// Observation is what Config.Observe learns of one request. Method, Version and Reason may hold what the client sent,
// clipped: quote them in a log. The endpoint puts no token in it, and of the arguments only what an error names.
type Observation struct {
	Method  string   // the method, empty for a request refused before it was read
	Tool    string   // the tool that was called, when the endpoint has it
	Version string   // the revision the request was served in, or the one a refused request asked for
	Status  int      // the HTTP status
	Code    int      // the JSON-RPC error code, 0 for a result
	Failed  bool     // the tool ran or refused its arguments, and its result is an error
	Reason  string   // the text of the error, as the client reads it
	Err     error    // the whole error, when the client was told less than it says
	Missing []string // what AllowMissingMetadata let the request leave out
	Took    time.Duration
}

// Endpoint is the handler of an MCP endpoint. It answers at whatever path it is served.
type Endpoint struct {
	config     Config
	served     []string // the revisions, newest first
	origins    []string // in lower case
	hosts      []string
	tools      map[string]*tool
	methods    map[string]Method
	listing    json.RawMessage // the result of tools/list for the earlier revisions
	modernList json.RawMessage // and for 2026-07-28
	discovery  json.RawMessage // the result of server/discover
}

const (
	versionHeader    = "MCP-Protocol-Version"
	methodHeader     = "Mcp-Method"
	nameHeader       = "Mcp-Name"
	metaVersion      = "io.modelcontextprotocol/protocolVersion"
	metaCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServer       = "io.modelcontextprotocol/serverInfo"

	defaultMaxBody = 1 << 20
	maxEcho        = 256 // the longest text of an error, some of which repeats what the client sent

	internalError = "internal error" // all that a client reads of an error that is not for it
)

// ownMethods are answered by the endpoint and cannot be a Method. cacheable are the others whose results always say
// how long they may be kept.
var (
	ownMethods = []string{"initialize", "ping", "server/discover", "tools/list", "tools/call"}
	cacheable  = []string{"prompts/list", "resources/list", "resources/templates/list", "resources/read"}
)

// New returns the endpoint that c describes, or says what is wrong with c.
func New(c Config) (*Endpoint, error) {
	e, err := build(c)
	if err != nil {
		return nil, fmt.Errorf("mcp: %w", err)
	}
	return e, nil
}

func build(c Config) (*Endpoint, error) {
	c.Auth.Scopes = slices.Clone(c.Auth.Scopes)
	e := &Endpoint{config: c, served: mcprule.Served(c.Versions), tools: map[string]*tool{}, methods: map[string]Method{}}
	switch {
	case c.Name == "" || c.Version == "":
		return nil, errors.New("Config needs a Name and a Version")
	case len(c.Tools) == 0 && len(c.Modern.Methods) == 0:
		return nil, errors.New("Config has no tool")
	case c.MaxBody < 0:
		return nil, errors.New("MaxBody is negative")
	}
	if e.config.MaxBody == 0 {
		e.config.MaxBody = defaultMaxBody
	}
	for _, v := range c.Versions {
		if !slices.Contains(e.served, v) {
			return nil, fmt.Errorf("revision %q is not one the endpoint can serve", v)
		}
	}
	if err := c.Auth.check(); err != nil {
		return nil, err
	}
	if err := e.addresses(); err != nil {
		return nil, err
	}
	for _, m := range c.Modern.Methods {
		if err := e.addMethod(m); err != nil {
			return nil, err
		}
	}
	return e, e.describe()
}

// addresses reads Origins and Hosts.
func (e *Endpoint) addresses() error {
	for _, origin := range e.config.Origins {
		u, err := url.Parse(origin)
		if err != nil || u.Scheme == "" || u.Host == "" || u.Scheme+"://"+u.Host != origin || strings.Contains(u.Host, "*") {
			return fmt.Errorf("origin %q is not a scheme, a host and a port, as in https://app.example.com", origin)
		}
		// A browser leaves out the port that the scheme implies.
		host := strings.ToLower(u.Host)
		switch u.Scheme {
		case "https":
			host = strings.TrimSuffix(host, ":443")
		case "http":
			host = strings.TrimSuffix(host, ":80")
		}
		e.origins = append(e.origins, strings.ToLower(u.Scheme)+"://"+host)
		e.hosts = append(e.hosts, u.Hostname())
	}
	for _, host := range e.config.Hosts {
		if host == "" || strings.ContainsAny(host, "/*") || strings.Count(host, ":") == 1 {
			return fmt.Errorf("host %q is not a name without a scheme and a port", host)
		}
		e.hosts = append(e.hosts, strings.Trim(host, "[]"))
	}
	return nil
}

func (e *Endpoint) addMethod(m Method) error {
	switch _, twice := e.methods[m.Name]; {
	case m.Name == "" || m.Run == nil:
		return fmt.Errorf("method %q needs a Name and a Run", m.Name)
	case slices.Contains(ownMethods, m.Name):
		return fmt.Errorf("method %s is the endpoint's own", m.Name)
	case twice:
		return fmt.Errorf("method %s is there twice", m.Name)
	}
	if err := e.config.Auth.scoped("method "+m.Name, m.Scopes); err != nil {
		return err
	}
	m.Scopes = slices.Clone(m.Scopes)
	if m.Cache != nil {
		cache := *m.Cache
		m.Cache = &cache
	} else if slices.Contains(cacheable, m.Name) {
		m.Cache = &Cache{}
	}
	e.methods[m.Name] = m
	return nil
}

// describe reads the tools and writes the answers that are the same for every request.
func (e *Endpoint) describe() error {
	earlier, modern := make([]map[string]any, 0), make([]map[string]any, 0)
	for _, t := range e.config.Tools {
		compiled, err := compile(t)
		if err != nil {
			return err
		}
		if _, twice := e.tools[t.Name]; twice {
			return fmt.Errorf("tool %s is there twice", t.Name)
		}
		if err := e.config.Auth.scoped("tool "+t.Name, t.Scopes); err != nil {
			return err
		}
		e.tools[t.Name] = compiled
		earlier, modern = append(earlier, compiled.listing(false)), append(modern, compiled.listing(true))
	}
	capabilities := maps.Clone(e.config.Modern.Capabilities)
	if _, taken := capabilities["tools"]; taken {
		return errors.New("Modern.Capabilities may not hold tools: the endpoint announces them")
	}
	if capabilities == nil {
		capabilities = map[string]any{}
	}
	maps.Copy(capabilities, e.capabilities())
	about := map[string]any{"supportedVersions": e.served, "capabilities": capabilities}
	if text := e.config.Modern.Instructions; text != "" {
		about["instructions"] = text
	} else if e.config.Instructions != "" {
		about["instructions"] = e.config.Instructions
	}
	for _, answer := range []struct {
		to     *json.RawMessage
		fields map[string]any
	}{
		{&e.listing, map[string]any{"tools": earlier}},
		{&e.modernList, e.complete(map[string]any{"tools": modern}, &e.config.Cache)},
		{&e.discovery, e.complete(about, &e.config.Cache)},
	} {
		b, err := json.Marshal(answer.fields)
		if err != nil {
			return err
		}
		*answer.to = b
	}
	return nil
}

func (e *Endpoint) capabilities() map[string]any {
	if len(e.tools) == 0 {
		return map[string]any{}
	}
	return map[string]any{"tools": map[string]any{"listChanged": false}}
}

func (e *Endpoint) info() map[string]any {
	info := map[string]any{"name": e.config.Name, "version": e.config.Version}
	if e.config.Title != "" {
		info["title"] = e.config.Title
	}
	return info
}

// complete returns the fields of a result with those that revision 2026-07-28 asks of every one, as far as they are
// not there. It does not write into fields, which may be the application's own.
func (e *Endpoint) complete(fields map[string]any, cache *Cache) map[string]any {
	result := make(map[string]any, len(fields)+4)
	maps.Copy(result, fields)
	add := func(name string, value any) {
		if _, ok := result[name]; !ok {
			result[name] = value
		}
	}
	add("resultType", "complete")
	meta := map[string]any{}
	if own, ok := result["_meta"].(map[string]any); ok {
		maps.Copy(meta, own)
	}
	meta[metaServer] = e.info()
	result["_meta"] = meta
	if cache != nil && result["resultType"] == "complete" {
		add("ttlMs", max(cache.For.Milliseconds(), 0))
		scope := "private"
		if cache.Public {
			scope = "public"
		}
		add("cacheScope", scope)
	}
	return result
}

// reply is an answer before it is written: a result, an error, or neither.
type reply struct {
	status    int
	id        jsonrpc.ID
	result    any
	err       *jsonrpc.Error
	challenge string // WWW-Authenticate
}

func refuse(status int, id jsonrpc.ID, code int, reason string) reply {
	return reply{status: status, id: id, err: &jsonrpc.Error{Code: code, Message: clip(reason, maxEcho)}}
}

// clip cuts text that may repeat what the client sent.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// ServeHTTP answers one message.
func (e *Endpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	began := time.Now()
	o := Observation{}
	ctx, answer := e.answer(w, r, &o)
	body, err := answer.encode()
	if err != nil {
		o.Err = err
		answer = refuse(http.StatusInternalServerError, answer.id, jsonrpc.InternalError, internalError)
		body, _ = answer.encode() // a code and a text always encode
	}
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	if answer.status == http.StatusMethodNotAllowed {
		h.Set("Allow", http.MethodPost)
	}
	if answer.challenge != "" {
		h.Set("WWW-Authenticate", answer.challenge)
	}
	if body != nil {
		h.Set("Content-Type", "application/json")
	}
	w.WriteHeader(answer.status)
	if body != nil {
		_, _ = w.Write(append(body, '\n')) // an answer the client did not take is not an error
	}

	o.Status = answer.status
	if answer.err != nil {
		o.Code, o.Reason = answer.err.Code, answer.err.Message
	}
	o.Took = time.Since(began)
	switch {
	case e.config.Observe != nil:
		e.config.Observe(ctx, o)
	case o.Err != nil && o.Reason == internalError && (r.Context().Err() == nil || !errors.Is(o.Err, context.Canceled)):
		slog.ErrorContext(ctx, "mcp: internal error", "method", o.Method, "tool", o.Tool, "error", o.Err)
	}
}

func (a reply) encode() ([]byte, error) {
	switch {
	case a.err != nil && a.id.IsZero():
		return jsonrpc.EncodeErrorNoID(a.err)
	case a.err != nil:
		return jsonrpc.EncodeError(a.id, a.err)
	case a.result != nil:
		return jsonrpc.EncodeResult(a.id, a.result)
	}
	return nil, nil
}

// answer decides the answer to one HTTP request. It writes what it learns of the request to o, and returns the
// context that Auth.Check gave.
func (e *Endpoint) answer(w http.ResponseWriter, r *http.Request, o *Observation) (context.Context, reply) {
	ctx, none := r.Context(), jsonrpc.ID{}
	if !mcprule.HostAllowed(loopback(r), r.Host, e.hosts) {
		return ctx, refuse(http.StatusForbidden, none, jsonrpc.InvalidRequest, "this Host is not allowed")
	}
	for _, origin := range r.Header.Values("Origin") {
		origin = strings.ToLower(origin)
		if !mcprule.OriginAllowed(origin, e.origins) && origin != ownOrigin(r) {
			return ctx, refuse(http.StatusForbidden, none, jsonrpc.InvalidRequest, "this Origin is not allowed")
		}
	}
	if r.Method != http.MethodPost {
		return ctx, refuse(http.StatusMethodNotAllowed, none, jsonrpc.InvalidRequest, "use POST: this endpoint has no stream and no sessions")
	}
	if kind, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); !strings.EqualFold(strings.TrimSpace(kind), "application/json") {
		return ctx, refuse(http.StatusUnsupportedMediaType, none, jsonrpc.InvalidRequest, "the Content-Type must be application/json")
	}
	ctx, grant, denied := e.config.Auth.admit(r, o)
	if denied != nil {
		return ctx, *denied
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, e.config.MaxBody))
	if err != nil {
		if _, large := errors.AsType[*http.MaxBytesError](err); large {
			return ctx, refuse(http.StatusRequestEntityTooLarge, none, jsonrpc.InvalidRequest, fmt.Sprintf("the request is larger than %d bytes", e.config.MaxBody))
		}
		o.Err = err
		return ctx, refuse(http.StatusBadRequest, none, jsonrpc.InvalidRequest, "the request could not be read")
	}
	m, malformed := jsonrpc.Decode(body)
	o.Method = clip(m.Method, maxEcho)
	switch {
	case malformed != nil:
		return ctx, refuse(http.StatusBadRequest, m.ID, malformed.Code, malformed.Message)
	case m.Kind == jsonrpc.Response:
		return ctx, refuse(http.StatusBadRequest, none, jsonrpc.InvalidRequest, "this endpoint sends no requests, so it takes no responses")
	}
	q := request{Message: m, params: members(m.Params)}
	if refusal := e.classify(r, &q, o); refusal != nil {
		return ctx, reply{status: http.StatusBadRequest, id: m.ID, err: refusal}
	}
	o.Version = q.version
	if m.Kind == jsonrpc.Notification {
		return ctx, reply{status: http.StatusAccepted}
	}
	return ctx, e.dispatch(ctx, grant, q, o)
}

// loopback reports whether r arrived on an address of this machine only.
func loopback(r *http.Request) bool {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return false
	}
	tcp, ok := addr.(*net.TCPAddr)
	return ok && tcp.IP.IsLoopback()
}

// ownOrigin is the origin of the pages that this server shows under a name of this machine, "" for a request that came
// under any other name. Such a name cannot be rebound to the server by a page from elsewhere, as others can.
func ownOrigin(r *http.Request) string {
	if !loopback(r) || !mcprule.HostAllowed(true, r.Host, nil) {
		return ""
	}
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	return scheme + strings.ToLower(r.Host)
}

// request is a message with what classify found out about it.
type request struct {
	jsonrpc.Message
	params  map[string]json.RawMessage
	modern  bool
	version string
}

// members are the members of a JSON object, nil when raw is anything else.
func members(raw json.RawMessage) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// encode writes members as an object again. What was there twice is there once, so whoever reads it next finds the
// value that was checked.
func encode(members map[string]json.RawMessage) json.RawMessage {
	if members == nil {
		return json.RawMessage("{}")
	}
	raw, _ := plain(members) // they were JSON before
	return raw
}

// text is the string that raw holds.
func text(raw json.RawMessage) (string, bool) {
	var s *string
	if json.Unmarshal(raw, &s) != nil || s == nil {
		return "", false
	}
	return *s, true
}

func absent(raw json.RawMessage) bool { return raw == nil || string(raw) == "null" }

// classify decides the revision a message is served in, and whether its headers agree with its body.
func (e *Endpoint) classify(r *http.Request, q *request, o *Observation) *jsonrpc.Error {
	if len(r.Header.Values(versionHeader)) > 1 {
		return mismatch(versionHeader + " header is repeated")
	}
	header := r.Header.Get(versionHeader)
	o.Version = clip(header, 64)
	modernHeader := slices.Contains(mcprule.Modern, header) && slices.Contains(e.served, header)

	meta := members(q.params["_meta"])
	version, isText := text(meta[metaVersion])
	if header == "" {
		o.Version = clip(version, 64)
	}
	malformed := !absent(q.params["_meta"]) && meta == nil || !absent(meta[metaVersion]) && !isText
	if modernHeader && malformed {
		return invalid("params._meta or its " + metaVersion + " is malformed")
	}
	// A notification has no rules of its own in 2026-07-28 beyond naming the revision.
	if modernHeader && version == "" && q.Method != "initialize" && (e.config.AllowMissingMetadata || q.Kind == jsonrpc.Notification) {
		version = header
		e.missing(q, o, "_meta "+metaVersion)
	}
	if header == "" && version != "" && e.config.AllowMissingMetadata {
		header = version
		e.missing(q, o, versionHeader)
	}

	era, v := mcprule.Decide(version, version != "", q.Method, header, e.served)
	switch era {
	case mcprule.EraRefused:
		if q.Method == "initialize" && v.Requested == "" {
			v.Requested, _ = text(q.params["protocolVersion"])
		}
		if v.Requested != "" {
			o.Version = clip(v.Requested, 64)
		}
		return verdict(v)
	case mcprule.EraLegacyInit:
		asked, _ := text(q.params["protocolVersion"])
		q.version = mcprule.Negotiate(asked, e.served)
	case mcprule.EraLegacy:
		if q.version = header; header == "" {
			q.version = mcprule.Headerless
		}
	case mcprule.EraModern:
		q.modern, q.version = true, version
		if q.Kind == jsonrpc.Request {
			return e.agree(r, q, meta, o)
		}
	}
	return nil
}

func (e *Endpoint) missing(q *request, o *Observation, what string) {
	if q.Kind == jsonrpc.Request {
		o.Missing = append(o.Missing, what)
	}
}

// agree checks the metadata that revision 2026-07-28 asks of a request beside its version.
func (e *Endpoint) agree(r *http.Request, q *request, meta map[string]json.RawMessage, o *Observation) *jsonrpc.Error {
	lenient := e.config.AllowMissingMetadata
	method := r.Header.Values(methodHeader)
	switch {
	case len(method) == 0 && lenient:
		e.missing(q, o, methodHeader)
		method = []string{q.Method}
	case len(method) > 1:
		return mismatch(methodHeader + " header is repeated")
	}
	named := mcprule.NameRequired(q.Method)
	name := r.Header.Values(nameHeader)
	switch {
	case !named:
		name = nil
	case len(name) == 0 && lenient:
		e.missing(q, o, nameHeader)
		named = false
	case len(name) > 1:
		return mismatch(nameHeader + " header is repeated")
	}
	field := nameField(q.Method)
	value, isText := text(q.params[field])
	if named && !isText {
		return mismatch(nameHeader + " header does not match params." + field + ", which is no text")
	}
	if v := mcprule.CheckHeaders(q.Method, value, first(method), first(name), named); v.Status != 0 {
		return verdict(v)
	}

	capabilities, there := meta[metaCapabilities]
	switch {
	case there && members(capabilities) == nil:
		return invalid("params._meta " + metaCapabilities + " must be an object")
	case !there && !lenient:
		return invalid("Invalid params: required _meta field missing: " + metaCapabilities)
	case !there:
		e.missing(q, o, "_meta "+metaCapabilities)
	}
	return nil
}

// nameField is the member of params that Mcp-Name repeats.
func nameField(method string) string {
	if method == "resources/read" {
		return "uri"
	}
	return "name"
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func mismatch(what string) *jsonrpc.Error {
	return &jsonrpc.Error{Code: mcprule.HeaderMismatch, Message: "Header mismatch: the " + what}
}

func invalid(what string) *jsonrpc.Error {
	return &jsonrpc.Error{Code: jsonrpc.InvalidParams, Message: clip(what, maxEcho)}
}

func verdict(v mcprule.Verdict) *jsonrpc.Error {
	e := &jsonrpc.Error{Code: v.Code, Message: clip(v.Message, maxEcho)}
	if v.Code == mcprule.UnsupportedProtocolVersion {
		e.Data, _ = json.Marshal(map[string]any{"supported": v.Supported, "requested": clip(v.Requested, 64)}) // strings always encode
	}
	return e
}

// dispatch answers a request that classify let through.
func (e *Endpoint) dispatch(ctx context.Context, grant Grant, q request, o *Observation) reply {
	ok := func(result any) reply { return reply{status: http.StatusOK, id: q.ID, result: result} }
	switch {
	case q.Method == "tools/list" && len(e.tools) > 0:
		if cursor := q.params["cursor"]; !absent(cursor) && string(cursor) != `""` {
			return refuse(http.StatusOK, q.ID, jsonrpc.InvalidParams, "Invalid cursor: the list has one page")
		}
		if q.modern {
			return ok(e.modernList)
		}
		return ok(e.listing)
	case q.Method == "tools/call" && len(e.tools) > 0:
		return e.call(ctx, grant, q, o)
	case q.modern && q.Method == "server/discover":
		return ok(e.discovery)
	case !q.modern && q.Method == "initialize":
		result := map[string]any{"protocolVersion": q.version, "capabilities": e.capabilities(), "serverInfo": e.info()}
		if e.config.Instructions != "" {
			result["instructions"] = e.config.Instructions
		}
		return ok(result)
	case !q.modern && q.Method == "ping":
		return ok(map[string]any{})
	}
	if m, known := e.methods[q.Method]; known && q.modern {
		return e.run(ctx, grant, m, q, o)
	}
	// In 2026-07-28 the status tells a client that the method is missing, not the endpoint.
	status := http.StatusOK
	if q.modern {
		status = http.StatusNotFound
	}
	return refuse(status, q.ID, jsonrpc.MethodNotFound, "Method not found: "+q.Method)
}

// run answers with a method of Modern.
func (e *Endpoint) run(ctx context.Context, grant Grant, m Method, q request, o *Observation) reply {
	if lacking := grant.lacking(m.Scopes); lacking != nil {
		return e.config.Auth.insufficient(q.ID, m.Name, m.Scopes, lacking)
	}
	if mcprule.NameRequired(m.Name) {
		// A struct would take URI for uri, which is the one that the header was compared with.
		for name := range q.params {
			if field := nameField(m.Name); name != field && strings.EqualFold(name, field) {
				return refuse(http.StatusOK, q.ID, jsonrpc.InvalidParams, "params has "+name+", which is not "+field)
			}
		}
	}
	fields, err := m.Run(ctx, encode(q.params))
	if own, there := fields["_meta"]; there && err == nil {
		if _, ok := own.(map[string]any); !ok {
			err = fmt.Errorf("the _meta of the result is a %T, want a map[string]any", own)
		}
	}
	if err != nil {
		if said, rest, ok := told(err); ok {
			answer := refuse(http.StatusOK, q.ID, jsonrpc.InvalidParams, said)
			if o.Err = rest; answer.err.Message != said {
				o.Err = err // it was cut
			}
			if uri := q.params["uri"]; q.Method == "resources/read" && uri != nil {
				answer.err.Data, _ = json.Marshal(map[string]any{"uri": uri}) // it was JSON before
			}
			return answer
		}
		o.Err = err
		return refuse(http.StatusOK, q.ID, jsonrpc.InternalError, internalError)
	}
	return reply{status: http.StatusOK, id: q.ID, result: e.complete(fields, m.Cache)}
}
