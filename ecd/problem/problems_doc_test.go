// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package problem_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"code.jonnify.com/mx-echo/v7/ecd/problem"
)

// PROBLEMS.md is where a type leads: it has one section for each code, under the last part of the type, in the order of
// the catalogue, and says the code, status and title as the catalogue does.
func TestProblemsDocHoldsTheCatalogue(t *testing.T) {
	doc, err := os.ReadFile("PROBLEMS.md")
	if err != nil {
		t.Fatal(err)
	}
	sections := strings.Split(string(doc), "\n## ")[1:]
	if len(sections) != len(wants) {
		t.Fatalf("%d sections, want %d", len(sections), len(wants))
	}
	for i, w := range wants {
		details, ok := problem.Lookup(w.code)
		if !ok {
			t.Fatalf("no code %s", w.code)
		}
		name := strings.ReplaceAll(w.code, "_", "-")
		head := fmt.Sprintf("%s\n\n`%s`, %d %s.\n\n", name, w.code, details.Status, details.Title)
		text, found := strings.CutPrefix(sections[i], head)
		if !found || strings.TrimSpace(text) == "" {
			t.Errorf("section %d starts %.120q, want %q and a text", i, sections[i], head)
		}
		if !strings.HasSuffix(details.Type, "/"+name) && !strings.HasSuffix(details.Type, "#"+name) {
			t.Errorf("type %s does not lead to section %s", details.Type, name)
		}
	}
}
