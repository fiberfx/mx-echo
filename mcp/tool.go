// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"code.jonnify.com/mx-echo/v7/internal/jsonrpc"
)

// Tool is one tool that a model may call.
type Tool struct {
	// Name is what the model calls: letters, digits, '_', '-' and '.', 128 at most.
	Name string
	// Title is the name a person sees. Description tells the model what the tool does and when to use it.
	Title, Description string
	// Input is the JSON Schema of the arguments, an object, as anything that encodes to it: what Object returns, or a
	// json.RawMessage. A nil Input takes no arguments. The endpoint checks the first level before the tool runs: the
	// required arguments, the names when additionalProperties is false, and each argument's type and enum. What lies
	// deeper is the tool's to check. An argument that is null counts as left out, unless its type allows null. An
	// integer has 400 characters at most.
	Input any
	// Output is the JSON Schema of the result, or nil. The tool must keep to it: nothing here checks that it does.
	Output any
	// Scopes are those a caller needs, all of them. Auth.Check says who holds them. tools/list shows the tool to every
	// caller, also to one who lacks them.
	Scopes []string
	// Hints say what a call may do. Without them a client must expect that it deletes things, and asks the person or
	// refuses.
	Hints *Hints
	// Run answers a call, whose arguments are a JSON object without those left out; Func makes one from a function that
	// takes a struct. A string answers as text, a Content, a list of them and a Result as themselves, and any other
	// value as JSON. An error made by Errorf is for the model to read; of any other it learns only that something
	// failed. The context ends when the client leaves.
	Run func(ctx context.Context, arguments json.RawMessage) (any, error)
}

// Hints are what a client may expect of a tool. They are advice, which the client may choose not to trust. Each one
// promises something, and what is not promised a client must expect.
type Hints struct {
	ReadOnly   bool // changes nothing; it is then Additive and Idempotent too
	Additive   bool // may add, but deletes and overwrites nothing
	Idempotent bool // the same call again changes nothing more
	Closed     bool // stays within this server, unlike a search of the web
}

// Result is a tool's result in full, for one that is neither a text nor a single value.
type Result struct {
	Content    []Content
	Structured any // the value for programs, or nil
}

// Content is one item of a result, as MCP writes it: its "type" and the members of that type. Text and Image make the
// common ones.
type Content map[string]any

// Text is an item of text.
func Text(s string) Content { return Content{"type": "text", "text": s} }

// Image is a picture of a type such as "image/png".
func Image(data []byte, mimeType string) Content {
	return Content{"type": "image", "data": base64.StdEncoding.EncodeToString(data), "mimeType": mimeType}
}

// Object is the JSON Schema of an object with these properties and no others.
func Object(properties map[string]any, required ...string) map[string]any {
	if properties == nil {
		properties = map[string]any{} // some model providers refuse a tool whose schema names no properties
	}
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// Func makes a Tool.Run of a function that takes the arguments as a struct with json tags. Arguments that do not fit
// the struct are answered to the model.
func Func[In, Out any](f func(ctx context.Context, in In) (Out, error)) func(context.Context, json.RawMessage) (any, error) {
	return func(ctx context.Context, arguments json.RawMessage) (any, error) {
		var in In
		if err := json.Unmarshal(arguments, &in); err != nil {
			if kind, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && kind.Field != "" {
				return nil, Errorf("argument %s does not fit: it is of the type %s", clip(kind.Field, 64), clip(kind.Value, 64))
			}
			return nil, Errorf("the arguments do not fit this tool")
		}
		return f(ctx, in)
	}
}

// Errorf returns an error whose text is written for the caller: the model reads it as the tool's result and can try
// again. The arguments are those of fmt.Errorf.
func Errorf(format string, args ...any) error { return &toldError{fmt.Errorf(format, args...)} }

type toldError struct{ err error }

func (e *toldError) Error() string { return e.err.Error() }
func (e *toldError) Unwrap() error { return e.err }

// told is what err tells the client, and err itself when it says more than that. ok is false for an error that no
// Errorf made.
func told(err error) (said string, rest error, ok bool) {
	t, ok := errors.AsType[*toldError](err)
	if !ok {
		return "", err, false
	}
	if said = t.Error(); said == err.Error() {
		err = nil
	}
	return said, err, true
}

// tool is a Tool with its schema read.
type tool struct {
	Tool
	input  schema
	output json.RawMessage
}

func compile(t Tool) (*tool, error) {
	if t.Name == "" || len(t.Name) > 128 || strings.ContainsFunc(t.Name, func(c rune) bool { return !nameRune(c) }) {
		return nil, fmt.Errorf("tool %q: the name must be 1 to 128 letters, digits, '_', '-' and '.'", t.Name)
	}
	if t.Run == nil {
		return nil, fmt.Errorf("tool %s has no Run", t.Name)
	}
	input, err := readSchema(t.Input)
	if err != nil {
		return nil, fmt.Errorf("tool %s: Input %w", t.Name, err)
	}
	t.Scopes = slices.Clone(t.Scopes)
	c := &tool{Tool: t, input: input}
	if t.Output != nil {
		if c.output, err = json.Marshal(t.Output); err != nil || members(c.output) == nil {
			return nil, fmt.Errorf("tool %s: Output is not a JSON Schema", t.Name)
		}
	}
	return c, nil
}

func nameRune(c rune) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c == '-' || c == '.'
}

