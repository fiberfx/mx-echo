// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// The probe of row A14-01 (rows/rung4.rows.sh). The row copies this file into a scratch copy of ecd/problem/echoadapter
// and runs it with ECD_DOCS_DIR set to M; it is never compiled in the tree (Go skips testdata folders). Each of the six
// application codes, returned by a handler and rendered through the adapter, must answer with the status of M's
// examples/problems/<slug>-<status>.json, Content-Type application/problem+json, Cache-Control no-store,
// Content-Language en, and a body whose members and values equal that file, written in the order type, title, status,
// code.

package echoadapter_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/fiberfx/mx-echo/v7"
	"github.com/fiberfx/mx-echo/v7/ecd/problem"
	"github.com/fiberfx/mx-echo/v7/ecd/problem/echoadapter"
)

// memberOrder returns the names of the top-level members of a JSON object, in the order written.
func memberOrder(b []byte) ([]string, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	var names []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		names = append(names, tok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return names, nil
}

func TestRowsA1401ApplicationCodes(t *testing.T) {
	docs := os.Getenv("ECD_DOCS_DIR")
	if docs == "" {
		t.Fatal("a1401: ECD_DOCS_DIR is not set")
	}
	for _, code := range []string{"binding_failed", "body_too_large", "forbidden", "unauthenticated", "unsupported_media_type", "validation_failed"} {
		d, _ := problem.Lookup(code)
		file := filepath.Join(docs, "examples", "problems", strings.ReplaceAll(code, "_", "-")+"-"+strconv.Itoa(d.Status)+".json")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Errorf("a1401: %s: %v", code, err)
			continue
		}
		var want map[string]any
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Errorf("a1401: %s: %v", file, err)
			continue
		}
		e := echo.New()
		h, err := echoadapter.ErrorHandlerConfig{}.ToErrorHandler(e.HTTPErrorHandler)
		if err != nil {
			t.Fatalf("a1401: %v", err)
		}
		e.HTTPErrorHandler = h
		e.GET("/p", func(c *echo.Context) error {
			pe, err := problem.NewError(code, "")
			if err != nil {
				return err
			}
			return pe
		})
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/p", nil))
		var got map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Errorf("a1401: %s: body %q: %v", code, w.Body.String(), err)
			continue
		}
		order, err := memberOrder(w.Body.Bytes())
		if err != nil {
			t.Errorf("a1401: %s: %v", code, err)
		}
		hd := w.Header()
		fails := []string{}
		if float64(w.Code) != want["status"] {
			fails = append(fails, "status "+strconv.Itoa(w.Code))
		}
		if hd.Get("Content-Type") != echo.MIMEApplicationProblemJSON {
			fails = append(fails, "Content-Type "+hd.Get("Content-Type"))
		}
		if hd.Get("Cache-Control") != "no-store" {
			fails = append(fails, "Cache-Control "+strconv.Quote(hd.Get("Cache-Control")))
		}
		if hd.Get("Content-Language") != "en" {
			fails = append(fails, "Content-Language "+strconv.Quote(hd.Get("Content-Language")))
		}
		if !reflect.DeepEqual(got, want) {
			fails = append(fails, "body "+w.Body.String())
		}
		if strings.Join(order, ",") != "type,title,status,code" {
			fails = append(fails, "member order "+strings.Join(order, ","))
		}
		if len(fails) > 0 {
			t.Errorf("a1401: %s: differs from %s: %s", code, filepath.Base(file), strings.Join(fails, "; "))
			continue
		}
		t.Logf("a1401: %s: %d %s equals %s", code, w.Code, strings.TrimSpace(w.Body.String()), filepath.Base(file))
	}
}
