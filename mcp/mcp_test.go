// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package mcp_test

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"code.jonnify.com/mx-echo/v7/mcp"
)

const (
	modern = "2026-07-28"
	// meta is the _meta of a complete request of revision 2026-07-28.
	meta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
)

type caller struct{}

type greeting struct {
	Name  string `json:"name"`
	Times int    `json:"times"`
}

func greet(_ context.Context, in greeting) (map[string]any, error) {
	if in.Name == "nobody" {
		return nil, mcp.Errorf("there is no %s here", in.Name)
	}
	if in.Name == "nowhere" {
		return nil, fmt.Errorf("table 7: %w", mcp.Errorf("there is no such place"))
	}
	if in.Name == "crash" {
		return nil, errors.New("dial tcp 10.0.0.7:5432: refused")
	}
	return map[string]any{"greeting": "Hello <" + in.Name + ">", "times": in.Times}, nil
}

// tools are a tool with arguments and a scope, one that says who calls, and one without anything.
func tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "greet", Title: "Greet", Description: "Greets a person.",
			Input: mcp.Object(map[string]any{
				"name":  map[string]any{"type": "string"},
				"times": map[string]any{"type": "integer"},
				"tone":  map[string]any{"type": "string", "enum": []string{"warm", "dry"}},
			}, "name"),
			Hints: &mcp.Hints{ReadOnly: true, Closed: true},
			Run:   mcp.Func(greet),
		},
		{Name: "plain", Hints: &mcp.Hints{}, Run: func(context.Context, json.RawMessage) (any, error) { return "a text", nil }},
	}
}

func config() mcp.Config {
	return mcp.Config{Name: "greeter", Title: "The Greeter", Version: "1.2.3", Instructions: "Greet people.", Tools: tools()}
}

