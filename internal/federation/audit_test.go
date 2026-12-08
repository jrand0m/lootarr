// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The federation never deletes or moves media: these rules are checked
// over its source (tests and the test harness excluded).

// fallbackFile is the one file allowed to remove a download with its
// files: the stalled download a peer copy replaced.
const fallbackFile = "fallback.go"

// auditFile lists the rule violations in one parsed file.
func auditFile(fset *token.FileSet, f *ast.File, name string) []string {
	var out []string
	report := func(n ast.Node, what string) {
		out = append(out, fmt.Sprintf("%s: %s", fset.Position(n.Pos()), what))
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			auditCall(n, name, report)
		case *ast.CompositeLit:
			auditLiteral(n, name, report)
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "RootFolder" {
					report(n, "sets a root folder")
				}
			}
		}
		return true
	})
	return out
}

func auditCall(c *ast.CallExpr, name string, report func(ast.Node, string)) {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	switch {
	case sel.Sel.Name == "Delete":
		report(c, "calls Delete")
	case sel.Sel.Name == "Remove" && len(c.Args) >= 5 && !isFalse(c.Args[3]) && name != fallbackFile:
		report(c, "removes a download without proving its files stay")
	}
}

func auditLiteral(l *ast.CompositeLit, name string, report func(ast.Node, string)) {
	patch := isPatch(l.Type)
	for _, e := range l.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		key, _ := kvKey(kv, ok)
		switch {
		case patch && key == "RootFolder":
			report(l, "moves a library folder")
		case key == "DeleteFiles" && !isFalse(kv.Value) && name != fallbackFile:
			report(l, "deletes download files")
		}
	}
}

func kvKey(kv *ast.KeyValueExpr, ok bool) (string, bool) {
	if !ok {
		return "", false
	}
	id, ok := kv.Key.(*ast.Ident)
	if !ok {
		return "", false
	}
	return id.Name, true
}

func isPatch(t ast.Expr) bool {
	sel, ok := t.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Patch"
}

func isFalse(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "false"
}

func TestTheAuditFindsDeletionsAndMoves(t *testing.T) {
	src := `package x
func f() {
	lib.Delete(ctx, 1)
	q.Remove(ctx, 1, "cause", true, false)
	q.Remove(ctx, 1, "cause", del, false)
	_ = movies.Patch{RootFolder: &root}
	p.RootFolder = &root
	_ = queue.RemoveOptions{DeleteFiles: true}
	q.Remove(ctx, 1, "cause", false, true)
	_ = queue.RemoveOptions{DeleteFiles: false}
	_ = movies.AddRequest{RootFolder: ""}
}`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := auditFile(fset, f, "x.go")
	if len(got) != 6 {
		t.Fatalf("found %d:\n%s", len(got), strings.Join(got, "\n"))
	}
	if allowed := auditFile(fset, f, fallbackFile); len(allowed) != 3 {
		t.Fatalf("in the fallback found %d:\n%s", len(allowed), strings.Join(allowed, "\n"))
	}
}

func TestNoFederationCodeDeletesOrMovesMedia(t *testing.T) {
	fset := token.NewFileSet()
	var found []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == "fedtest":
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go"):
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		found = append(found, auditFile(fset, f, filepath.Base(path))...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		slices.Sort(found)
		t.Fatalf("deleting or moving media:\n%s", strings.Join(found, "\n"))
	}
}
