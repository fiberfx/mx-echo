// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// schema is the JSON Schema of a tool's arguments, with what the endpoint checks of it.
type schema struct {
	raw        json.RawMessage
	required   []string
	closed     bool // no other names than the properties'
	properties map[string]property
}

type property struct {
	types []string
	enum  []any             // each as normal decodes it
	texts []json.RawMessage // each as the schema writes it
	words string            // the texts in one line
}

// jsonTypes are the type names of JSON Schema, each with its article.
var jsonTypes = map[string]string{
	"string": "a string", "integer": "an integer", "number": "a number", "boolean": "true or false",
	"object": "an object", "array": "an array", "null": "null",
}

// readSchema reads the schema of an object. The errors it returns follow the word Input.
func readSchema(input any) (schema, error) {
	if input == nil {
		input = Object(nil)
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return schema{}, fmt.Errorf("does not encode: %w", err)
	}
	fields := members(raw)
	if kind, _ := text(fields["type"]); kind != "object" {
		return schema{}, errors.New(`is not a JSON Schema of the type "object"`)
	}
	if mirrors(raw) {
		return schema{}, errors.New("has x-mcp-header, which this endpoint does not serve")
	}
	s := schema{raw: raw, properties: map[string]property{}}
	if r := fields["required"]; r != nil && json.Unmarshal(r, &s.required) != nil {
		return schema{}, errors.New("has a required that is not a list of names")
	}
	s.closed = string(fields["additionalProperties"]) == "false" && fields["patternProperties"] == nil
	declared := members(fields["properties"])
	if declared == nil && fields["properties"] != nil {
		return schema{}, errors.New("has properties that are not an object")
	}
	for name, raw := range declared {
		if s.properties[name], err = readProperty(raw); err != nil {
			return schema{}, fmt.Errorf("property %s: %w", name, err)
		}
	}
	for _, name := range s.required {
		if _, ok := s.properties[name]; !ok && s.closed {
			return schema{}, fmt.Errorf("requires %q, which is not among its properties", name)
		}
	}
	return s, nil
}

func readProperty(raw json.RawMessage) (property, error) {
	if s := string(raw); s == "true" || s == "false" {
		return property{}, nil // a schema may be a boolean
	}
	fields := members(raw)
	if fields == nil {
		return property{}, errors.New("is not a schema")
	}
	var p property
	if kind := fields["type"]; kind != nil {
		if one, ok := text(kind); ok {
			p.types = []string{one}
		} else if json.Unmarshal(kind, &p.types) != nil || len(p.types) == 0 {
			return property{}, errors.New("its type is neither a name nor a list of names")
		}
		for _, name := range p.types {
			if jsonTypes[name] == "" {
				return property{}, fmt.Errorf("%q is not a type of JSON Schema", name)
			}
		}
	}
	if raw := fields["enum"]; raw != nil && json.Unmarshal(raw, &p.texts) != nil {
		return property{}, errors.New("its enum is not a list")
	}
	words := make([]string, len(p.texts))
	for i, one := range p.texts {
		p.enum, words[i] = append(p.enum, normal(one)), string(one)
	}
	p.words = strings.Join(words, ", ")
	return p, nil
}

// mirrors reports whether a schema asks clients to repeat an argument in a header, anywhere in it.
func mirrors(raw json.RawMessage) bool {
	for name, value := range members(raw) {
		if _, isText := text(value); name == "x-mcp-header" && isText || mirrors(value) {
			return true
		}
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return false
	}
	return slices.ContainsFunc(list, mirrors)
}

// check holds the arguments of a call to the first level of the schema. The error is for the model to read. A null
// stands for an argument that was left out, as models write it, unless the property may be null: check deletes it, so
// that the tool does not meet it. It writes 3.0 as 3 where an integer belongs, which a Go int would refuse, and a value
// of an enum as the schema has it, so that the tool meets what was compared.
func (s schema) check(arguments map[string]json.RawMessage) error {
	var missing []string
	for _, name := range s.required {
		if value, there := arguments[name]; !there || string(value) == "null" && !s.properties[name].takesNull() {
			missing = append(missing, name)
		}
	}
	if len(missing) == 1 {
		return Errorf("argument %s is required", missing[0])
	} else if len(missing) > 1 {
		return Errorf("arguments %s are required", strings.Join(missing, ", "))
	}
	for _, name := range slices.Sorted(maps.Keys(arguments)) {
		p, known := s.properties[name]
		if !known {
			if s.closed || s.nearly(name) {
				return Errorf("unknown argument %q; this tool takes %s", clip(name, 64), s.names())
			}
			continue
		}
		value := arguments[name]
		if string(value) == "null" && !p.takesNull() {
			delete(arguments, name)
			continue
		}
		value, err := p.check(name, value)
		if err != nil {
			return err
		}
		if slices.Contains(p.types, "integer") {
			value, _ = whole(value)
		}
		arguments[name] = value
	}
	return nil
}