func endpoint(t *testing.T, change func(*mcp.Config)) *mcp.Endpoint {
	t.Helper()
	c := config()
	if change != nil {
		change(&c)
	}
	e, err := mcp.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// post sends a body with the headers, given as name and value in turn. A value of "-" removes the header.
func post(h http.Handler, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(headers); i += 2 {
		if headers[i+1] == "-" {
			r.Header.Del(headers[i])
		} else {
			r.Header.Add(headers[i], headers[i+1])
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// ask sends a complete request of revision 2026-07-28. fields are the members of params besides _meta.
func ask(h http.Handler, method, name, fields string, headers ...string) *httptest.ResponseRecorder {
	if fields != "" {
		fields += ","
	}
	all := []string{"MCP-Protocol-Version", modern, "Mcp-Method", method}
	if name != "" {
		all = append(all, "Mcp-Name", name)
	}
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":7,"method":%q,"params":{%s%s}}`, method, fields, meta)
	return post(h, body, append(all, headers...)...)
}

// earlier sends a request of an earlier revision.
func earlier(h http.Handler, version, method, params string, headers ...string) *httptest.ResponseRecorder {
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":"a","method":%q,"params":%s}`, method, params)
	return post(h, body, append([]string{"MCP-Protocol-Version", version}, headers...)...)
}

type answer struct {
	ID     any            `json:"id"`
	Result map[string]any `json:"result"`
	Error  *struct {
		Code    int            `json:"code"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	} `json:"error"`
}

func read(t *testing.T, w *httptest.ResponseRecorder) answer {
	t.Helper()
	var a answer
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatalf("the answer %q is not JSON: %v", w.Body, err)
	}
	return a
}

func value(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return v
}

// wantResult compares a whole result with the JSON it should be.
func wantResult(t *testing.T, name string, w *httptest.ResponseRecorder, want string) {
	t.Helper()
	a := read(t, w)
	if w.Code != http.StatusOK || a.Error != nil || !reflect.DeepEqual(any(a.Result), value(t, want)) {
		t.Errorf("%s: %d %s\nwant the result %s", name, w.Code, w.Body, want)
	}
}

func wantError(t *testing.T, name string, w *httptest.ResponseRecorder, status, code int, reason string) {
	t.Helper()
	a := read(t, w)
	if w.Code != status || a.Error == nil || a.Error.Code != code || !strings.Contains(a.Error.Message, reason) {
		t.Errorf("%s: %d %s; want %d, the code %d and %q", name, w.Code, strings.TrimSpace(w.Body.String()), status, code, reason)
	}
}

const (
	list = `[{"name":"greet","title":"Greet","description":"Greets a person.",
		"inputSchema":{"type":"object","additionalProperties":false,"required":["name"],"properties":{
			"name":{"type":"string"},"times":{"type":"integer"},"tone":{"type":"string","enum":["warm","dry"]}}},
		"annotations":{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}},
		{"name":"plain","inputSchema":{"type":"object","properties":{},"additionalProperties":false},
		"annotations":{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}}]`
	server = `{"name":"greeter","title":"The Greeter","version":"1.2.3"}`
	common = `"resultType":"complete","_meta":{"io.modelcontextprotocol/serverInfo":` + server + `}`
)

func TestModern(t *testing.T) {
	e := endpoint(t, func(c *mcp.Config) { c.Cache = mcp.Cache{For: 5 * time.Minute, Public: true} })
	keep := `"ttlMs":300000,"cacheScope":"public",` + common
	wantResult(t, "server/discover", ask(e, "server/discover", "", ""), `{"supportedVersions":["2026-07-28","2025-11-25","2025-06-18"],
		"capabilities":{"tools":{"listChanged":false}},"instructions":"Greet people.",`+keep+`}`)
	wantResult(t, "tools/list", ask(e, "tools/list", "", ""), `{"tools":`+list+`,`+keep+`}`)
	wantResult(t, "tools/list, an empty cursor", ask(e, "tools/list", "", `"cursor":""`), `{"tools":`+list+`,`+keep+`}`)

	w := ask(e, "tools/call", "greet", `"name":"greet","arguments":{"name":"Ada","times":3}`)
	wantResult(t, "tools/call", w, `{"content":[{"type":"text","text":"{\"greeting\":\"Hello <Ada>\",\"times\":3}"}],
		"structuredContent":{"greeting":"Hello <Ada>","times":3},"isError":false,`+common+`}`)
	if id := read(t, w).ID; id != 7.0 {
		t.Errorf("the id is %v, want 7", id)
	}
	for name, want := range map[string]string{
		"Content-Type": "application/json", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "WWW-Authenticate": "",
	} {
		if got := w.Header().Get(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	wantResult(t, "a tool without arguments", ask(e, "tools/call", "plain", `"name":"plain"`), `{"content":[{"type":"text","text":"a text"}],"isError":false,`+common+`}`)
	wantResult(t, "a name in Base64", ask(e, "tools/call", "=?base64?cGxhaW4=?=", `"name":"plain","arguments":null`), `{"content":[{"type":"text","text":"a text"}],"isError":false,`+common+`}`)

	// The methods of the earlier revisions are gone, and the status says that the endpoint is not.
	for _, method := range []string{"ping", "initialize", "resources/list", "subscriptions/listen"} {
		wantError(t, method, ask(e, method, "", ""), http.StatusNotFound, -32601, "Method not found: "+method)
	}
	wantError(t, "a cursor", ask(e, "tools/list", "", `"cursor":"x"`), http.StatusOK, -32602, "Invalid cursor")
	wantError(t, "an unknown tool", ask(e, "tools/call", "nope", `"name":"nope"`), http.StatusOK, -32602, "Unknown tool: nope")
	wantError(t, "arguments in a list", ask(e, "tools/call", "greet", `"name":"greet","arguments":["Ada"]`), http.StatusOK, -32602, "must be an object")
}

func TestEarlier(t *testing.T) {
	e := endpoint(t, func(c *mcp.Config) {
		c.Cache = mcp.Cache{For: time.Hour}
		c.Modern = mcp.Modern{Instructions: "Read skill://x.", Capabilities: map[string]any{"resources": map[string]any{}},
			Methods: []mcp.Method{{Name: "resources/list", Run: func(context.Context, json.RawMessage) (map[string]any, error) { return nil, nil }}}}
	})
	for asked, given := range map[string]string{"2025-11-25": "2025-11-25", "2025-06-18": "2025-06-18", "2025-03-26": "2025-11-25", modern: "2025-11-25", "": "2025-11-25"} {
		// A client does not send the header before it has the answer.
		w := earlier(e, "-", "initialize", `{"protocolVersion":"`+asked+`","capabilities":{},"clientInfo":{"name":"c","version":"1"}}`)
		wantResult(t, "initialize "+asked, w, `{"protocolVersion":"`+given+`","capabilities":{"tools":{"listChanged":false}},
			"serverInfo":`+server+`,"instructions":"Greet people."}`)
		if id := read(t, w).ID; id != "a" {
			t.Errorf("the id is %v, want a", id)
		}
	}
	for _, version := range []string{"2025-11-25", "2025-06-18"} {
		wantResult(t, "ping", earlier(e, version, "ping", `{}`), `{}`)
		wantResult(t, "tools/list", earlier(e, version, "tools/list", `{}`), `{"tools":`+list+`}`)
		wantResult(t, "tools/call", earlier(e, version, "tools/call", `{"name":"greet","arguments":{"name":"Ada"},"_meta":{"progressToken":1}}`),
			`{"content":[{"type":"text","text":"{\"greeting\":\"Hello <Ada>\",\"times\":0}"}],"structuredContent":{"greeting":"Hello <Ada>","times":0},"isError":false}`)
		// What Modern offers stays unknown here, and the status is 200.
		for _, method := range []string{"server/discover", "resources/list", "nope"} {
			wantError(t, method, earlier(e, version, method, `{}`), http.StatusOK, -32601, "Method not found: "+method)
		}
		if w := post(e, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, "MCP-Protocol-Version", version); w.Code != http.StatusAccepted || w.Body.Len() != 0 {
			t.Errorf("notifications/initialized: %d %q, want 202 and no body", w.Code, w.Body)
		}
	}
}

func TestRefusal(t *testing.T) {
	e := endpoint(t, nil)
	request := func(method, params string) string {
		return `{"jsonrpc":"2.0","id":7,"method":"` + method + `","params":{` + params + `}}`
	}
	list, version, method, name := request("tools/list", meta), "MCP-Protocol-Version", "Mcp-Method", "Mcp-Name"
	call := request("tools/call", `"name":"plain",`+meta)
	for _, c := range []struct {
		name         string
		body         string
		headers      []string
		status, code int
		reason       string
	}{
		{"no JSON", `{`, nil, 400, -32700, "parse error"},
		{"an empty body", ``, nil, 400, -32700, "parse error"},
		{"a batch", `[` + list + `]`, nil, 400, -32600, "batches"},
		{"a null id", `{"jsonrpc":"2.0","id":null,"method":"ping"}`, nil, 400, -32600, "id must be"},
		{"params in a list", `{"jsonrpc":"2.0","id":7,"method":"ping","params":[]}`, nil, 400, -32602, "params must be an object"},
		{"a response", `{"jsonrpc":"2.0","id":7,"result":{}}`, []string{version, "2025-11-25"}, 400, -32600, "takes no responses"},
		{"a form", list, []string{"Content-Type", "-", "Content-Type", "text/plain"}, 415, -32600, "application/json"},
		{"no type", list, []string{"Content-Type", "-"}, 415, -32600, "application/json"},

		{"no version anywhere", request("tools/list", ""), nil, 400, -32020, "MCP-Protocol-Version header missing"},
		{"no version header", list, []string{method, "tools/list"}, 400, -32020, "MCP-Protocol-Version header missing"},
		{"another version header", list, []string{version, "2025-11-25", method, "tools/list"}, 400, -32020, "does not match"},
		{"two version headers", list, []string{version, modern, version, modern, method, "tools/list"}, 400, -32020, "repeated"},
		{"an unknown version", request("tools/list", ""), []string{version, "2031-01-01"}, 400, -32022, "2031-01-01"},
		{"an unknown version in both", strings.Replace(list, modern, "2031-01-01", 1), []string{version, "2031-01-01"}, 400, -32022, "2031-01-01"},
		{"the oldest version, not named", request("tools/list", ""), []string{version, "2025-03-26"}, 400, -32022, "2025-03-26"},
		{"no _meta", request("tools/list", ""), []string{version, modern, method, "tools/list"}, 400, -32602, "protocolVersion"},
		{"a _meta that is a text", request("tools/list", `"_meta":"x"`), []string{version, modern, method, "tools/list"}, 400, -32602, "malformed"},
		{"a version that is a number", request("tools/list", `"_meta":{"io.modelcontextprotocol/protocolVersion":1}`), []string{version, modern, method, "tools/list"}, 400, -32602, "malformed"},
		{"no capabilities", request("tools/list", `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}`), []string{version, modern, method, "tools/list"}, 400, -32602, "clientCapabilities"},
		{"capabilities that are null", strings.Replace(list, `Capabilities":{}`, `Capabilities":null`, 1), []string{version, modern, method, "tools/list"}, 400, -32602, "must be an object"},

		{"no method header", list, []string{version, modern}, 400, -32020, "Mcp-Method header missing"},
		{"another method header", list, []string{version, modern, method, "tools/call"}, 400, -32020, "does not match"},
		{"two method headers", list, []string{version, modern, method, "tools/list", method, "tools/list"}, 400, -32020, "repeated"},
		{"no name header", call, []string{version, modern, method, "tools/call"}, 400, -32020, "Mcp-Name header missing"},
		{"another name header", call, []string{version, modern, method, "tools/call", name, "greet"}, 400, -32020, "does not match"},
		{"two name headers", call, []string{version, modern, method, "tools/call", name, "plain", name, "plain"}, 400, -32020, "repeated"},
		{"a name header that does not decode", call, []string{version, modern, method, "tools/call", name, "=?base64?!!?="}, 400, -32020, "Invalid characters"},
		{"a name that is a number", strings.Replace(call, `"plain"`, `5`, 1), []string{version, modern, method, "tools/call", name, "5"}, 400, -32020, "does not match"},
	} {
		w := post(e, c.body, c.headers...)
		wantError(t, c.name, w, c.status, c.code, c.reason)
		if strings.Contains(w.Body.String(), `"id":null`) {
			t.Errorf("%s: %s has a null id, which MCP does not know", c.name, w.Body)
		}
	}

	if id := read(t, post(e, `{"jsonrpc":"2.0","id":7,"method":"ping","params":[]}`)).ID; id != 7.0 {
		t.Errorf("the refusal of params in a list has the id %v, want 7", id)
	}
	// The type is read without its case, null params are none, and an earlier revision has no rule for _meta.
	for _, params := range []string{`null`, `{"_meta":"x"}`, `{"_meta":{"io.modelcontextprotocol/protocolVersion":1}}`} {
		wantResult(t, "ping with the params "+params, earlier(e, "2025-11-25", "ping", params, "Content-Type", "-", "Content-Type", "Application/JSON"), `{}`)
	}
	data := read(t, post(e, request("tools/list", ""), version, strings.Repeat("9", 300))).Error.Data
	if want := value(t, `{"supported":["2026-07-28","2025-11-25","2025-06-18"],"requested":"`+strings.Repeat("9", 64)+`"}`); !reflect.DeepEqual(any(data), want) {
		t.Errorf("the data of an unsupported version is %v, want %v", data, want)
	}

	for _, method := range []string{http.MethodGet, http.MethodDelete, http.MethodOptions, http.MethodPut} {
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest(method, "/mcp", nil))
		wantError(t, method, w, 405, -32600, "use POST")
		if w.Header().Get("Allow") != "POST" {
			t.Errorf("%s: Allow is %q, want POST", method, w.Header().Get("Allow"))
		}
	}
}

func TestVersions(t *testing.T) {
	// Every revision, with the one from before the header.
	e := endpoint(t, func(c *mcp.Config) { c.Versions = []string{"2025-03-26", "2025-06-18", "2025-11-25", modern} })
	wantResult(t, "initialize", earlier(e, "-", "initialize", `{"protocolVersion":"2025-03-26"}`),
		`{"protocolVersion":"2025-03-26","capabilities":{"tools":{"listChanged":false}},"serverInfo":`+server+`,"instructions":"Greet people."}`)
	wantResult(t, "a request without the header", post(e, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), `{"tools":`+list+`}`)
	wantResult(t, "a request with it", earlier(e, "2025-03-26", "ping", `{}`), `{}`)
	wantError(t, "2026-07-28 without the header", ask(e, "tools/list", "", "", "MCP-Protocol-Version", "-"), 400, -32020, "missing")
	if got := read(t, ask(e, "server/discover", "", "")).Result["supportedVersions"]; !reflect.DeepEqual(got, value(t, `["2026-07-28","2025-11-25","2025-06-18","2025-03-26"]`)) {
		t.Errorf("supportedVersions: %v", got)
	}

	// Only the newest: the error of initialize names it, the one thing an earlier client can show.
	e = endpoint(t, func(c *mcp.Config) { c.Versions = []string{modern} })
	w := earlier(e, "-", "initialize", `{"protocolVersion":"2025-06-18"}`)
	wantError(t, "initialize", w, 400, -32022, "Unsupported protocol version")
	if data := read(t, w).Error.Data; !reflect.DeepEqual(any(data), value(t, `{"supported":["2026-07-28"],"requested":"2025-06-18"}`)) {
		t.Errorf("the data is %v", data)
	}
	wantError(t, "ping", earlier(e, "2025-11-25", "ping", `{}`), 400, -32022, "2025-11-25")

	// Only an earlier one.
	e = endpoint(t, func(c *mcp.Config) { c.Versions = []string{"2025-06-18"} })
	wantError(t, "tools/list", ask(e, "tools/list", "", ""), 400, -32022, modern)
	wantResult(t, "ping", earlier(e, "2025-06-18", "ping", `{}`), `{}`)
}

func TestAllowMissingMetadata(t *testing.T) {
	var seen []mcp.Observation
	e := endpoint(t, func(c *mcp.Config) {
		c.AllowMissingMetadata = true
		c.Observe = func(_ context.Context, o mcp.Observation) { seen = append(seen, o) }
	})
	bare := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"plain"}}`
	full := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"plain",` + meta + `}}`
	result := `{"content":[{"type":"text","text":"a text"}],"isError":false,` + common + `}`
	const version, inMeta, capabilities = "MCP-Protocol-Version", "_meta io.modelcontextprotocol/protocolVersion", "_meta io.modelcontextprotocol/clientCapabilities"
	for _, c := range []struct {
		name, body string
		headers    []string
		missing    []string
	}{
		{"the version header only", bare, []string{version, modern}, []string{inMeta, "Mcp-Method", "Mcp-Name", capabilities}},
		{"_meta only", full, nil, []string{version, "Mcp-Method", "Mcp-Name"}},
		{"everything", full, []string{version, modern, "Mcp-Method", "tools/call", "Mcp-Name", "plain"}, nil},
	} {
		seen = nil
		wantResult(t, c.name, post(e, c.body, c.headers...), result)
		if len(seen) != 1 || !reflect.DeepEqual(seen[0].Missing, c.missing) || seen[0].Version != modern {
			t.Errorf("%s: observed %+v, want one with %q missing", c.name, seen, c.missing)
		}
	}
	// What is there and disagrees is refused as before.
	for name, headers := range map[string][]string{
		"another version": {version, "2025-11-25"}, "another method": {version, modern, "Mcp-Method", "tools/list"},
		"another name": {version, modern, "Mcp-Name", "greet"}, "an empty name": {version, modern, "Mcp-Name", ""},
	} {
		wantError(t, name, post(e, full, headers...), 400, -32020, "")
	}
	wantError(t, "a malformed _meta", post(e, `{"jsonrpc":"2.0","id":7,"method":"tools/list","params":{"_meta":[]}}`, version, modern), 400, -32602, "malformed")
	wantError(t, "no version anywhere", post(e, bare), 400, -32020, "missing")
	// initialize belongs to the earlier revisions, whatever the header says.
	if got := read(t, earlier(e, modern, "initialize", `{"protocolVersion":"2025-06-18"}`)).Result["protocolVersion"]; got != "2025-06-18" {
		t.Errorf("initialize under the header of 2026-07-28 gave %v, want 2025-06-18", got)
	}
}

func TestNotification(t *testing.T) {
	var seen []mcp.Observation
	e := endpoint(t, func(c *mcp.Config) {
		c.Observe = func(_ context.Context, o mcp.Observation) { seen = append(seen, o) }
	})
	note := `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{` + meta + `}}`
	bare := `{"jsonrpc":"2.0","method":"notifications/cancelled"}`
	for name, w := range map[string]*httptest.ResponseRecorder{
		"complete": post(e, note, "MCP-Protocol-Version", modern), "without _meta": post(e, bare, "MCP-Protocol-Version", modern),
		"earlier": post(e, bare, "MCP-Protocol-Version", "2025-06-18"),
	} {
		if w.Code != http.StatusAccepted || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "" {
			t.Errorf("%s: %d %q, want 202 and no body", name, w.Code, w.Body)
		}
	}
	for _, o := range seen {
		if o.Status != 202 || o.Missing != nil {
			t.Errorf("observed %+v, want 202 and nothing missing", o)
		}
	}
	wantError(t, "another version", post(e, note, "MCP-Protocol-Version", "2025-06-18"), 400, -32020, "does not match")
	wantError(t, "no version", post(e, bare), 400, -32020, "missing")
}

func TestOriginAndHost(t *testing.T) {
	checked := 0
	e := endpoint(t, func(c *mcp.Config) {
		c.Origins = []string{"https://App.example.com:443", "http://localhost:3000", "http://[::1]:80"}
		c.Hosts = []string{"code.example.com", "::2", "[::3]"}
		c.Auth.Check = func(r *http.Request) (context.Context, mcp.Grant, error) { checked++; return r.Context(), nil, nil }
	})
	for origin, ok := range map[string]bool{
		"-": true, "https://app.example.com": true, "https://APP.example.com": true, "http://localhost:3000": true, "http://[::1]": true,
		"http://app.example.com": false, "https://app.example.com:8443": false, "https://app.example.com.evil.com": false,
		"https://evil.com": false, "null": false, "http://localhost": false, "https://code.example.com": false,
	} {
		checked = 0
		w := ask(e, "tools/list", "", "", "Origin", origin)
		if ok && w.Code != http.StatusOK {
			t.Errorf("origin %s: %d, want 200", origin, w.Code)
		}
		if !ok {
			wantError(t, "origin "+origin, w, 403, -32600, "Origin")
			if checked != 0 {
				t.Errorf("origin %s: the caller was asked for before the origin was refused", origin)
			}
		}
	}
	wantError(t, "a good origin and a bad one", ask(e, "tools/list", "", "", "Origin", "http://localhost:3000", "Origin", "https://evil.com"), 403, -32600, "Origin")

	local, remote := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 80}, &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 80}
	at := func(addr net.Addr, host, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
		r.Header.Set("MCP-Protocol-Version", "2025-11-25")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if strings.HasPrefix(host, "tls:") {
			host, r.TLS = host[len("tls:"):], &tls.ConnectionState{}
		}
		r.Host = host
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, addr))
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		return w
	}
	for _, c := range []struct {
		addr net.Addr
		host string
		ok   bool
	}{
		{local, "localhost:8080", true}, {local, "127.0.0.1", true}, {local, "[::1]:9", true}, {local, "app.example.com", true},
		{local, "code.example.com:443", true}, {local, "[::2]:1", true}, {local, "[::3]:1", true}, {local, "rebound.evil.com", false}, {local, "", false},
		{&net.TCPAddr{IP: net.IPv6loopback}, "rebound.evil.com", false},
		{remote, "any.example.org", true}, {&net.UnixAddr{Name: "/run/x"}, "any.example.org", true},
	} {
		if w := at(c.addr, c.host, ""); c.ok {
			wantResult(t, "host "+c.host, w, `{}`)
		} else {
			wantError(t, "host "+c.host, w, 403, -32600, "Host")
		}
	}

	// A page of this very server passes on localhost, and nowhere else: another name may have been rebound.
	for _, c := range []struct {
		addr         net.Addr
		host, origin string
		ok           bool
	}{
		{local, "localhost:8080", "http://localhost:8080", true}, {local, "LocalHost:8080", "http://localhost:8080", true},
		{local, "[::1]:8080", "http://[::1]:8080", true}, {local, "tls:127.0.0.1", "https://127.0.0.1", true},
		{local, "localhost:8080", "http://localhost:9090", false}, {local, "localhost:8080", "https://localhost:8080", false},
		{local, "localhost:8080", "http://127.0.0.1:8080", false}, {local, "tls:localhost", "http://localhost", false},
		{local, "code.example.com", "http://code.example.com", false}, {local, "localhost", "http://", false},
		{remote, "rebound.evil.com", "http://rebound.evil.com", false}, {remote, "localhost:8080", "http://localhost:8080", false},
	} {
		if w := at(c.addr, c.host, c.origin); c.ok {
			wantResult(t, "origin "+c.origin+" on "+c.host, w, `{}`)
		} else {
			wantError(t, "origin "+c.origin+" on "+c.host, w, 403, -32600, "Origin")
		}
	}
}

// auth knows the readers and the writers, and refuses the others in every way it can.
func auth() mcp.Auth {
	return mcp.Auth{
		Metadata: "https://example.com/.well-known/oauth-protected-resource/mcp",
		Scopes:   []string{"openid", "read:people"},
		Check: func(r *http.Request) (context.Context, mcp.Grant, error) {
			as := func(who string) context.Context { return context.WithValue(r.Context(), caller{}, who) }
			switch mcp.BearerToken(r) {
			case "reader":
				return as("rita"), mcp.Scopes("read:people"), nil
			case "writer": // writing includes reading
				return as("will"), func(scope string) bool { return strings.HasSuffix(scope, ":people") }, nil
			case "":
				return nil, nil, mcp.Denied{Reason: "sign in"}
			case "barred":
				return nil, nil, &mcp.Denied{Status: 403, Reason: "this account is closed"}
			case "narrow":
				return nil, nil, mcp.Denied{Status: 403, Code: "insufficient_scope"}
			case "nobody": // a status that is no refusal
				return nil, nil, mcp.Denied{Status: 200}
			case "nil":
				var denied *mcp.Denied
				return nil, nil, denied
			case "nothing": // nobody was found, and Check forgot to say so
				return nil, nil, nil
			case "bare": // known, without a Grant
				return as("bo"), nil, nil
			case "down":
				return nil, nil, errors.New("dial tcp 10.0.0.7:5432: refused")
			}
			return nil, nil, fmt.Errorf("token table: %w", mcp.Denied{Code: "invalid_token", Reason: "the token is wrong or expired"})
		},
	}
}

func scopedTools() []mcp.Tool {
	who := func(ctx context.Context, _ json.RawMessage) (any, error) { return ctx.Value(caller{}).(string), nil }
	return []mcp.Tool{
		{Name: "whoami", Run: who},
		{Name: "people", Scopes: []string{"read:people"}, Run: who},
		{Name: "rename", Scopes: []string{"read:people", "write:people"}, Run: who},
	}
}

func TestAuth(t *testing.T) {
	var seen mcp.Observation
	e := endpoint(t, func(c *mcp.Config) {
		c.Auth, c.Tools = auth(), scopedTools()
		c.Observe = func(_ context.Context, o mcp.Observation) { seen = o }
	})
	const metadata = `resource_metadata="https://example.com/.well-known/oauth-protected-resource/mcp"`
	const asks = `, scope="openid read:people"`
	call := func(token, tool string) *httptest.ResponseRecorder {
		header := "Bearer " + token
		if token == "" {
			header = "-"
		}
		return ask(e, "tools/call", tool, `"name":"`+tool+`"`, "Authorization", header)
	}
	for _, c := range []struct {
		token, tool string
		status      int
		reason      string // of an error, else the text of the result
		challenge   string
	}{
		{"reader", "whoami", 200, "rita", ""},
		{"reader", "people", 200, "rita", ""},
		{"writer", "rename", 200, "will", ""},
		// The challenge names everything the tool needs, and the text what is missing.
		{"reader", "rename", 403, "rename needs the scope write:people,", `Bearer error="insufficient_scope", ` + metadata + `, scope="read:people write:people"`},
		{"", "whoami", 401, "sign in", "Bearer " + metadata + asks},
		{"stale", "whoami", 401, "wrong or expired", `Bearer error="invalid_token", ` + metadata + asks},
		{"narrow", "whoami", 403, "Forbidden", `Bearer error="insufficient_scope", ` + metadata + asks},
		{"barred", "whoami", 403, "closed", ""},
		{"nobody", "whoami", 401, "Unauthorized", "Bearer " + metadata + asks},
		{"nil", "whoami", 500, "internal error", ""},
		{"nothing", "whoami", 500, "internal error", ""},
		{"bare", "whoami", 200, "bo", ""},
		{"bare", "people", 403, "people needs the scope read:people", `Bearer error="insufficient_scope", ` + metadata + `, scope="read:people"`},
		{"down", "whoami", 500, "internal error", ""},
	} {
		w := call(c.token, c.tool)
		if got := w.Header().Get("WWW-Authenticate"); got != c.challenge {
			t.Errorf("%s calls %s: WWW-Authenticate is %s\nwant %s", c.token, c.tool, got, c.challenge)
		}
		if strings.Contains(w.Body.String(), "10.0.0.7") {
			t.Errorf("%s calls %s: the client reads %s", c.token, c.tool, w.Body)
		}
		if (seen.Err != nil) != (c.status == 500 || c.token == "stale") {
			t.Errorf("%s calls %s: observed the cause %v, want one when the client is told less", c.token, c.tool, seen.Err)
		}
		if c.status == 200 {
			wantResult(t, c.token+" calls "+c.tool, w, `{"content":[{"type":"text","text":"`+c.reason+`"}],"isError":false,`+common+`}`)
			continue
		}
		code := -32600
		if c.status == 500 {
			code = -32603
		}
		wantError(t, c.token+" calls "+c.tool, w, c.status, code, c.reason)
	}
	// Whoever is not known is told so before the endpoint looks at the message.
	if w := post(e, `not JSON`); w.Code != 401 {
		t.Errorf("a body that is no JSON, without a token: %d, want 401", w.Code)
	}
	// The tools a caller may not use are listed all the same.
	if got := read(t, ask(e, "tools/list", "", "", "Authorization", "Bearer reader")).Result["tools"].([]any); len(got) != 3 {
		t.Errorf("%d tools are listed, want 3", len(got))
	}
}

func TestMissingScopeToModel(t *testing.T) {
	ran := false
	e := endpoint(t, func(c *mcp.Config) {
		c.Auth, c.Tools = auth(), scopedTools()
		c.Auth.MissingScopeToModel = true
		run := c.Tools[2].Run
		c.Tools[2].Run = func(ctx context.Context, a json.RawMessage) (any, error) { ran = true; return run(ctx, a) }
	})
	w := ask(e, "tools/call", "rename", `"name":"rename"`, "Authorization", "Bearer reader")
	wantResult(t, "rename", w, `{"content":[{"type":"text","text":"rename needs the scope write:people, which this sign-in does not have"}],"isError":true,`+common+`}`)
	if ran || w.Header().Get("WWW-Authenticate") != "" {
		t.Errorf("the tool ran: %t; WWW-Authenticate: %q", ran, w.Header().Get("WWW-Authenticate"))
	}
}

func TestChallengeWithoutMetadata(t *testing.T) {
	e := endpoint(t, func(c *mcp.Config) {
		c.Auth.Check = func(*http.Request) (context.Context, mcp.Grant, error) {
			return nil, nil, mcp.Denied{Code: "a \"bad\" code"}
		}
	})
	w := ask(e, "tools/list", "", "")
	wantError(t, "no metadata", w, 401, -32600, "Unauthorized")
	if got := w.Header().Get("WWW-Authenticate"); got != `Bearer realm="mcp"` {
		t.Errorf("WWW-Authenticate is %s", got)
	}
}

func TestBearerToken(t *testing.T) {
	for header, want := range map[string]string{
		"-": "", "Bearer abc": "abc", "bearer  abc ": "abc", "Basic abc": "", "Bearer": "", "Bearer a b": "", "abc": "", "Bearer\tabc": "abc",
	} {
		r := httptest.NewRequest(http.MethodPost, "/mcp?access_token=query", nil)
		if header != "-" {
			r.Header.Set("Authorization", header)
		}
		if got := mcp.BearerToken(r); got != want {
			t.Errorf("Authorization %q: %q, want %q", header, got, want)
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	r.Header["Authorization"] = []string{"Bearer a", "Bearer b"}
	if got := mcp.BearerToken(r); got != "" {
		t.Errorf("two Authorization headers: %q, want none", got)
	}
}

func TestMethods(t *testing.T) {
	own := map[string]any{"resources": []any{}, "_meta": map[string]any{"example.com/x": 1}}
	capabilities := map[string]any{"resources": map[string]any{}, "extensions": map[string]any{"example.com/skills": map[string]any{}}}
	var seen mcp.Observation
	e := endpoint(t, func(c *mcp.Config) {
		c.Auth = auth()
		c.Observe = func(_ context.Context, o mcp.Observation) { seen = o }
		c.Modern = mcp.Modern{
			Instructions: "Greet people. Read skill://greet.",
			Capabilities: capabilities,
			Methods: []mcp.Method{
				{Name: "resources/list", Run: func(context.Context, json.RawMessage) (map[string]any, error) { return own, nil }},
				{Name: "resources/read", Cache: &mcp.Cache{For: time.Minute, Public: true}, Run: func(_ context.Context, params json.RawMessage) (map[string]any, error) {
					var in struct{ URI string }
					if err := json.Unmarshal(params, &in); err != nil {
						return nil, err
					}
					if in.URI != "skill://greet" {
						return nil, mcp.Errorf("there is no resource at that uri")
					}
					return map[string]any{"contents": []any{map[string]any{"uri": in.URI, "text": "Hello"}}}, nil
				}},
				{Name: "skills/count", Scopes: []string{"write:people"}, Run: func(context.Context, json.RawMessage) (map[string]any, error) { return map[string]any{"count": 1}, nil }},
				{Name: "skills/ask", Cache: &mcp.Cache{}, Run: func(context.Context, json.RawMessage) (map[string]any, error) {
					return map[string]any{"resultType": "input_required"}, nil
				}},
				{Name: "skills/get", Cache: &mcp.Cache{For: -time.Second}, Run: func(_ context.Context, params json.RawMessage) (map[string]any, error) {
					if strings.Contains(string(params), "skill://x") {
						return nil, fmt.Errorf("shelf 7: %w", mcp.Errorf("there is no such skill"))
					}
					return map[string]any{}, nil
				}},
				{Name: "prompts/list", Cache: &mcp.Cache{For: time.Hour, Public: true}, Run: func(context.Context, json.RawMessage) (map[string]any, error) {
					return map[string]any{"prompts": []any{}, "ttlMs": 0, "cacheScope": "private"}, nil
				}},
				{Name: "skills/meta", Run: func(context.Context, json.RawMessage) (map[string]any, error) {
					return map[string]any{"_meta": struct{ Secret string }{"secret"}}, nil
				}},
				{Name: "skills/break", Run: func(context.Context, json.RawMessage) (map[string]any, error) { return nil, errors.New("secret") }},
				{Name: "skills/unwritable", Run: func(context.Context, json.RawMessage) (map[string]any, error) {
					return map[string]any{"secret": make(chan int)}, nil
				}},
			},
		}
	})
	reader := []string{"Authorization", "Bearer reader"}
	wantResult(t, "server/discover", ask(e, "server/discover", "", "", reader...), `{"supportedVersions":["2026-07-28","2025-11-25","2025-06-18"],
		"capabilities":{"tools":{"listChanged":false},"resources":{},"extensions":{"example.com/skills":{}}},
		"instructions":"Greet people. Read skill://greet.","ttlMs":0,"cacheScope":"private",`+common+`}`)
	// A list says how long it may be kept though nobody said so, and _meta keeps what the method wrote.
	for range 2 {
		wantResult(t, "resources/list", ask(e, "resources/list", "", "", reader...), `{"resources":[],"resultType":"complete","ttlMs":0,"cacheScope":"private",
			"_meta":{"example.com/x":1,"io.modelcontextprotocol/serverInfo":`+server+`}}`)
	}
	if len(own) != 2 || len(own["_meta"].(map[string]any)) != 1 {
		t.Errorf("the endpoint wrote into the method's own answer: %v", own)
	}
	if len(capabilities) != 2 {
		t.Errorf("the endpoint wrote into the Config's own capabilities: %v", capabilities)
	}
	wantResult(t, "resources/read", ask(e, "resources/read", "skill://greet", `"uri":"skill://greet"`, reader...),
		`{"contents":[{"uri":"skill://greet","text":"Hello"}],"ttlMs":60000,"cacheScope":"public",`+common+`}`)
	unknown := ask(e, "resources/read", "skill://x", `"uri":"skill://x"`, reader...)
	wantError(t, "another uri", unknown, 200, -32602, "no resource at that uri")
	if data := read(t, unknown).Error.Data; !reflect.DeepEqual(data, map[string]any{"uri": "skill://x"}) {
		t.Errorf("the data for an unknown uri is %v", data)
	}
	unknown = ask(e, "skills/get", "", `"uri":"skill://x"`, reader...)
	wantError(t, "another skill", unknown, 200, -32602, "no such skill")
	if data := read(t, unknown).Error.Data; data != nil {
		t.Errorf("the data for an unknown skill is %v; only resources/read has a rule for it", data)
	}
	if seen.Reason != "there is no such skill" || seen.Err == nil || seen.Err.Error() != "shelf 7: there is no such skill" {
		t.Errorf("observed %+v, want the reason the client reads and the whole error", seen)
	}
	wantResult(t, "a uri taken back", ask(e, "skills/get", "", `"uri":"skill://x","uri":null`, reader...), `{"ttlMs":0,"cacheScope":"private",`+common+`}`)
	wantResult(t, "a time below 0", ask(e, "skills/get", "", "", reader...), `{"ttlMs":0,"cacheScope":"private",`+common+`}`)
	wantResult(t, "an answer with hints of its own", ask(e, "prompts/list", "", "", reader...), `{"prompts":[],"ttlMs":0,"cacheScope":"private",`+common+`}`)
	wantError(t, "a _meta that cannot be added to", ask(e, "skills/meta", "", "", reader...), 200, -32603, "internal error")
	// The method reads the uri that the header was compared with.
	wantError(t, "a URI beside the uri", ask(e, "resources/read", "skill://x", `"uri":"skill://x","URI":"skill://greet"`, reader...), 200, -32602, "params has URI")
	wantError(t, "a uri taken back", ask(e, "resources/read", "=?base64??=", `"uri":"skill://greet","uri":null`, reader...), 400, -32020, "does not match params.uri")
	wantError(t, "a uri and another", ask(e, "resources/read", "skill://x", `"uri":"skill://greet","uri":"skill://x"`, reader...), 200, -32602, "no resource at that uri")
	wantError(t, "another uri in the header", ask(e, "resources/read", "skill://x", `"uri":"skill://greet"`, reader...), 400, -32020, "does not match")
	wantResult(t, "skills/ask", ask(e, "skills/ask", "", "", reader...), `{"resultType":"input_required","_meta":{"io.modelcontextprotocol/serverInfo":`+server+`}}`)
	w := ask(e, "skills/count", "", "", reader...)
	wantError(t, "a scope the caller lacks", w, 403, -32600, "skills/count needs the scope write:people")
	if got := w.Header().Get("WWW-Authenticate"); !strings.Contains(got, `scope="write:people"`) {
		t.Errorf("WWW-Authenticate is %s", got)
	}
	wantResult(t, "skills/count", ask(e, "skills/count", "", "", "Authorization", "Bearer writer"), `{"count":1,`+common+`}`)
	wantError(t, "a method that fails", ask(e, "skills/break", "", "", reader...), 200, -32603, "internal error")
	wantError(t, "a result that has no JSON", ask(e, "skills/unwritable", "", "", reader...), 500, -32603, "internal error")
}

func TestArguments(t *testing.T) {
	var got string
	e := endpoint(t, func(c *mcp.Config) {
		run := func(_ context.Context, a json.RawMessage) (any, error) { got = string(a); return nil, nil }
		c.Tools = []mcp.Tool{
			{Name: "closed", Run: run, Input: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["repo","n"],"properties":{
				"repo":{"type":"string"},"n":{"type":"integer"},"ratio":{"type":"number"},"on":{"type":"boolean"},"tags":{"type":"array"},"at":{"type":"object"},
				"maybe":{"type":["string","null"]},"sort":{"enum":["asc",2,{"a":[1]}]},"any":true,"free":{"description":"anything"}}}`)},
			{Name: "open", Run: run, Input: json.RawMessage(`{"type":"object","properties":{"mode":{"enum":["read"]},"filter":{"enum":[{"by":{}},{"by":{"day":1}}]},"step":{"enum":[2.0,1e3]}}}`)},
			{Name: "mode", Run: run, Input: json.RawMessage(`{"type":"object","properties":{"mode":{"type":"string","enum":["read"]},"id":{"type":["integer","string","boolean"]}}}`)},
			{Name: "pattern", Run: run, Input: json.RawMessage(`{"type":"object","additionalProperties":false,"patternProperties":{"^x-":{}}}`)},
			{Name: "nullable", Run: run, Input: json.RawMessage(`{"type":"object","required":["to"],"properties":{"to":{"type":["string","null"]},"mode":{"type":["string","null"],"enum":["on"]}}}`)},
			{Name: "large", Run: run, Input: json.RawMessage(`{"type":"object","properties":{"id":{"enum":[9007199254740992]}}}`)},
			{Name: "none", Run: run},
		}
	})
	// What the tool gets is what was checked: a left out argument is not there, and none is there twice.
	for _, c := range []struct{ tool, arguments, want string }{
		{"closed", `{"n":1,"repo":"a"}`, ""},
		{"closed", `{"any":[1],"at":{},"free":null,"maybe":null,"n":1,"on":false,"ratio":1.5,"repo":"<&>","sort":"asc","tags":[]}`, ""},
		{"closed", `{"repo":"a","n":1e3,"ratio":null,"on":null,"sort":{"a":[1.0]}}`, `{"n":1000,"repo":"a","sort":{"a":[1]}}`},
		{"closed", `{"repo":"a","n":-3.0,"sort":2.0}`, `{"n":-3,"repo":"a","sort":2}`},
		{"closed", `{"repo":"a","n":1200E-2}`, `{"n":12,"repo":"a"}`},
		{"closed", `{"repo":"a","n":0.5e+1}`, `{"n":5,"repo":"a"}`},
		{"closed", `{"repo":"a","n":-0.0}`, `{"n":0,"repo":"a"}`},
		{"closed", `{"repo":"a","n":0e99999999999999999999}`, `{"n":0,"repo":"a"}`},
		{"closed", `{"repo":"a","n":9223372036854775807.0}`, `{"n":9223372036854775807,"repo":"a"}`},
		{"closed", `{"repo":"a","n":-1e18}`, `{"n":-1000000000000000000,"repo":"a"}`},
		{"closed", `{"n":1e19,"repo":"a"}`, ""}, // 20 digits
		{"closed", `{"n":` + strings.Repeat("7", 400) + `,"repo":"a"}`, ""},
		{"closed", `{"n":1e99999999999999999999,"repo":"a"}`, ""},
		{"closed", `{"n":9007199254740993,"repo":"a"}`, ""},
		{"closed", `{"n":1e300,"repo":"a"}`, ""},
		{"nullable", `{"to":null}`, ""},
		{"open", `{"other":1}`, ""},
		{"open", `{"mode":"read"}`, ""},
		{"open", `{"mode":"write","mode":"read"}`, `{"mode":"read"}`},
		{"open", `{"filter":{"by":{"night":1},"by":{}}}`, `{"filter":{"by":{}}}`}, // a struct would keep night
		{"open", `{"step":2}`, ""},                                                // not the 2.0 of the schema, which an int refuses
		{"open", `{"step":1000.0}`, `{"step":1000}`},
		{"mode", `{"mode":"write","mode":null}`, `{}`}, // a struct would keep write past the null
		{"mode", `{"id":"1.0"}`, ""},
		{"mode", `{"id":true}`, ""},
		{"mode", `{"id":1.0}`, `{"id":1}`},
		{"pattern", `{"x-a":1}`, ""},
		{"large", `{"id":9007199254740992}`, ""},
		{"none", `{}`, ""},
		{"none", `null`, `{}`},
	} {
		if c.want == "" {
			c.want = c.arguments
		}
		got = "the tool did not run"
		result := read(t, ask(e, "tools/call", c.tool, `"name":"`+c.tool+`","arguments":`+c.arguments)).Result
		if result["isError"] != false || got != c.want {
			t.Errorf("%s %s: %v, the tool got %s, want %s", c.tool, c.arguments, result, got, c.want)
		}
	}
	for _, c := range []struct{ tool, arguments, reason string }{
		{"nullable", `{"to":null,"mode":null}`, `argument mode must be one of "on"`},
		{"nullable", `{}`, "argument to is required"},
		{"closed", `{}`, "arguments repo, n are required"},
		{"closed", `{"repo":"a"}`, "argument n is required"},
		{"closed", `{"repo":null,"n":1}`, "argument repo is required"},
		{"closed", `{"repo":5,"n":1}`, "argument repo must be a string"},
		{"closed", `{"repo":"a","n":1.5}`, "argument n must be an integer"},
		{"closed", `{"repo":"a","n":"1"}`, "argument n must be an integer"},
		{"closed", `{"repo":"a","n":4503599627370497.5}`, "argument n must be an integer"}, // a float64 rounds both
		{"closed", `{"repo":"a","n":0.99999999999999999999}`, "argument n must be an integer"},
		{"closed", `{"repo":"a","n":10e-2}`, "argument n must be an integer"},
		{"closed", `{"repo":"a","n":` + strings.Repeat("7", 401) + `}`, "argument n must be an integer"},
		{"closed", `{"repo":"a","n":1e-99999999999999999999}`, "argument n must be an integer"},
		{"closed", `{"repo":"a","n":1,"ratio":"x"}`, "argument ratio must be a number"},
		{"closed", `{"repo":"a","n":1,"on":0}`, "argument on must be true or false"},
		{"closed", `{"repo":"a","n":1,"tags":{}}`, "argument tags must be an array"},
		{"closed", `{"repo":"a","n":1,"at":[]}`, "argument at must be an object"},
		{"closed", `{"repo":"a","n":1,"maybe":1}`, "argument maybe must be a string or null"},
		{"closed", `{"repo":"a","n":1,"sort":"desc"}`, `argument sort must be one of "asc", 2, {"a":[1]}`},
		{"closed", `{"repo":"a","n":1,"branch":"x"}`, `unknown argument "branch"; this tool takes any, at, free, maybe, n, on, ratio, repo, sort, tags`},
		{"closed", `{"repo":"a","n":1,"Repo":"b"}`, `unknown argument "Repo"`},
		{"open", `{"mode":"write"}`, "argument mode must be one of"},
		{"open", `{"mode":"read","Mode":"write"}`, `unknown argument "Mode"`}, // a struct would take it for mode
		{"open", `{"mode":"read","mode":"write"}`, "argument mode must be one of"},
		{"large", `{"id":9007199254740993}`, "argument id must be one of 9007199254740992"},
		{"none", `{"a":1}`, `unknown argument "a"; this tool takes none`},
		{"none", `{"` + strings.Repeat("a", 65) + `":1}`, `unknown argument "` + strings.Repeat("a", 64) + `"; this`},
	} {
		got = "the tool did not run"
		result := read(t, ask(e, "tools/call", c.tool, `"name":"`+c.tool+`","arguments":`+c.arguments)).Result
		said := result["content"].([]any)[0].(map[string]any)["text"].(string)
		if result["isError"] != true || !strings.HasPrefix(said, c.reason) || got != "the tool did not run" {
			t.Errorf("%s %s: the model reads %q, want %q; the tool got %s", c.tool, c.arguments, said, c.reason, got)
		}
	}
}

