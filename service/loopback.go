// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package service

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
)

// ErrAddress is the error LoopbackPort returns for an address it refuses, wrapped with the reason.
var ErrAddress = errors.New("address refused")

// LoopbackPort checks that addr is host:port on this machine's loopback interface, a loopback IP address or
// localhost, and returns the port. An empty host, which listens on every interface, is refused.
//
// Port 0 is returned as 0: it asks for a free port when listening, and names nothing to dial.
func LoopbackPort(addr string) (int, error) {
	host, text, err := net.SplitHostPort(addr)
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not host:port", ErrAddress, addr)
	}
	if !loopback(host) {
		return 0, fmt.Errorf("%w: %q is not a loopback host", ErrAddress, addr)
	}
	port, err := strconv.ParseUint(text, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("%w: %q has no port from 0 to 65535", ErrAddress, addr)
	}
	return int(port), nil
}

// HostGuard refuses with 403, before next runs, a request that a page of another site made a browser send. A service
// that listens on loopback only still needs it. Such a page can reach 127.0.0.1 under a name of its own that resolves
// there, and the Host, which is then not this machine's loopback interface, tells. Or it posts a form or plain text to
// 127.0.0.1 itself, and what the browser says of the origin tells (http.CrossOriginProtection): Sec-Fetch-Site, or the
// Origin of an older browser. A page on another port of this machine counts as another site. GET, HEAD and OPTIONS
// pass from any origin, so they must change nothing; a WebSocket opens with a GET, and its handler checks the origin. A request without those headers, as a tool sends it, passes.
//
// It is for a service that people and tools of this machine reach directly. A service behind a proxy that keeps
// the public Host refuses every request with it.
func HostGuard(next http.Handler) http.Handler {
	origins := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil { // no port
			host = strings.TrimSuffix(strings.TrimPrefix(r.Host, "["), "]")
		}
		if !loopback(host) {
			WriteError(w, Refuse(http.StatusForbidden, "host not allowed"))
			return
		}
		if origins.Check(r) != nil {
			WriteError(w, Refuse(http.StatusForbidden, "cross-origin request not allowed"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// loopback reports whether host is localhost or a loopback IP address.
func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
