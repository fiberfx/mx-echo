// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package route_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestRouteImports checks the complete production graph, excluding test imports
// such as Echo itself in the alias checks.
func TestRouteImports(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	const pkg = "code.jonnify.com/mx-echo/v7/route"
	got := strings.Fields(string(out))
	slices.Sort(got)
	if want := []string{pkg, pkg + "/pattern"}; !slices.Equal(got, want) {
		t.Errorf("nonstandard dependencies: got %q, want %q", got, want)
	}
}