// TestLargeArgument holds that an argument is decoded once, and not for every word of an enum: 21 s when it was.
func TestLargeArgument(t *testing.T) {
	words := make([]any, 250)
	for i := range words {
		words[i] = i
	}
	e := endpoint(t, func(c *mcp.Config) {
		c.Tools = []mcp.Tool{{Name: "t", Input: mcp.Object(map[string]any{"a": map[string]any{"enum": words}}), Run: tools()[1].Run}}
	})
	began := time.Now()
	w := earlier(e, "2025-11-25", "tools/call", `{"name":"t","arguments":{"a":[`+strings.Repeat("0,", 500_000)+`0]}}`)
	if took := time.Since(began); took > 5*time.Second || !strings.Contains(w.Body.String(), "must be one of") {
		t.Errorf("a call of 1 MB took %s: %.100s", took, w.Body)
	}
}

func TestFunc(t *testing.T) {
	type place struct {
		At struct {
			Line int `json:"line"`
		} `json:"at"`
		Seen map[string]int `json:"seen"`
	}
	run := mcp.Func(func(_ context.Context, in place) (int, error) { return in.At.Line, nil })
	if out, err := run(t.Context(), json.RawMessage(`{"at":{"line":4}}`)); err != nil || out != 4 {
		t.Errorf("Func: %v, %v", out, err)
	}
	for arguments, want := range map[string]string{
		`{"at":{"line":"4"}}`: "argument at.line does not fit: it is of the type string",
		// What the client wrote is repeated in part.
		`{"at":{"line":` + strings.Repeat("7", 90) + `}}`:   "argument at.line does not fit: it is of the type number " + strings.Repeat("7", 57),
		`{"seen":{"` + strings.Repeat("k", 90) + `":true}}`: "argument seen." + strings.Repeat("k", 59) + " does not fit: it is of the type bool",
		`[]`: "the arguments do not fit this tool",
		`{`:  "the arguments do not fit this tool",
	} {
		if _, err := run(t.Context(), json.RawMessage(arguments)); err == nil || err.Error() != want {
			t.Errorf("Func of %s: %v, want %s", arguments, err, want)
		}
	}
}

