// SPDX-License-Identifier: MIT

//go:build unix

package fibervisor_test

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"code.jonnify.com/mx-echo/v7/fibervisor"
	"code.jonnify.com/mx-echo/v7/observe"
	"code.jonnify.com/mx-echo/v7/outcome"
	"code.jonnify.com/mx-echo/v7/reqid"
)

// callsChild is set in a process that TestCalls starts, as fv starts a leaf: descriptor 3 is what the test gives it.
const callsChild = "MX_ECHO_CALLS_CHILD"

// TestCallsChild is the leaf TestCalls starts, and no test on its own.
func TestCallsChild(t *testing.T) {
	if os.Getenv(callsChild) == "" {
		t.Skip("TestCalls runs this in a process of its own")
	}
	if os.Getenv("MX_ECHO_CALLS_SIGNALS") != "" {
		// As a service does before it reads its supervision. On macOS the runtime then opens a pipe of its own, whose
		// ends take the lowest free descriptors.
		signal.Notify(make(chan os.Signal, 1), syscall.SIGTERM)
	}
	sup, _ := fibervisor.Read()
	w, ok := sup.Calls()
	if !ok {
		fmt.Println("no channel")
		return
	}
	fibervisor.Lines(w).Observe(observe.Observation{Pattern: "/first"})
	w = nil
	runtime.GC() // a File on the descriptor that nobody keeps would close it here
	runtime.GC()
	again, _ := sup.Calls()
	fibervisor.Lines(again).Observe(observe.Observation{Pattern: "/second"})
	// A child of the service holds no end of the channel.
	out, err := exec.Command("sh", "-c", "if (: >&3) 2>/dev/null; then echo inherited; else echo closed; fi").CombinedOutput()
	fmt.Printf("channel, %s%v\n", out, err)
}

// callsLeaf runs TestCallsChild with env and fd3 as its descriptor 3, none when nil, and returns its first two words.
func callsLeaf(t *testing.T, fd3 *os.File, env ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCallsChild$", "-test.v")
	cmd.Env = append(os.Environ(), append(env, callsChild+"=1")...)
	if fd3 != nil {
		cmd.ExtraFiles = []*os.File{fd3}
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the leaf failed: %v\n%s", err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "no channel") || strings.HasPrefix(line, "channel, ") {
			return line
		}
	}
	t.Fatalf("the leaf said neither: %s", out)
	return ""
}

// attempt is the environment fv gives a leaf.
func attempt() []string {
	return []string{"TRACEPARENT=" + header(fvTrace, derive(fvTrace, fvAttempt)), "FV_PATH=" + fvAttempt, "FV_TRACE=" + fvTrace}
}

// TestCallWireLimit gives the leaf a real channel. The last byte of a write is LF, even for an
// escaped pattern with non-ASCII text and a request that carried both a caller and a correlation.
func TestCallWireLimit(t *testing.T) {
	limits := []int{512, 480}
	if runtime.GOOS == "linux" {
		limits = append(limits, 4096)
	}
	for _, limit := range limits {
		t.Run(fmt.Sprint(limit), func(t *testing.T) { checkWireLimit(t, limit) })
	}
}

