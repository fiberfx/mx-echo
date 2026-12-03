// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// The probe of row A13-01 (rows/rung4.rows.sh). The row copies this file into a scratch copy of ecd/problem and runs it
// with ECD_DOCS_DIR set to M; it is never compiled in the tree (Go skips testdata folders). For each code of M's catalogue
// (pages/problems/index.md) whose type is not IANA's, Lookup must return the type, status, code and English title of
// M's examples/problems/<slug>-<status>.json. It also reports where M's own files disagree with each other.

package problem_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/fiberfx/mx-echo/v7/ecd/problem"
)

// catalogueRow is one row of the table in pages/problems/index.md: | [`code`](link) | 400, 413 |
var catalogueRow = regexp.MustCompile("^\\| \\[`([a-z_]+)`\\]\\(([^)]*)\\) \\| ([0-9][0-9, ]*) \\|")

type example struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Code   string `json:"code"`
}

func readExample(t *testing.T, path string) (example, bool) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return example{}, false
	}
	var x example
	if err := json.Unmarshal(b, &x); err != nil {
		t.Errorf("a1301: %s: %v", path, err)
		return example{}, false
	}
	return x, true
}

func TestRowsA1301Catalogue(t *testing.T) {
	docs := os.Getenv("ECD_DOCS_DIR")
	if docs == "" {
		t.Fatal("a1301: ECD_DOCS_DIR is not set")
	}
	index, err := os.ReadFile(filepath.Join(docs, "pages", "problems", "index.md"))
	if err != nil {
		t.Fatalf("a1301: %v", err)
	}
	codes, iana, compared := 0, 0, 0
	for _, line := range strings.Split(string(index), "\n") {
		m := catalogueRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		code, link := m[1], m[2]
		codes++
		var statuses []int
		for _, s := range strings.Split(m[3], ",") {
			n, _ := strconv.Atoi(strings.TrimSpace(s))
			statuses = append(statuses, n)
		}
		d, ok := problem.Lookup(code)
		if !ok {
			t.Errorf("a1301: %s: Lookup returns false", code)
			continue
		}
		// quota's two codes are typed by IANA (index.md, section Quota type URIs): reported, not compared
		if code == "quota_exceeded" || code == "temporary_reduced_capacity" {
			iana++
			note := "no example file"
			if x, ok := readExample(t, filepath.Join(docs, "examples", "problems", strings.ReplaceAll(code, "_", "-")+"-"+strconv.Itoa(statuses[0])+".json")); ok {
				note = "example " + x.Type + " " + strconv.Itoa(x.Status) + " " + strconv.Quote(x.Title)
			}
			t.Logf("a1301: %s: IANA-typed, owned by quota; index links %s; %s; Lookup: %s %d %q", code, link, note, d.Type, d.Status, d.Title)
			continue
		}
		slug := strings.TrimPrefix(link, "/ecd/problems/")
		if slug != strings.ReplaceAll(code, "_", "-") {
			t.Logf("a1301: M disagrees: %s: index links %s", code, link)
		}
		// every status the index lists has its example; the catalogue holds the first
		for i, st := range statuses {
			x, ok := readExample(t, filepath.Join(docs, "examples", "problems", slug+"-"+strconv.Itoa(st)+".json"))
			if !ok {
				t.Logf("a1301: M disagrees: %s: the index lists %d and there is no examples/problems/%s-%d.json", code, st, slug, st)
				if i == 0 {
					t.Errorf("a1301: %s: no example to compare with", code)
				}
				continue
			}
			if x.Code != code || x.Status != st {
				t.Logf("a1301: M disagrees: %s-%d.json holds code %s status %d", slug, st, x.Code, x.Status)
			}
			if i > 0 {
				continue
			}
			compared++
			if d.Type != x.Type || d.Status != x.Status || d.Code != x.Code || d.Title != x.Title {
				t.Errorf("a1301: %s: Lookup gives %s %d %s %q, M's %s-%d.json gives %s %d %s %q",
					code, d.Type, d.Status, d.Code, d.Title, slug, st, x.Type, x.Status, x.Code, x.Title)
				continue
			}
			t.Logf("a1301: %s: %d %q equal", code, d.Status, d.Title)
		}
	}
	t.Logf("a1301: %d catalogue codes in M's index, %d IANA, %d compared", codes, iana, compared)
	if codes != 46 || iana != 2 || compared != 44 {
		t.Errorf("a1301: want 46 codes, 2 IANA and 44 compared; got %d, %d and %d", codes, iana, compared)
	}
}
