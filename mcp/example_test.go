// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/mcp"
)

// say sends one message of revision 2025-11-25, whose requests are the shorter ones, and prints the answer.
func say(h http.Handler, token, message string) {
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(message))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("MCP-Protocol-Version", "2025-11-25")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	fmt.Print(w.Code, " ", w.Body)
}

type city struct {
	Name string `json:"name"`
}

type forecast struct {
	Celsius int `json:"celsius"`
}

func lookUp(_ context.Context, in city) (forecast, error) {
	if in.Name != "Oslo" {
		return forecast{}, mcp.Errorf("there is no station in %s; try Oslo", in.Name)
	}
	return forecast{Celsius: -4}, nil
}

func Example() {
	endpoint, err := mcp.New(mcp.Config{
		Name: "weather", Version: "1.0.0",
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
	mux := http.NewServeMux()
	mux.Handle("/mcp", endpoint)

	say(mux, "", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"forecast","arguments":{"name":"Oslo"}}}`)
	say(mux, "", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"forecast","arguments":{"name":"Rome"}}}`)
	say(mux, "", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"forecast","arguments":{"town":"Oslo"}}}`)
	// Output:
	// 200 {"jsonrpc":"2.0","id":1,"result":{"content":[{"text":"{\"celsius\":-4}","type":"text"}],"isError":false,"structuredContent":{"celsius":-4}}}
	// 200 {"jsonrpc":"2.0","id":2,"result":{"content":[{"text":"there is no station in Rome; try Oslo","type":"text"}],"isError":true}}
	// 200 {"jsonrpc":"2.0","id":3,"result":{"content":[{"text":"argument name is required","type":"text"}],"isError":true}}
}

type member struct{}

// Callers sign in with a token of the application, and a tool can need a scope. The endpoint is a handler of an Echo.
func ExampleAuth() {
	endpoint, err := mcp.New(mcp.Config{
		Name: "notes", Version: "1.0.0",
		Auth: mcp.Auth{
			Metadata: "https://notes.example.com/.well-known/oauth-protected-resource/mcp",
			Scopes:   []string{"notes:read"},
			Check: func(r *http.Request) (context.Context, mcp.Grant, error) {
				switch mcp.BearerToken(r) {
				case "":
					return nil, nil, mcp.Denied{Reason: "sign in first"}
				case "ada's": // look the token up here
					return context.WithValue(r.Context(), member{}, "Ada"), mcp.Scopes("notes:read"), nil
				}
				return nil, nil, mcp.Denied{Code: "invalid_token", Reason: "the token is wrong or expired"}
			},
		},
		Tools: []mcp.Tool{
			{Name: "count", Scopes: []string{"notes:read"}, Run: func(ctx context.Context, _ json.RawMessage) (any, error) {
				return fmt.Sprintf("%s has 3 notes", ctx.Value(member{})), nil
			}},
			{Name: "erase", Scopes: []string{"notes:write"}, Run: func(context.Context, json.RawMessage) (any, error) {
				return "gone", nil
			}},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	e := echo.New()
	e.Any("/mcp", echo.WrapHandler(endpoint))

	say(e, "", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"count"}}`)
	say(e, "ada's", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"count"}}`)
	say(e, "ada's", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"erase"}}`)
	// Output:
	// 401 {"jsonrpc":"2.0","error":{"code":-32600,"message":"sign in first"}}
	// 200 {"jsonrpc":"2.0","id":2,"result":{"content":[{"text":"Ada has 3 notes","type":"text"}],"isError":false}}
	// 403 {"jsonrpc":"2.0","id":3,"error":{"code":-32600,"message":"erase needs the scope notes:write, which this sign-in does not have"}}
}