func TestErrorf(t *testing.T) {
	cause := errors.New("cause")
	if err := fmt.Errorf("around: %w", mcp.Errorf("said: %w", cause)); !errors.Is(err, cause) {
		t.Error("the cause of an Errorf is lost")
	}
}

func TestResults(t *testing.T) {
	var out any
	var fail error
	var seen mcp.Observation
	e := endpoint(t, func(c *mcp.Config) {
		c.Tools = []mcp.Tool{{Name: "t", Run: func(context.Context, json.RawMessage) (any, error) { return out, fail }}}
		c.Observe = func(_ context.Context, o mcp.Observation) { seen = o }
	})
	picture := mcp.Image([]byte{1, 2}, "image/png")
	for _, c := range []struct {
		name          string
		out           any
		fail          error
		fields        string
		beforeModern  string // the same for an earlier revision, when it differs
		reason, cause string
	}{
		{name: "nothing", fields: `"content":[],"isError":false`},
		{name: "a text", out: "<b> & 'c'", fields: `"content":[{"type":"text","text":"<b> & 'c'"}],"isError":false`},
		{name: "an object", out: struct {
			A string `json:"a"`
		}{"<&>"}, fields: `"content":[{"type":"text","text":"{\"a\":\"<&>\"}"}],"structuredContent":{"a":"<&>"},"isError":false`},
		{
			name: "a list", out: []int{1, 2}, fields: `"content":[{"type":"text","text":"[1,2]"}],"structuredContent":[1,2],"isError":false`,
			beforeModern: `"content":[{"type":"text","text":"[1,2]"}],"isError":false`,
		},
		{name: "an item", out: mcp.Text("x"), fields: `"content":[{"type":"text","text":"x"}],"isError":false`},
		{name: "items", out: []mcp.Content{mcp.Text("x"), picture}, fields: `"content":[{"type":"text","text":"x"},{"type":"image","data":"AQI=","mimeType":"image/png"}],"isError":false`},
		{name: "a picture", out: mcp.Result{Content: []mcp.Content{picture}}, fields: `"content":[{"type":"image","data":"AQI=","mimeType":"image/png"}],"isError":false`},
		{
			name: "a picture and a value", out: &mcp.Result{Content: []mcp.Content{mcp.Text("see"), picture}, Structured: map[string]int{"n": 1}},
			fields: `"content":[{"type":"text","text":"see"},{"type":"image","data":"AQI=","mimeType":"image/png"}],"structuredContent":{"n":1},"isError":false`,
		},
		{name: "no Result", out: (*mcp.Result)(nil), fields: `"content":[],"isError":false`},
		{name: "a told error", fail: mcp.Errorf("no branch %q", "x"), fields: `"content":[{"type":"text","text":"no branch \"x\""}],"isError":true`, reason: `no branch "x"`},
		// Only the text of Errorf is shown, not that of an error around it.
		{name: "a told error inside another", fail: fmt.Errorf("query at 10.0.0.7: %w", mcp.Errorf("no such person")), fields: `"content":[{"type":"text","text":"no such person"}],"isError":true`, reason: "no such person", cause: "query at 10.0.0.7: no such person"},
		{name: "another error", fail: errors.New("at 10.0.0.7"), fields: `"content":[{"type":"text","text":"internal error"}],"isError":true`, reason: "internal error", cause: "at 10.0.0.7"},
		{name: "a value that has no JSON", out: func() {}, fields: `"content":[{"type":"text","text":"internal error"}],"isError":true`, reason: "internal error", cause: "json: unsupported type: func()"},
	} {
		out, fail = c.out, c.fail
		wantResult(t, c.name, ask(e, "tools/call", "t", `"name":"t"`), `{`+c.fields+`,`+common+`}`)
		cause := ""
		if seen.Err != nil {
			cause = seen.Err.Error()
		}
		if seen.Tool != "t" || seen.Status != 200 || seen.Failed != (c.reason != "") || seen.Reason != c.reason || cause != c.cause {
			t.Errorf("%s: observed %+v; want the reason %q and the cause %q", c.name, seen, c.reason, c.cause)
		}
		if c.beforeModern == "" {
			c.beforeModern = c.fields
		}
		wantResult(t, c.name+" before 2026-07-28", earlier(e, "2025-06-18", "tools/call", `{"name":"t"}`), `{`+c.beforeModern+`}`)
	}
}

