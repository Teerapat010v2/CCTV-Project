// Package internal_test keeps the packages independent: a change inside one feature package
// cannot reach into another one. The server package is the only place that wires them together.
package internal_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// allowed lists, for each package, the other giv packages it may import. Everything not listed is refused.
// A new dependency is a design decision: add it here on purpose, together with a line in docs/ARCHITECTURE.md.
var allowed = map[string][]string{
	"store":  {},
	"httpx":  {},
	"audit":  {"store"},
	"auth":   {"httpx", "store"},
	"cam":    {"httpx", "store"},
	"hub":    {"store"},
	"media":  {"store"},
	"server": {"audit", "auth", "cam", "httpx", "hub", "media", "store"},
}

func TestPackageBoundaries(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		rules, known := allowed[e.Name()]
		if !known {
			t.Errorf("internal/%s is not listed in allowed: add its rules to boundary_test.go", e.Name())
			continue
		}
		files, _ := filepath.Glob(filepath.Join(e.Name(), "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range parsed.Imports {
				path := strings.Trim(imp.Path.Value, `"`)
				name, ok := strings.CutPrefix(path, "giv/internal/")
				if !ok {
					continue
				}
				if !contains(rules, name) {
					sort.Strings(rules)
					t.Errorf("%s imports giv/internal/%s, which internal/%s may not use (allowed: %v)", f, name, e.Name(), rules)
				}
			}
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
