// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// Command events checks go test -json output without printing application
// logs. A missing test, a skip, or a compile failure is never proof.
package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"
)

func main() {
	// events PACKAGE TEST [EXPECTED-FAILURE-DIAGNOSTIC]
	pkg, name := os.Args[1], os.Args[2]
	want := "pass"
	if len(os.Args) == 4 {
		want = "fail"
	}
	var ran, finished, packageDone, diagnostic bool
	input := json.NewDecoder(os.Stdin)
	for {
		var event struct{ Package, Test, Action, Output string }
		err := input.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			os.Exit(1)
		}
		if event.Package != pkg {
			continue
		}
		if event.Test == "" && event.Action == want {
			packageDone = true
		}
		if event.Test != name {
			continue
		}
		switch event.Action {
		case "run":
			ran = true
		case "output":
			if want == "fail" && strings.HasSuffix(strings.TrimSpace(event.Output), ": "+os.Args[3]) {
				diagnostic = true
			}
		case want:
			finished = true
		}
	}
	if !ran || !finished || !packageDone || (want == "fail" && !diagnostic) {
		os.Exit(1)
	}
}