// TestHints holds that a client is told to expect whatever a tool does not promise.
func TestHints(t *testing.T) {
	for hints, want := range map[mcp.Hints]string{
		{}:                             `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":false,"openWorldHint":true}`,
		{ReadOnly: true}:               `{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":true}`,
		{Additive: true, Closed: true}: `{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":false}`,
		{Idempotent: true}:             `{"readOnlyHint":false,"destructiveHint":true,"idempotentHint":true,"openWorldHint":true}`,
	} {
		e := endpoint(t, func(c *mcp.Config) { c.Tools = []mcp.Tool{{Name: "t", Hints: &hints, Run: tools()[1].Run}} })
		listed := read(t, ask(e, "tools/list", "", "")).Result["tools"].([]any)[0].(map[string]any)["annotations"]
		if !reflect.DeepEqual(listed, value(t, want)) {
			t.Errorf("%+v is listed as %v, want %s", hints, listed, want)
		}
	}
}

func TestOutputSchema(t *testing.T) {
	e := endpoint(t, func(c *mcp.Config) {
		c.Tools[0].Output = mcp.Object(map[string]any{"greeting": map[string]any{"type": "string"}}, "greeting")
		c.Tools[1].Output = map[string]any{"type": "array"}
	})
	schemas := func(w *httptest.ResponseRecorder) (first, second any) {
		listed := read(t, w).Result["tools"].([]any)
		return listed[0].(map[string]any)["outputSchema"], listed[1].(map[string]any)["outputSchema"]
	}
	object := value(t, `{"type":"object","additionalProperties":false,"required":["greeting"],"properties":{"greeting":{"type":"string"}}}`)
	if a, b := schemas(ask(e, "tools/list", "", "")); !reflect.DeepEqual(a, object) || !reflect.DeepEqual(b, value(t, `{"type":"array"}`)) {
		t.Errorf("2026-07-28 lists the outputs %v and %v", a, b)
	}
	if a, b := schemas(earlier(e, "2025-11-25", "tools/list", `{}`)); !reflect.DeepEqual(a, object) || b != nil {
		t.Errorf("2025-11-25 lists the outputs %v and %v, want the object alone", a, b)
	}
}