// nearly reports whether name is a property's in other capitals: decoding into a struct would take it for that one,
// past the check.
func (s schema) nearly(name string) bool {
	for known := range s.properties {
		if strings.EqualFold(known, name) {
			return true
		}
	}
	return false
}

func (s schema) names() string {
	if len(s.properties) == 0 {
		return "none"
	}
	return strings.Join(slices.Sorted(maps.Keys(s.properties)), ", ")
}

func (p property) takesNull() bool {
	return len(p.types) == 0 || slices.Contains(p.types, "null")
}

// check returns the value as the tool gets it.
func (p property) check(name string, value json.RawMessage) (json.RawMessage, error) {
	if len(p.types) > 0 && !slices.ContainsFunc(p.types, func(kind string) bool { return isType(value, kind) }) {
		words := make([]string, len(p.types))
		for i, kind := range p.types {
			words[i] = jsonTypes[kind]
		}
		return nil, Errorf("argument %s must be %s", name, strings.Join(words, " or "))
	}
	if len(p.enum) == 0 {
		return value, nil
	}
	given := normal(value)
	i := slices.IndexFunc(p.enum, func(one any) bool { return reflect.DeepEqual(one, given) })
	if i < 0 {
		return nil, Errorf("argument %s must be one of %s", name, p.words)
	}
	allowed, _ := whole(p.texts[i]) // an int takes 2 and not the 2.0 of a schema
	return allowed, nil
}

// maxInteger is how many characters an integer has at most. The largest float64 has 309 digits, and a big.Int takes the
// square of the length to read: a second for a million digits.
const maxInteger = 400

// isType reports whether value, which is valid JSON, is of a type of JSON Schema. A number without a fraction is an
// integer however it is written.
func isType(value json.RawMessage, kind string) bool {
	switch value[0] {
	case '"':
		return kind == "string"
	case '{':
		return kind == "object"
	case '[':
		return kind == "array"
	case 't', 'f':
		return kind == "boolean"
	case 'n':
		return kind == "null"
	}
	if kind == "integer" {
		_, ok := whole(value)
		return ok && len(value) <= maxInteger
	}
	return kind == "number"
}

// whole reports whether value is a number without a fraction, such as 3, 3.0 or 1e2, and writes it in digits alone when
// 19 of them hold it, as they do any int64. It works on the digits: a float64 would round 4503599627370497.5. It returns
// any other value as it is.
func whole(value json.RawMessage) (json.RawMessage, bool) {
	if value[0] != '-' && (value[0] < '0' || value[0] > '9') {
		return value, false
	}
	number, sign := string(value), ""
	if number[0] == '-' {
		number, sign = number[1:], "-"
	}
	mantissa, power := number, 0
	if i := strings.IndexAny(number, "eE"); i >= 0 {
		var err error
		if power, err = strconv.Atoi(number[i+1:]); err != nil || power > 1<<30 || power < -1<<30 {
			power = 1 << 30 // farther than the digits of any request reach
			if number[i+1] == '-' {
				power = -power
			}
		}
		mantissa = number[:i]
	}
	left, right, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(left+right, "0")
	power -= len(right)
	power += len(digits)
	digits = strings.TrimRight(digits, "0")
	power -= len(digits)
	switch {
	case digits == "":
		return json.RawMessage("0"), true
	case power < 0:
		return value, false
	case len(digits)+power > 19:
		return value, true
	}
	return json.RawMessage(sign + digits + strings.Repeat("0", power)), true
}

// normal decodes a value so that two ways to write one number, such as 2 and 2.0, compare equal.
func normal(raw json.RawMessage) any {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	_ = d.Decode(&v) // it was JSON before
	return normalized(v)
}

func normalized(v any) any {
	switch v := v.(type) {
	case json.Number:
		digits, _ := whole(json.RawMessage(v))
		if n, err := strconv.ParseInt(string(digits), 10, 64); err == nil {
			return n
		}
		if f, err := v.Float64(); err == nil {
			return f
		}
	case []any:
		for i := range v {
			v[i] = normalized(v[i])
		}
	case map[string]any:
		for name := range v {
			v[name] = normalized(v[name])
		}
	}
	return v
}
