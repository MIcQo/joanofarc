package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `package p

type vec [3]float32

func f(a, b, c float32, v vec, d float64, i, j, k int) float32 {
	x := a*b + c                // 1
	x = c - (a * b)             // 2
	x += a * b                  // 3
	x = float32(a*b) + c        // fenced
	_ = a*b*c                   // no add
	_ = d*d + d                 // float64: not checked
	_ = i*j + k                 // int
	x = v[0]*v[0] + v[1]*v[1]   // 4 (both products fenced by -fix)
	const k2 = 2.0 * 3.0 + 1    // constant
	return x + k2
}
`

func TestFMAFenceUnfencedAndFix(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.go")
	if err := os.WriteFile(path, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	check := func() ([]string, map[string][]edit) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
		if _, err := (&types.Config{Importer: importer.Default()}).Check("p", fset, []*ast.File{f}, info); err != nil {
			t.Fatal(err)
		}
		edits := map[string][]edit{}
		return unfenced(fset, info, f, edits), edits
	}
	got, edits := check()
	if len(got) != 4 {
		t.Fatalf("found %d: %v", len(got), got)
	}
	for i, line := range []string{":6:", ":7:", ":8:", ":13:"} {
		if !strings.Contains(got[i], line) {
			t.Errorf("report %d = %s, want line %s", i, got[i], line)
		}
	}
	if err := applyEdits(edits); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	for _, want := range []string{"x := float32(a*b) + c", "x = c - float32(a*b)", "x += float32(a * b)",
		"x = float32(v[0]*v[0]) + float32(v[1]*v[1])"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("fixed source lacks %q:\n%s", want, b)
		}
	}
	if again, _ := check(); len(again) != 0 {
		t.Fatalf("fixed source still reports %v", again)
	}
}

const sampleLocals = `package p

var g float32

type s struct{ f float32 }

func f(a, b, c float32, o s) float32 {
	t := a * b    // held product
	x := t + c    // 1: stored product added later
	var u = a * b // held product
	x -= u        // 2
	w := a * b    // held product
	w += c        // 3: the held local is the += target
	g = a * b     // package variable: not tracked
	x = g + c
	o.f = a * b   // field: not tracked
	x = o.f + c
	v := float32(a * b)
	x = v + c     // fenced at the store
	q := a * b
	x = q * c     // held but never added
	return x + w + t
}
`

// A float32 product stored in a local and added in a later statement can
// still be fused (the Go spec allows fusing across statements): the fence
// tracks such locals and -fix converts the product at the store.
func TestFMAFenceProductLocals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.go")
	if err := os.WriteFile(path, []byte(sampleLocals), 0o644); err != nil {
		t.Fatal(err)
	}
	check := func() ([]string, map[string][]edit) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
			Uses: map[*ast.Ident]types.Object{}}
		if _, err := (&types.Config{Importer: importer.Default()}).Check("p", fset, []*ast.File{f}, info); err != nil {
			t.Fatal(err)
		}
		edits := map[string][]edit{}
		return unfenced(fset, info, f, edits), edits
	}
	got, edits := check()
	want := []string{":9:", ":11:", ":13:", ":22:", ":22:"}
	if len(got) != len(want) {
		t.Fatalf("found %d: %v", len(got), got)
	}
	for i, line := range want {
		if !strings.Contains(got[i], line) {
			t.Errorf("report %d = %s, want line %s", i, got[i], line)
		}
	}
	if err := applyEdits(edits); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	for _, want := range []string{"t := float32(a * b)", "var u = float32(a * b)", "w := float32(a * b)",
		"g = a * b", "o.f = a * b", "q := a * b"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("fixed source lacks %q:\n%s", want, b)
		}
	}
	if again, _ := check(); len(again) != 0 {
		t.Fatalf("fixed source still reports %v", again)
	}
}
