package jsonschema

import (
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRootPackageUsesStdlibOnly(t *testing.T) {
	output, err := exec.Command("go", "list", "std").Output()
	if err != nil {
		t.Fatalf("list standard packages: %v", err)
	}
	standard := make(map[string]bool)
	for _, name := range strings.Fields(string(output)) {
		standard[name] = true
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("list Go source: %v", err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		source, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range source.Imports {
			name := strings.Trim(spec.Path.Value, `"`)
			if !standard[name] {
				t.Errorf("%s imports %s outside the standard library", file, name)
			}
		}
	}
}