// listing is the tool as tools/list gives it.
func (t *tool) listing(modern bool) map[string]any {
	l := map[string]any{"name": t.Name, "inputSchema": t.input.raw}
	if t.Title != "" {
		l["title"] = t.Title
	}
	if t.Description != "" {
		l["description"] = t.Description
	}
	// Before 2026-07-28 a structured result could only be an object.
	if kind, _ := text(members(t.output)["type"]); t.output != nil && (modern || kind == "object") {
		l["outputSchema"] = t.output
	}
	if h := t.Hints; h != nil {
		l["annotations"] = map[string]any{
			"readOnlyHint": h.ReadOnly, "destructiveHint": !h.ReadOnly && !h.Additive,
			"idempotentHint": h.ReadOnly || h.Idempotent, "openWorldHint": !h.Closed,
		}
	}
	return l
}

// call answers tools/call.
func (e *Endpoint) call(ctx context.Context, grant Grant, q request, o *Observation) reply {
	name, ok := text(q.params["name"])
	if !ok {
		return refuse(http.StatusOK, q.ID, jsonrpc.InvalidParams, "tools/call needs the name of a tool")
	}
	t := e.tools[name]
	if t == nil {
		return refuse(http.StatusOK, q.ID, jsonrpc.InvalidParams, "Unknown tool: "+name)
	}
	o.Tool = name
	arguments := members(q.params["arguments"])
	if arguments == nil && !absent(q.params["arguments"]) {
		return refuse(http.StatusOK, q.ID, jsonrpc.InvalidParams, "arguments must be an object")
	}

	var out any
	var err error
	if lacking := grant.lacking(t.Scopes); lacking != nil {
		if !e.config.Auth.MissingScopeToModel {
			return e.config.Auth.insufficient(q.ID, name, t.Scopes, lacking)
		}
		err = Errorf("%s", missingScope(name, lacking))
	} else if err = t.input.check(arguments); err == nil {
		out, err = t.Run(ctx, encode(arguments))
	}
	fields := result(out, err, q.modern, o)
	if q.modern {
		fields = e.complete(fields, nil)
	}
	return reply{status: http.StatusOK, id: q.ID, result: fields}
}

// result writes what a tool returned as the fields of a result.
func result(out any, err error, modern bool, o *Observation) map[string]any {
	var full Result
	if err == nil {
		full, err = resultOf(out)
	}
	if err != nil {
		o.Failed, o.Reason = true, internalError
		said, rest, ok := told(err)
		if o.Err = rest; ok {
			o.Reason = said
		}
		return map[string]any{"content": []Content{Text(o.Reason)}, "isError": true}
	}
	fields := map[string]any{"content": full.Content, "isError": false}
	if structured, _ := full.Structured.(json.RawMessage); structured != nil && (modern || structured[0] == '{') {
		fields["structuredContent"] = structured
	}
	return fields
}

// resultOf reads a tool's answer. The Structured of what it returns is a json.RawMessage or nil.
func resultOf(out any) (Result, error) {
	full := Result{Content: []Content{}}
	switch v := out.(type) {
	case nil:
		return full, nil
	case string:
		full.Content = append(full.Content, Text(v))
		return full, nil
	case Content:
		full.Content = append(full.Content, v)
		return full, nil
	case []Content:
		full.Content = append(full.Content, v...)
		return full, nil
	case *Result:
		if v == nil {
			return full, nil
		}
		return resultOf(*v)
	case Result:
		full.Content = append(full.Content, v.Content...)
		out = v.Structured
	}
	if out == nil {
		return full, nil
	}
	raw, err := plain(out)
	if err != nil {
		return Result{}, err
	}
	full.Structured = raw
	if len(full.Content) == 0 {
		full.Content = append(full.Content, Text(string(raw)))
	}
	return full, nil
}

// plain encodes v without the escapes that make JSON safe inside a web page: the model reads the text as it is.
func plain(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}
