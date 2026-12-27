// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package service_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"code.jonnify.com/mx-echo/v7/service"
)

// wait bounds every step that waits for the service. It is generous: the box that runs this may have one CPU.
const wait = 30 * time.Second

// output collects what a service writes to one stream, and tells when its first line is complete.
type output struct {
	mu    sync.Mutex
	text  bytes.Buffer
	once  sync.Once
	first chan struct{}
}

func newOutput() *output { return &output{first: make(chan struct{})} }

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.text.Write(p)
	if bytes.IndexByte(p, '\n') >= 0 {
		o.once.Do(func() { close(o.first) })
	}
	return len(p), nil
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.String()
}

// running is a service that Run serves on a free port of this process.
type running struct {
	base           string // http://127.0.0.1:port
	stop           context.CancelFunc
	status         chan int
	stdout, stderr *output
}

// serve runs c with h and waits for its address. The service is stopped when the test ends.
func serve(t *testing.T, c service.Config, h http.Handler) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	s := &running{stop: cancel, status: make(chan int, 1), stdout: newOutput(), stderr: newOutput()}
	c.Address, c.Stdout, c.Stderr = "127.0.0.1:0", s.stdout, s.stderr
	go func() { s.status <- c.Run(ctx, h) }()
	select {
	case <-s.stdout.first:
	case <-time.After(wait):
		t.Fatal("the service wrote no address")
	}
	addr, _, _ := strings.Cut(s.stdout.String(), "\n")
	if _, _, err := net.SplitHostPort(addr); err != nil {
		t.Fatalf("the first line %q is not an address: %v", addr, err)
	}
	s.base = "http://" + addr
	return s
}

// end waits for Run to return and returns the exit status.
func (s *running) end(t *testing.T) int {
	t.Helper()
	select {
	case status := <-s.status:
		return status
	case <-time.After(wait):
		t.Fatalf("Run did not return\nstdout: %s", s.stdout)
		return -1
	}
}

// get sends one request on a connection of its own.
func get(t *testing.T, url string) (int, string) {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: wait}
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

// hold leaves a request running: its handler has begun and reads a body that does not come.
func hold(t *testing.T, s *running) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(s.base, "http://"), wait)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(wait))
	if _, err := io.WriteString(conn, "POST /slow HTTP/1.1\r\nHost: localhost\r\nContent-Length: 5\r\nExpect: 100-continue\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(conn).ReadString('\n'); err != nil || !strings.HasPrefix(line, "HTTP/1.1 100") {
		t.Fatalf("the handler did not ask for the body: %q, %v", line, err)
	}
}

func routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /ok", service.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) error {
		return service.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /slow", func(_ http.ResponseWriter, r *http.Request) { _, _ = io.ReadAll(r.Body) })
	return mux
}

// underFV gives this process the variables fv gives an attempt whose stop grace is graceMS milliseconds.
func underFV(t *testing.T, graceMS string) {
	t.Helper()
	const trace, path = "4bf92f3577b34da6a3ce929d0e0e4736", "q00000000000100000007/run/a1"
	sum := sha256.Sum256([]byte("fv.node/1\x00" + trace + "\x00" + path))
	t.Setenv("TRACEPARENT", "00-"+trace+"-"+hex.EncodeToString(sum[:8])+"-01")
	t.Setenv("FV_TRACE", trace)
	t.Setenv("FV_PATH", path)
	t.Setenv("FV_GRACE_MS", graceMS)
}

func TestRunDrained(t *testing.T) {
	underFV(t, "60000")
	s := serve(t, service.Config{}, routes())
	if status, body := get(t, s.base+"/ok"); status != http.StatusOK || body != "{\"ok\":true}\n" {
		t.Errorf("GET /ok = %d %q", status, body)
	}
	s.stop()
	if status := s.end(t); status != service.ExitDrained {
		t.Errorf("exit status %d after a drained stop, want %d\nstdout: %s", status, service.ExitDrained, s.stdout)
	}
	var line struct{ Attempt, Pattern, Trace string }
	if err := json.Unmarshal([]byte(s.stderr.String()), &line); err != nil {
		t.Fatalf("standard error is not one observation: %v: %q", err, s.stderr)
	}
	if line.Attempt != "q00000000000100000007/run/a1" || line.Pattern != "GET /ok" || line.Trace == "" {
		t.Errorf("the observation is %+v, want the attempt, its trace and the route", line)
	}
}

func TestRunFailedStart(t *testing.T) {
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	started := false
	var stdout, stderr bytes.Buffer
	status := service.Config{
		Address: held.Addr().String(), Stdout: &stdout, Stderr: &stderr,
		Work: func(context.Context) error { started = true; return nil },
	}.Run(t.Context(), routes())
	if status != service.ExitFailed {
		t.Errorf("exit status %d when the port is taken, want %d", status, service.ExitFailed)
	}
	if started {
		t.Error("the work ran although the service could not listen")
	}
	if !strings.Contains(stdout.String(), "the service could not serve") || stderr.Len() > 0 {
		t.Errorf("stdout %q does not say why it ended, or stderr %q is not empty", &stdout, &stderr)
	}
}

