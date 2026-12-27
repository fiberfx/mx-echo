// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

//go:build unix

package service_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	"code.jonnify.com/mx-echo/v7/service"
)

// callsChild is set in the process TestRunCalls starts: "nil" leaves Config.Stderr unset, "own" gives it one.
const callsChild = "MX_ECHO_SERVICE_CALLS_CHILD"

// TestRunCallsChild is the service TestRunCalls starts under fv's variables, and no test on its own.
func TestRunCallsChild(t *testing.T) {
	how := os.Getenv(callsChild)
	if how == "" {
		t.Skip("TestRunCalls runs this in a process of its own")
	}
	c := service.Config{Address: "127.0.0.1:0", Stdout: newOutput()}
	if how == "own" {
		c.Stderr = os.Stderr
	}
	ctx, cancel := service.Signals()
	defer cancel()
	out := c.Stdout.(*output)
	status := make(chan int, 1)
	go func() { status <- c.Run(ctx, routes()) }()
	<-out.first
	addr, _, _ := strings.Cut(out.String(), "\n")
	resp, err := http.Get("http://" + addr + "/ok")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	cancel()
	<-status
}

// TestRunCalls holds that a service under `fv run --calls lines` writes each request's line on the channel fv gave it,
// unless it chose another place, and that without a channel the line is on standard error as before.
func TestRunCalls(t *testing.T) {
	underFV(t, "60000")
	for _, tc := range []struct {
		name, how, env string
		channel        bool // the line is on the channel, and not on standard error
	}{
		{"the channel", "nil", "FV_CALLS=3", true},
		{"no channel", "nil", "FV_CALLS=", false},
		{"the service's own writer", "own", "FV_CALLS=3", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			cmd := exec.Command(os.Args[0], "-test.run=^TestRunCallsChild$")
			cmd.Env = append(os.Environ(), callsChild+"="+tc.how, tc.env)
			cmd.ExtraFiles = []*os.File{w}
			var stderr strings.Builder
			cmd.Stderr = &stderr
			err = cmd.Run()
			w.Close()
			if err != nil {
				t.Fatalf("the service failed: %v\n%s", err, &stderr)
			}
			channel, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			line, other := stderr.String(), string(channel)
			if tc.channel {
				line, other = other, line
			}
			var o struct {
				ID, Pattern string
				StartMS     int64 `json:"start_ms"`
			}
			if err := json.Unmarshal([]byte(line), &o); err != nil || o.Pattern != "GET /ok" || len(o.ID) != 20 || o.StartMS == 0 {
				t.Errorf("the line is %q (%v), want the request's name, route and start", line, err)
			}
			if other != "" {
				t.Errorf("the other place holds %q", other)
			}
		})
	}
}