func TestMaxBody(t *testing.T) {
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	e := endpoint(t, func(c *mcp.Config) { c.MaxBody = int64(len(body)) })
	wantResult(t, "a body of the limit", post(e, body, "MCP-Protocol-Version", "2025-11-25"), `{}`)
	wantError(t, "one byte more", post(e, body+" ", "MCP-Protocol-Version", "2025-11-25"), 413, -32600, "larger than 40 bytes")

	e = endpoint(t, nil)
	wantError(t, "more than 1 MiB", post(e, strings.Repeat(" ", 1<<20+1)), 413, -32600, "larger than 1048576 bytes")
	wantError(t, "1 MiB", post(e, strings.Repeat(" ", 1<<20)), 400, -32700, "parse error")
}

func TestLongEcho(t *testing.T) {
	for _, long := range []string{strings.Repeat("ü", 5000), "a" + strings.Repeat("ü", 5000)} {
		name := "=?base64?" + base64.StdEncoding.EncodeToString([]byte(long)) + "?="
		w := ask(endpoint(t, nil), "tools/call", name, `"name":"`+long+`"`)
		wantError(t, "a name of 10,000 bytes", w, 200, -32602, "Unknown tool: ")
		if w.Body.Len() > 600 || strings.Contains(w.Body.String(), "\ufffd") || strings.Contains(w.Body.String(), "\uFFFD") {
			t.Errorf("the answer to a name of 10,000 bytes has %d: %s", w.Body.Len(), w.Body)
		}
	}
}

