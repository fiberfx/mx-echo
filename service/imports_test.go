// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package service_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// allowed is every package of the module a non-test file of this package may import: no Echo type enters it, and
// nothing outside the standard library does.
var allowed = map[string]bool{
	"code.jonnify.com/mx-echo/v7/fibervisor":      true,
	"code.jonnify.com/mx-echo/v7/observe":         true,
	"code.jonnify.com/mx-echo/v7/observe/stdhttp": true,
	"code.jonnify.com/mx-echo/v7/outcome":         true,
	"code.jonnify.com/mx-echo/v7/server":          true,
}

func checkImports(filename string, src any) error {
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, parser.ImportsOnly)
	if err != nil {
		return err
	}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return err
		}
		if first, _, _ := strings.Cut(path, "/"); strings.Contains(first, ".") && !allowed[path] {
			return fmt.Errorf("%s imports %s", filename, path)
		}
	}
	return nil
}

func TestImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		checked++
		if err := checkImports(name, nil); err != nil {
			t.Error(err)
		}
	}
	if checked == 0 {
		t.Error("no file was checked")
	}
}

func TestImportsViolation(t *testing.T) {
	for _, path := range []string{"code.jonnify.com/mx-echo/v7", "github.com/google/uuid"} {
		if checkImports("planted.go", "package service\n\nimport _ \""+path+"\"\n") == nil {
			t.Errorf("an import of %s passed the check", path)
		}
	}
}
