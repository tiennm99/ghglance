package main

import (
	"go/parser"
	"go/token"
	"strconv"
	"testing"
	"time"
)

// TestEmbedsTZData guards the blank import of time/tzdata. A host's zoneinfo
// can lack legacy names (GitHub's runners have no Asia/Saigon), and Go only
// falls back to its embedded database, which keeps those aliases, when the
// binary links it in. The host lookup cannot be switched off from a test, so
// the import itself is what this checks.
func TestEmbedsTZData(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parse main.go: %v", err)
	}
	found := false
	for _, imp := range f.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		if path == "time/tzdata" && imp.Name != nil && imp.Name.Name == "_" {
			found = true
		}
	}
	if !found {
		t.Fatal(`main.go must blank-import "time/tzdata"`)
	}
	for _, name := range []string{"Asia/Saigon", "Asia/Ho_Chi_Minh"} {
		if _, err := time.LoadLocation(name); err != nil {
			t.Errorf("LoadLocation(%q): %v", name, err)
		}
	}
}