func TestObserve(t *testing.T) {
	var seen []mcp.Observation
	var who []any
	e := endpoint(t, func(c *mcp.Config) {
		c.Auth = auth()
		c.Observe = func(ctx context.Context, o mcp.Observation) {
			seen, who = append(seen, o), append(who, ctx.Value(caller{}))
		}
	})
	as := []string{"Authorization", "Bearer reader"}
	ask(e, "tools/call", "greet", `"name":"greet","arguments":{"name":"Ada"}`, as...)
	ask(e, "tools/call", "nope", `"name":"nope"`, as...)
	ask(e, "tools/call", "greet", `"name":"greet","arguments":{"name":"crash"}`, as...)
	earlier(e, "2025-06-18", "ping", `{}`, as...)
	earlier(e, "-", "initialize", `{"protocolVersion":"2025-06-18"}`, as...)
	ask(e, "tools/list", "", "", "Origin", "https://evil.com")
	ask(e, "tools/list", "", "", append(as, "Mcp-Method", "x")...)
	earlier(e, "1999-01-01", "ping", `{}`, as...)
	earlier(e, "-", "ping", `{"_meta":{"io.modelcontextprotocol/protocolVersion":"`+strings.Repeat("9", 90)+`"}}`, as...)
	earlier(e, strings.Repeat("9", 90), "ping", `{`+meta+`}`, as...)
	earlier(e, "2025-06-18", strings.Repeat("m", 300), `{}`, as...)
	earlier(e, "2025-06-18", "ping", `{}`)
	want := []mcp.Observation{
		{Method: "tools/call", Tool: "greet", Version: modern, Status: 200},
		{Method: "tools/call", Version: modern, Status: 200, Code: -32602, Reason: "Unknown tool: nope"},
		{Method: "tools/call", Tool: "greet", Version: modern, Status: 200, Failed: true, Reason: "internal error"},
		{Method: "ping", Version: "2025-06-18", Status: 200},
		{Method: "initialize", Version: "2025-06-18", Status: 200},
		{Status: 403, Code: -32600, Reason: "this Origin is not allowed"},
		{Method: "tools/list", Version: modern, Status: 400, Code: -32020, Reason: "Header mismatch: the Mcp-Method header is repeated"},
		{Method: "ping", Version: "1999-01-01", Status: 400, Code: -32022, Reason: "Unsupported protocol version '1999-01-01'"},
		{Method: "ping", Version: strings.Repeat("9", 64), Status: 400, Code: -32020, Reason: "MCP-Protocol-Version header missing"},
		{Method: "ping", Version: strings.Repeat("9", 64), Status: 400, Code: -32020, Reason: "Header mismatch: MCP-Protocol-Version header value '" + strings.Repeat("9", 90) + "' does not match body value '2026-07-28'"},
		{Method: strings.Repeat("m", 256), Version: "2025-06-18", Status: 200, Code: -32601, Reason: ("Method not found: " + strings.Repeat("m", 300))[:256]},
		{Status: 401, Code: -32600, Reason: "sign in"},
	}
	if len(seen) != len(want) {
		t.Fatalf("%d observations, want %d", len(seen), len(want))
	}
	for i, o := range seen {
		if o.Took <= 0 {
			t.Errorf("%d took %s", i, o.Took)
		}
		if (o.Err != nil) != (i == 2) {
			t.Errorf("%d has the cause %v", i, o.Err)
		}
		if (who[i] == "rita") != (seen[i].Method != "") {
			t.Errorf("%d was observed under the caller %v", i, who[i])
		}
		o.Took, o.Err = 0, nil
		if !reflect.DeepEqual(o, want[i]) {
			t.Errorf("%d: observed %+v\nwant %+v", i, o, want[i])
		}
	}
}

// TestObserveVersion holds that an observation names the revision, also where the header does not.
func TestObserveVersion(t *testing.T) {
	var seen mcp.Observation
	watch := func(versions ...string) *mcp.Endpoint {
		return endpoint(t, func(c *mcp.Config) {
			c.Versions, c.Observe = versions, func(_ context.Context, o mcp.Observation) { seen = o }
		})
	}
	if earlier(watch("2025-03-26"), "-", "ping", `{}`); seen.Version != "2025-03-26" || seen.Status != 200 {
		t.Errorf("a request without the header: observed %+v, want 2025-03-26", seen)
	}
	if earlier(watch(modern), "-", "initialize", `{"protocolVersion":"2025-06-18"}`); seen.Version != "2025-06-18" || seen.Code != -32022 {
		t.Errorf("a handshake that is not served: observed %+v, want 2025-06-18 refused", seen)
	}
}

// TestUnobserved holds that a failure is in the log when nobody observes the endpoint, and an ordinary answer is not.
func TestUnobserved(t *testing.T) {
	var log strings.Builder
	before := slog.Default()
	defer slog.SetDefault(before)
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	e := endpoint(t, nil)
	ask(e, "tools/call", "greet", `"name":"greet","arguments":{"name":"nobody"}`)
	ask(e, "tools/call", "greet", `"name":"greet","arguments":{"name":"nowhere"}`)
	if log.Len() != 0 {
		t.Errorf("an error for the model was logged: %s", &log)
	}
	ask(e, "tools/call", "greet", `"name":"greet","arguments":{"name":"crash"}`)
	if got := log.String(); !strings.Contains(got, "level=ERROR") || !strings.Contains(got, "tool=greet") || !strings.Contains(got, "10.0.0.7") {
		t.Errorf("the log has %q, want the failure of greet and its cause", got)
	}
}

// TestUnobservedCauses holds that the log gets what the client was not told, and not what a client brings about.
func TestUnobservedCauses(t *testing.T) {
	var log strings.Builder
	before := slog.Default()
	defer slog.SetDefault(before)
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	var fault error
	e := endpoint(t, func(c *mcp.Config) {
		c.Auth.Check = func(r *http.Request) (context.Context, mcp.Grant, error) { return r.Context(), nil, fault }
		c.Tools = []mcp.Tool{
			{Name: "wait", Run: func(ctx context.Context, _ json.RawMessage) (any, error) {
				return nil, fmt.Errorf("db1: %w", ctx.Err())
			}},
			{Name: "stop", Run: func(context.Context, json.RawMessage) (any, error) { return nil, context.Canceled }},
			{Name: "fail", Run: func(context.Context, json.RawMessage) (any, error) { return nil, errors.New("db1 is full") }},
			{Name: "tell", Run: func(context.Context, json.RawMessage) (any, error) {
				return nil, fmt.Errorf("db1: %w", mcp.Errorf("try later"))
			}},
		}
	})
	left, leave := context.WithCancel(t.Context())
	leave()
	for _, c := range []struct {
		name, tool string
		ctx        context.Context
		body       io.Reader // instead of a call
		fault      error
		logged     string
	}{
		{"a client that left", "wait", left, nil, nil, ""},
		{"a failure after the client left", "fail", left, nil, nil, "db1 is full"},
		{"a tool that cancels its own work", "stop", t.Context(), nil, nil, "context canceled"},
		{"a tool that runs out of time", "wait", expired(t), nil, nil, "db1: context deadline exceeded"},
		{"an error for the model", "tell", t.Context(), nil, nil, ""},
		{"a body that ends early", "", t.Context(), io.MultiReader(strings.NewReader("{"), iotest.ErrReader(io.ErrUnexpectedEOF)), nil, ""},
		{"a refusal", "fail", t.Context(), nil, fmt.Errorf("db1: %w", mcp.Denied{Reason: "sign in"}), ""},
		{"a Check that writes for a model", "fail", t.Context(), nil, fmt.Errorf("db1: %w", mcp.Errorf("try later")), "db1: try later"},
	} {
		log.Reset()
		fault = c.fault
		if c.body == nil {
			c.body = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + c.tool + `"}}`)
		}
		r := httptest.NewRequestWithContext(c.ctx, http.MethodPost, "/mcp", c.body)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("MCP-Protocol-Version", "2025-11-25")
		e.ServeHTTP(httptest.NewRecorder(), r)
		if got := log.String(); (got != "") != (c.logged != "") || !strings.Contains(got, c.logged) {
			t.Errorf("%s: the log has %q, want %q", c.name, got, c.logged)
		}
	}
}

func expired(t *testing.T) context.Context {
	ctx, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	t.Cleanup(cancel)
	return ctx
}

// TestCutText holds that whoever observes gets the whole of a text that the client reads in part.
func TestCutText(t *testing.T) {
	long := strings.Repeat("a", 300)
	var seen mcp.Observation
	e := endpoint(t, func(c *mcp.Config) {
		c.Auth.Check = func(r *http.Request) (context.Context, mcp.Grant, error) {
			if mcp.BearerToken(r) == "" {
				return nil, nil, mcp.Denied{Reason: long}
			}
			return r.Context(), nil, nil
		}
		c.Observe = func(_ context.Context, o mcp.Observation) { seen = o }
		c.Modern.Methods = []mcp.Method{{Name: "x/long", Run: func(context.Context, json.RawMessage) (map[string]any, error) { return nil, mcp.Errorf("%s", long) }}}
	})
	for _, header := range []string{"-", "Bearer x"} {
		ask(e, "x/long", "", "", "Authorization", header)
		if seen.Reason != long[:256] || seen.Err == nil || seen.Err.Error() != long {
			t.Errorf("Authorization %s: observed the reason %q and the cause %v", header, seen.Reason, seen.Err)
		}
	}
}

