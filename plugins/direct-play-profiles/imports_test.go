package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The module is optional and separate from corsarr: it may use the SDK but
// never corsarr's internal packages.
func TestNoInternalImports(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			own := strings.HasPrefix(p, "github.com/jrand0m/corsarr/plugins/direct-play-profiles/")
			if strings.HasPrefix(p, "github.com/jrand0m/corsarr/") && !own && !strings.HasPrefix(p, "github.com/jrand0m/corsarr/sdk/") {
				t.Errorf("%s imports %s; only sdk/go packages are allowed", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