func TestRunBeforeServe(t *testing.T) {
	s := serve(t, service.Config{BeforeServeFunc: func(s *http.Server) error {
		s.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
		return nil
	}}, routes())
	if status, _ := get(t, s.base+"/ok"); status != http.StatusTeapot {
		t.Errorf("GET /ok = %d: BeforeServeFunc's change of the server did not hold", status)
	}
	s.stop()
	s.end(t)

	started := false
	status := service.Config{
		Address: "127.0.0.1:0", Stdout: io.Discard, Stderr: io.Discard,
		BeforeServeFunc: func(*http.Server) error { return errors.New("no") },
		Work:            func(context.Context) error { started = true; return nil },
	}.Run(t.Context(), routes())
	if status != service.ExitFailed || started {
		t.Errorf("a refused start: exit status %d, work started %v; want %d and false", status, started, service.ExitFailed)
	}
}

// A request that outlasts the drain is a forced stop, and under fv the drain ends before fv's kill.
func TestRunForced(t *testing.T) {
	for name, c := range map[string]struct {
		grace    string
		least    time.Duration
		lessThan time.Duration
	}{
		"alone the drain is the service's own":  {"", time.Second, wait},
		"under fv's grace of 1 s it is shorter": {"1000", 500 * time.Millisecond, time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			if c.grace != "" {
				underFV(t, c.grace)
			}
			s := serve(t, service.Config{GracefulTimeout: time.Second}, routes())
			hold(t, s)
			asked := time.Now()
			s.stop()
			if status := s.end(t); status != service.ExitForced {
				t.Errorf("exit status %d after a forced stop, want %d", status, service.ExitForced)
			}
			if took := time.Since(asked); took < c.least || took >= c.lessThan {
				t.Errorf("the stop took %v, want %v or more and less than %v", took, c.least, c.lessThan)
			}
		})
	}
}

func TestRunWork(t *testing.T) {
	t.Run("the stop ends it and waits for it", func(t *testing.T) {
		var ended bool // written by the work, read after Run returned
		s := serve(t, service.Config{Work: func(ctx context.Context) error {
			<-ctx.Done()
			time.Sleep(50 * time.Millisecond)
			ended = true
			return ctx.Err()
		}}, routes())
		s.stop()
		if status := s.end(t); status != service.ExitDrained || !ended {
			t.Errorf("exit status %d, the work ended %v; want %d and true", status, ended, service.ExitDrained)
		}
		if strings.Contains(s.stdout.String(), "ERROR") {
			t.Errorf("a stop the work obeyed was logged as an error: %s", s.stdout)
		}
	})

	t.Run("when it returns nil the service goes on", func(t *testing.T) {
		done := make(chan struct{})
		s := serve(t, service.Config{Work: func(context.Context) error { close(done); return nil }}, routes())
		<-done
		if status, _ := get(t, s.base+"/ok"); status != http.StatusOK {
			t.Errorf("GET /ok = %d after the work ended", status)
		}
		s.stop()
		if status := s.end(t); status != service.ExitDrained {
			t.Errorf("exit status %d, want %d", status, service.ExitDrained)
		}
	})

	t.Run("when it fails the service ends with it", func(t *testing.T) {
		s := serve(t, service.Config{Work: func(context.Context) error { return errors.New("the queue is gone") }}, routes())
		if status := s.end(t); status != service.ExitFailed {
			t.Errorf("exit status %d, want %d", status, service.ExitFailed)
		}
		if !strings.Contains(s.stdout.String(), "the queue is gone") {
			t.Errorf("the log does not say why: %s", s.stdout)
		}
	})

	t.Run("an error after the stop is logged and the stop stays drained", func(t *testing.T) {
		s := serve(t, service.Config{Work: func(ctx context.Context) error { <-ctx.Done(); return errors.New("the last flush failed") }}, routes())
		s.stop()
		if status := s.end(t); status != service.ExitDrained {
			t.Errorf("exit status %d, want %d", status, service.ExitDrained)
		}
		if !strings.Contains(s.stdout.String(), "the last flush failed") {
			t.Errorf("the log does not hold the error: %s", s.stdout)
		}
	})

	t.Run("work that outlasts the drain is a forced stop", func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		s := serve(t, service.Config{
			GracefulTimeout: 100 * time.Millisecond,
			Work:            func(context.Context) error { <-release; return nil },
		}, routes())
		s.stop()
		if status := s.end(t); status != service.ExitForced {
			t.Errorf("exit status %d, want %d", status, service.ExitForced)
		}
		if !strings.Contains(s.stdout.String(), "the work was still running") {
			t.Errorf("the log does not name the work: %s", s.stdout)
		}
	})
}

func TestSignals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a process cannot send itself an interrupt on Windows")
	}
	ctx, cancel := service.Signals()
	defer cancel()
	if ctx.Err() != nil {
		t.Fatal("the context ended before a signal")
	}
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := self.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(wait):
		t.Error("an interrupt did not end the context")
	}
}

// TestRunNoAddress: an empty address would listen on a free port of every interface, which no service means.
func TestRunNoAddress(t *testing.T) {
	var stdout, stderr bytes.Buffer
	started := false
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()
	status := service.Config{Stdout: &stdout, Stderr: &stderr, Work: func(context.Context) error { started = true; return nil }}.Run(ctx, routes())
	if status != service.ExitFailed || started || !strings.Contains(stdout.String(), "Address is empty") {
		t.Errorf("exit status %d, work started %v, log %q; want %d, no work and the reason", status, started, stdout.String(), service.ExitFailed)
	}
}
