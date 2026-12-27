// SPDX-License-Identifier: MIT

//go:build unix

package fibervisor_test

import (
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