func checkWireLimit(t *testing.T, limit int) {
	s := attemptOf(fvTrace, fvAttempt)
	link, _ := reqid.ParseTraceparent(header(fvOtherTrace, "00f067aa0ba902b7"))
	cor, _ := reqid.ParseCorrelation("3cl_cor_2n2oahe7u2222kn2226o")
	if link.IsZero() || cor.IsZero() {
		t.Fatal("invalid fixture")
	}
	var requests []observe.Observation
	var want bytes.Buffer
	for i, size := range []int{limit - 1, limit, limit + 1, limit} {
		o := observe.Observation{
			ID: reqid.New(1, uint32(i)), Link: link, Correlation: cor, Attempt: s.Path, Build: "app",
			Method: "POST", Admission: observe.Routed, Pattern: "POST /api/é/界/\"\\\n", Handler: observe.None,
			Kind: outcome.BusinessRefusal, Status: 422, Committed: true, StartMilli: 1700000000000, DurMicro: 123,
		}
		o.Build += strings.Repeat("x", size-len(followed(append(o.AppendJSON(nil), '\n'), s)))
		requests = append(requests, o)
		plain := append(o.AppendJSON(nil), '\n')
		full := followed(plain, s)
		var ordinary bytes.Buffer
		fibervisor.LinesOf(&ordinary, s).Observe(o)
		if len(full) != size || ordinary.String() != full {
			t.Fatalf("ordinary writer changed at %d bytes: %q", size, &ordinary)
		}
		if size > limit {
			want.Write(plain) // the channel already names the attempt and its trace
		} else {
			want.WriteString(full)
		}
	}
	big := observe.Observation{ID: reqid.New(2, 1), Method: strings.Repeat("X", limit+1)}
	if os.Getenv(callsChild) == "limit" {
		held, ok := fibervisor.Read()
		if !ok {
			t.Fatal("missing supervision")
		}
		w, ok := held.Calls()
		if !ok {
			t.Fatal("missing call channel")
		}
		t.Setenv("FV_CALLS_MAX", "1") // the channel's first use decided its limit
		sink := fibervisor.LinesOf(w, held)
		for _, o := range requests {
			sink.Observe(o)
		}
		sink.Observe(big)
		if n, err := w.Write([]byte(big.Method)); n != 0 || err == nil {
			t.Fatalf("oversized direct Write returned %d, %v", n, err)
		}
		return
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	cmd := exec.Command(os.Args[0], fmt.Sprintf("-test.run=^TestCallWireLimit$/^%d$", limit))
	cmd.Env = append(append(os.Environ(), attempt()...), callsChild+"=limit", "FV_CALLS=3", fmt.Sprintf("FV_CALLS_MAX=%d", limit))
	cmd.ExtraFiles = []*os.File{w}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Start()
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if waitErr := cmd.Wait(); waitErr != nil {
		t.Fatalf("leaf: %v\n%s%s", waitErr, &stdout, &stderr)
	}
	if err != nil {
		t.Fatal(err)
	}
	diagnostic := stderr.String()
	if strings.Count(diagnostic, "\n") != 1 || !strings.Contains(diagnostic, big.ID.String()) ||
		!strings.Contains(diagnostic, fmt.Sprintf("%d bytes", limit)) || strings.Contains(diagnostic, big.Method) {
		t.Errorf("missing or unsafe overflow diagnostic: %s", diagnostic)
	}
	for line := range bytes.Lines(got) {
		if len(line) > limit {
			t.Errorf("wrote %d JSON bytes, %d including LF, limit %d: %s", len(line)-1, len(line), limit, line)
		}
	}
	if !bytes.Equal(got, want.Bytes()) {
		t.Errorf("channel got %q, want %q", got, want.Bytes())
	}
}

func TestCalls(t *testing.T) {
	t.Run("the pipe fv names", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		said := callsLeaf(t, w, append(attempt(), "FV_CALLS=3")...)
		w.Close()
		got, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		if said != "channel, closed" {
			t.Errorf("the leaf said %q, want a channel that its child does not hold", said)
		}
		lines := strings.Split(strings.TrimSuffix(string(got), "\n"), "\n")
		if len(lines) != 2 || !strings.Contains(lines[0], "/first") || !strings.Contains(lines[1], "/second") {
			t.Errorf("the channel holds %q, want the two lines", got)
		}
	})

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	name := filepath.Join(t.TempDir(), "store")
	if err := os.WriteFile(name, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for _, tc := range []struct {
		name string
		fd3  *os.File
		env  []string
	}{
		{"no FV_CALLS", w, append(attempt(), "FV_CALLS=")},
		{"not under fv", w, []string{"TRACEPARENT=", "FV_PATH=", "FV_TRACE=", "FV_CALLS=3"}},
		{"a descriptor that is not open", nil, append(attempt(), "FV_CALLS=93")},
		{"a file of the process", file, append(attempt(), "FV_CALLS=3")},
		{"the end of a pipe that is read", r, append(attempt(), "FV_CALLS=3")},
		{"inherited without the descriptor, by a service", nil, append(attempt(), "FV_CALLS=3", "MX_ECHO_CALLS_SIGNALS=1")},
		{"standard output", w, append(attempt(), "FV_CALLS=1")},
		{"no number", w, append(attempt(), "FV_CALLS=3x")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if said := callsLeaf(t, tc.fd3, tc.env...); said != "no channel" {
				t.Errorf("the leaf said %q, want no channel", said)
			}
		})
	}
	w.Close()
	if got, _ := io.ReadAll(r); len(got) != 0 {
		t.Errorf("a refused channel holds %q", got)
	}
	if got, _ := os.ReadFile(name); string(got) != "kept" {
		t.Errorf("the process's own file holds %q", got)
	}
}
