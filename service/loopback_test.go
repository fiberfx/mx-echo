// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package service_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"code.jonnify.com/mx-echo/v7/service"
)

func TestLoopbackPort(t *testing.T) {
	for addr, want := range map[string]int{
		"127.0.0.1:4897": 4897, "localhost:80": 80, "[::1]:65535": 65535, "127.0.0.2:1": 1, "127.0.0.1:0": 0,
	} {
		if port, err := service.LoopbackPort(addr); err != nil || port != want {
			t.Errorf("LoopbackPort(%q) = %d, %v; want %d", addr, port, err, want)
		}
	}
	for _, addr := range []string{
		"", "127.0.0.1", ":4897", "0.0.0.0:4897", "[::]:4897", "10.0.0.1:4897", "example.com:4897",
		"localhost.example.com:80", "127.0.0.1.example.com:80", "127.0.0.1:", "127.0.0.1:-1", "127.0.0.1:65536", "127.0.0.1:http",
	} {
		if port, err := service.LoopbackPort(addr); !errors.Is(err, service.ErrAddress) || port != 0 {
			t.Errorf("LoopbackPort(%q) = %d, %v; want ErrAddress", addr, port, err)
		}
	}
}

func TestHostGuard(t *testing.T) {
	reached := false
	h := service.HostGuard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	ask := func(host string) *httptest.ResponseRecorder {
		reached = false
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, host := range []string{"127.0.0.1", "127.0.0.1:4897", "localhost", "LocalHost:4897", "[::1]", "[::1]:4897"} {
		if rec := ask(host); rec.Code != http.StatusOK || !reached {
			t.Errorf("Host %q was answered %d", host, rec.Code)
		}
	}
	for _, host := range []string{"", "example.com", "example.com:4897", "127.0.0.1.example.com", "localhost.example.com:80", "10.0.0.1", "0.0.0.0:4897"} {
		if rec := ask(host); rec.Code != http.StatusForbidden || reached || rec.Body.String() != "{\"reason\":\"host not allowed\"}\n" {
			t.Errorf("Host %q was answered %d %q, reached %v; want 403 and not reached", host, rec.Code, rec.Body, reached)
		}
	}
}

// TestHostGuardCrossOrigin: another site's page can post a form or plain text to 127.0.0.1 with no preflight, and
// then the Host is right. The browser says where the request comes from; a tool says nothing.
func TestHostGuardCrossOrigin(t *testing.T) {
	reached := false
	h := service.HostGuard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	for name, c := range map[string]struct {
		method string
		header map[string]string
		status int
	}{
		"a tool":                           {http.MethodPost, nil, 200},
		"the service's own page":           {http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://127.0.0.1:4897"}, 200},
		"its page through a proxy":         {http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://127.0.0.1:5173"}, 200},
		"its page in an older browser":     {http.MethodPost, map[string]string{"Origin": "http://127.0.0.1:4897"}, 200},
		"another site's page":              {http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example", "Content-Type": "text/plain"}, 403},
		"another site in an older browser": {http.MethodPost, map[string]string{"Origin": "https://evil.example"}, 403},
		"another port of this machine":     {http.MethodDelete, map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://127.0.0.1:9999"}, 403},
		"a link from another site":         {http.MethodGet, map[string]string{"Sec-Fetch-Site": "cross-site"}, 200},
	} {
		reached = false
		req := httptest.NewRequest(c.method, "/", nil)
		req.Host = "127.0.0.1:4897"
		for k, v := range c.header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.status || reached != (c.status == 200) {
			t.Errorf("%s: answered %d %q, reached %v; want %d", name, rec.Code, rec.Body, reached, c.status)
		}
		if rec.Code == http.StatusForbidden && rec.Body.String() != "{\"reason\":\"cross-origin request not allowed\"}\n" {
			t.Errorf("%s: the reason is %q", name, rec.Body)
		}
	}
}