// TestConfigIsCopied holds that a change to what New was given does not change the endpoint.
func TestConfigIsCopied(t *testing.T) {
	needs, method, asks, cache := []string{"write:people"}, []string{"write:people"}, []string{"openid"}, &mcp.Cache{For: time.Minute}
	e := endpoint(t, func(c *mcp.Config) {
		c.Auth, c.Tools = auth(), []mcp.Tool{{Name: "t", Scopes: needs, Run: tools()[1].Run}}
		c.Auth.Scopes = asks
		c.Modern.Methods = []mcp.Method{
			{Name: "skills/a", Scopes: method, Run: func(context.Context, json.RawMessage) (map[string]any, error) { return nil, nil }},
			{Name: "skills/b", Cache: cache, Run: func(context.Context, json.RawMessage) (map[string]any, error) { return nil, nil }},
		}
	})
	needs[0], method[0], asks[0], cache.For, cache.Public = "read:people", "read:people", "x", time.Hour, true
	reader := []string{"Authorization", "Bearer reader"}
	wantError(t, "the tool's scope", ask(e, "tools/call", "t", `"name":"t"`, reader...), 403, -32600, "write:people")
	wantError(t, "the method's scope", ask(e, "skills/a", "", "", reader...), 403, -32600, "write:people")
	wantResult(t, "the method's cache", ask(e, "skills/b", "", "", reader...), `{"ttlMs":60000,"cacheScope":"private",`+common+`}`)
	if got := ask(e, "tools/list", "", "").Header().Get("WWW-Authenticate"); !strings.Contains(got, `scope="openid"`) {
		t.Errorf("WWW-Authenticate is %s, want the scope openid", got)
	}
}

func TestNewViolation(t *testing.T) {
	run := tools()[1].Run
	method := func(context.Context, json.RawMessage) (map[string]any, error) { return nil, nil }
	input := func(schema string) func(*mcp.Config) {
		return func(c *mcp.Config) { c.Tools[0].Input = json.RawMessage(schema) }
	}
	for _, c := range []struct {
		change func(*mcp.Config)
		reason string
	}{
		{func(c *mcp.Config) { c.Name = "" }, "needs a Name and a Version"},
		{func(c *mcp.Config) { c.Version = "" }, "needs a Name and a Version"},
		{func(c *mcp.Config) { c.Tools = nil }, "has no tool"},
		{func(c *mcp.Config) { c.MaxBody = -1 }, "MaxBody"},
		{func(c *mcp.Config) { c.Versions = []string{modern, "2024-11-05"} }, `"2024-11-05"`},
		{func(c *mcp.Config) { c.Origins = []string{"*"} }, `origin "*"`},
		{func(c *mcp.Config) { c.Origins = []string{"https://*.example.com"} }, "origin"},
		{func(c *mcp.Config) { c.Origins = []string{"example.com"} }, "origin"},
		{func(c *mcp.Config) { c.Origins = []string{"https://example.com/"} }, "origin"},
		{func(c *mcp.Config) { c.Origins = []string{"null"} }, "origin"},
		{func(c *mcp.Config) { c.Hosts = []string{"https://example.com"} }, "host"},
		{func(c *mcp.Config) { c.Hosts = []string{"example.com:443"} }, "host"},
		{func(c *mcp.Config) { c.Hosts = []string{""} }, "host"},
		{func(c *mcp.Config) { c.Auth.Scopes = []string{"a"} }, "Auth has no Check"},
		{func(c *mcp.Config) { c.Auth.MissingScopeToModel = true }, "Auth has no Check"},
		{func(c *mcp.Config) { c.Auth = auth(); c.Auth.Metadata = "/.well-known/x" }, "Auth.Metadata"},
		{func(c *mcp.Config) { c.Auth = auth(); c.Auth.Metadata = `https://example.com/"x` }, "Auth.Metadata"},
		{func(c *mcp.Config) { c.Auth = auth(); c.Auth.Scopes = []string{"a b"} }, `"a b" is not a scope`},
		{func(c *mcp.Config) { c.Tools[0].Scopes = []string{"a"} }, "tool greet needs a scope"},
		{func(c *mcp.Config) { c.Auth = auth(); c.Tools[0].Scopes = []string{""} }, "is not a scope"},
		{func(c *mcp.Config) { c.Tools[0].Name = "" }, "the name must be"},
		{func(c *mcp.Config) { c.Tools[0].Name = "say hello" }, "the name must be"},
		{func(c *mcp.Config) { c.Tools[0].Name = strings.Repeat("a", 129) }, "the name must be"},
		{func(c *mcp.Config) { c.Tools[1].Name = "greet" }, "tool greet is there twice"},
		{func(c *mcp.Config) { c.Tools[0].Run = nil }, "tool greet has no Run"},
		{func(c *mcp.Config) { c.Tools[0].Input = make(chan int) }, "tool greet: Input does not encode"},
		{func(c *mcp.Config) { c.Tools[0].Output = "x" }, "Output is not a JSON Schema"},
		{input(`{"type":"array"}`), "tool greet: Input is not a JSON Schema"},
		{input(`{"properties":{}}`), "Input is not a JSON Schema"},
		{input(`null`), "Input is not a JSON Schema"},
		{input(`{"type":"object","required":"a"}`), "a required that is not"},
		{input(`{"type":"object","properties":[]}`), "properties that are not an object"},
		{input(`{"type":"object","properties":{"a":1}}`), "property a: is not a schema"},
		{input(`{"type":"object","properties":{"a":{"type":"strng"}}}`), `"strng" is not a type`},
		{input(`{"type":"object","properties":{"a":{"type":[]}}}`), "its type is neither"},
		{input(`{"type":"object","properties":{"a":{"enum":"b"}}}`), "its enum is not a list"},
		{input(`{"type":"object","required":["b"],"additionalProperties":false,"properties":{"a":{}}}`), `requires "b"`},
		{input(`{"type":"object","properties":{"a":{"anyOf":[{"type":"string","x-mcp-header":"Region"}]}}}`), "x-mcp-header"},
		{func(c *mcp.Config) { c.Modern.Capabilities = map[string]any{"tools": 1} }, "may not hold tools"},
		{func(c *mcp.Config) { c.Modern.Capabilities = map[string]any{"x": make(chan int)} }, "unsupported type"},
		{func(c *mcp.Config) { c.Modern.Methods = []mcp.Method{{Name: "tools/list", Run: method}} }, "the endpoint's own"},
		{func(c *mcp.Config) { c.Modern.Methods = []mcp.Method{{Name: "a/b"}} }, "needs a Name and a Run"},
		{func(c *mcp.Config) { c.Modern.Methods = []mcp.Method{{Run: method}} }, "needs a Name and a Run"},
		{func(c *mcp.Config) {
			c.Modern.Methods = []mcp.Method{{Name: "a", Run: method}, {Name: "a", Run: method}}
		}, "method a is there twice"},
		{func(c *mcp.Config) { c.Modern.Methods = []mcp.Method{{Name: "a", Run: method, Scopes: []string{"x"}}} }, "method a needs a scope"},
	} {
		changed := config()
		c.change(&changed)
		if e, err := mcp.New(changed); err == nil || e != nil || !strings.HasPrefix(err.Error(), "mcp: ") || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("New: %v, want an error with %q", err, c.reason)
		}
	}
	// A property may have the name of the annotation, and a schema need not name its properties.
	for _, schema := range []string{`{"type":"object","properties":{"x-mcp-header":{"type":"string"}}}`, `{"type":"object","required":["b"]}`} {
		c := config()
		input(schema)(&c)
		if _, err := mcp.New(c); err != nil {
			t.Errorf("New with %s: %v", schema, err)
		}
	}
	// Methods alone make an endpoint, which then says nothing of tools.
	e, err := mcp.New(mcp.Config{Name: "n", Version: "1", Modern: mcp.Modern{Methods: []mcp.Method{{Name: "a/b", Run: method}}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, ask(e, "server/discover", "", "")).Result["capabilities"]; !reflect.DeepEqual(got, map[string]any{}) {
		t.Errorf("the capabilities without a tool are %v", got)
	}
	wantError(t, "tools/list without a tool", ask(e, "tools/list", "", ""), 404, -32601, "Method not found")
	_ = run
}

// TestLeaving holds that the context of a call ends when its client leaves.
func TestLeaving(t *testing.T) {
	started, ended := make(chan struct{}), make(chan error, 1)
	e := endpoint(t, func(c *mcp.Config) {
		c.Tools = []mcp.Tool{{Name: "wait", Run: func(ctx context.Context, _ json.RawMessage) (any, error) {
			close(started)
			select {
			case <-ctx.Done():
				ended <- nil
			case <-time.After(10 * time.Second):
				ended <- errors.New("the call went on")
			}
			return nil, ctx.Err()
		}}}
		c.Observe = func(context.Context, mcp.Observation) {}
	})
	s := httptest.NewServer(e)
	defer s.Close()
	ctx, leave := context.WithCancel(t.Context())
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"wait"}}`))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("MCP-Protocol-Version", "2025-11-25")
	go func() {
		<-started
		leave()
	}()
	if resp, err := http.DefaultClient.Do(r); err == nil {
		_ = resp.Body.Close()
		t.Error("the client got an answer")
	}
	if err := <-ended; err != nil {
		t.Error(err)
	}
}

func TestConcurrentCalls(t *testing.T) {
	e := endpoint(t, func(c *mcp.Config) { c.Auth, c.Tools = auth(), append(scopedTools(), tools()...) })
	var all sync.WaitGroup
	for i := range 40 {
		all.Go(func() {
			token, who := "reader", "rita"
			if i%2 == 1 {
				token, who = "writer", "will"
			}
			w := ask(e, "tools/call", "whoami", `"name":"whoami"`, "Authorization", "Bearer "+token)
			if !strings.Contains(w.Body.String(), who) {
				t.Errorf("%s: %s", token, w.Body)
			}
			ask(e, "server/discover", "", "", "Authorization", "Bearer "+token)
		})
	}
	all.Wait()
}
