// fmafence is the FMA-contraction fence of docs/09-testing-strategy.md
// §6: Go may fuse a float multiply-add into one FMA instruction (arm64,
// amd64 v3+), which rounds differently from the original's store points.
// Simulation code must round the product explicitly, float32(a*b) + c (the
// Go spec forbids fusing across an explicit conversion). This tool
// type-checks the given packages and reports every float32 addition or
// subtraction (also += and -=) with an unconverted float32 product operand.
// The Go spec allows fusing across statements, so a function-local float32
// variable that is assigned an unconverted product (t := a*b) counts as a
// product operand wherever it is added or subtracted later (t + c, x -= t,
// t += c); -fix fences the product at the assignment (t := float32(a*b)).
//
// usage: joa-tools fmafence [-fix] ./internal/gameplay/... ./internal/physics/...
//
// -fix rewrites the reported products in place (float32(a*b), or float32
// before the parentheses of (a*b)).
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func runFMAFence(args []string, stdout io.Writer) error {
	fix := len(args) > 0 && args[0] == "-fix"
	if fix {
		args = args[1:]
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: joa-tools fmafence [-fix] <package patterns>")
	}
	dirs, err := packageDirs(args)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "source", nil)
	var found []string
	edits := map[string][]edit{}
	for _, dir := range dirs {
		f, err := checkDir(fset, imp, dir, edits)
		if err != nil {
			return err
		}
		found = append(found, f...)
	}
	if fix {
		if err := applyEdits(edits); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "fmafence: fenced %d multiply-add(s)\n", len(found))
		return nil
	}
	sort.Strings(found)
	for _, f := range found {
		fmt.Fprintln(stdout, f)
	}
	if len(found) > 0 {
		return fmt.Errorf("fmafence: %d unfenced float32 multiply-add(s); write float32(a*b) + c", len(found))
	}
	return nil
}

// packageDirs lists the directories of the patterns (go list).
func packageDirs(patterns []string) ([]string, error) {
	out, err := exec.Command("go", append([]string{"list", "-f", "{{.Dir}}"}, patterns...)...).Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	return strings.Fields(string(bytes.TrimSpace(out))), nil
}

// checkDir type-checks the non-test files of one package directory.
func checkDir(fset *token.FileSet, imp types.Importer, dir string, edits map[string][]edit) ([]string, error) {
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range pkgs {
		var files []*ast.File
		for _, f := range p.Files {
			files = append(files, f)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
		var typeErrs []error
		conf := types.Config{Importer: imp, Error: func(err error) { typeErrs = append(typeErrs, err) }}
		conf.Check(dir, fset, files, info)
		if len(typeErrs) > 0 {
			// Without full types a product could be missed: fail loudly.
			return nil, fmt.Errorf("%s: type check: %v", dir, typeErrs[0])
		}
		for _, f := range files {
			out = append(out, unfenced(fset, info, f, edits)...)
		}
	}
	return out, nil
}

func isFloat32(info *types.Info, e ast.Expr) bool {
	tv, ok := info.Types[e]
	if !ok || tv.Value != nil { // constants fold at compile time
		return false
	}
	b, ok := tv.Type.Underlying().(*types.Basic)
	return ok && b.Kind() == types.Float32
}

// product reports whether e (parentheses stripped) is a float32 a*b.
func product(info *types.Info, e ast.Expr) bool {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p.X
	}
	b, ok := e.(*ast.BinaryExpr)
	return ok && b.Op == token.MUL && isFloat32(info, b)
}

// edit inserts text at a byte offset of a file.
type edit struct {
	off  int
	text string
}

// fence queues the conversion of product e; a product already queued (a
// local fenced for several uses) is not queued twice.
func fence(fset *token.FileSet, e ast.Expr, edits map[string][]edit) {
	p := fset.Position(e.Pos())
	for _, q := range edits[p.Filename] {
		if q.off == p.Offset && (q.text == "float32" || q.text == "float32(") {
			return
		}
	}
	if _, ok := e.(*ast.ParenExpr); ok {
		edits[p.Filename] = append(edits[p.Filename], edit{p.Offset, "float32"})
		return
	}
	end := fset.Position(e.End())
	edits[p.Filename] = append(edits[p.Filename], edit{p.Offset, "float32("}, edit{end.Offset, ")"})
}

// productLocals maps every function-local float32 variable of f that is
// assigned an unconverted float32 product (x := a*b, x = a*b, var x = a*b)
// to those product expressions.
func productLocals(info *types.Info, f *ast.File) map[types.Object][]ast.Expr {
	out := map[types.Object][]ast.Expr{}
	note := func(id *ast.Ident, rhs ast.Expr) {
		if id == nil || id.Name == "_" || !product(info, rhs) {
			return
		}
		obj := info.ObjectOf(id)
		v, ok := obj.(*types.Var)
		if !ok || v.IsField() || v.Parent() == nil || v.Parent() == v.Pkg().Scope() {
			return
		}
		out[obj] = append(out[obj], rhs)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if (x.Tok == token.DEFINE || x.Tok == token.ASSIGN) && len(x.Lhs) == len(x.Rhs) {
				for i, l := range x.Lhs {
					id, _ := l.(*ast.Ident)
					note(id, x.Rhs[i])
				}
			}
		case *ast.ValueSpec:
			if len(x.Names) == len(x.Values) {
				for i, id := range x.Names {
					note(id, x.Values[i])
				}
			}
		}
		return true
	})
	return out
}

// applyEdits rewrites the files, last offset first, then gofmts them.
func applyEdits(edits map[string][]edit) error {
	for name, es := range edits {
		b, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		sort.SliceStable(es, func(i, j int) bool { return es[i].off > es[j].off })
		for _, e := range es {
			b = append(b[:e.off], append([]byte(e.text), b[e.off:]...)...)
		}
		if b, err = format.Source(b); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := os.WriteFile(name, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func unfenced(fset *token.FileSet, info *types.Info, f *ast.File, edits map[string][]edit) []string {
	var out []string
	locals := productLocals(info, f)
	// held returns the products stored in e when e (parentheses stripped)
	// is a product-holding local.
	held := func(e ast.Expr) []ast.Expr {
		for {
			p, ok := e.(*ast.ParenExpr)
			if !ok {
				break
			}
			e = p.X
		}
		id, ok := e.(*ast.Ident)
		if !ok || !isFloat32(info, id) {
			return nil
		}
		return locals[info.ObjectOf(id)]
	}
	report := func(n ast.Node, ops ...ast.Expr) {
		for _, o := range ops {
			if product(info, o) {
				fence(fset, o, edits)
			}
			for _, h := range held(o) {
				fence(fset, h, edits)
			}
		}
		p := fset.Position(n.Pos())
		rel := p.Filename
		if wd, err := os.Getwd(); err == nil {
			if r, err := filepath.Rel(wd, p.Filename); err == nil {
				rel = r
			}
		}
		out = append(out, fmt.Sprintf("%s:%d:%d: unfenced float32 multiply-add", rel, p.Line, p.Column))
	}
	mulOperand := func(e ast.Expr) bool { return product(info, e) || len(held(e)) > 0 }
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BinaryExpr:
			if (x.Op == token.ADD || x.Op == token.SUB) && isFloat32(info, x) &&
				(mulOperand(x.X) || mulOperand(x.Y)) {
				report(x, x.X, x.Y)
			}
		case *ast.AssignStmt:
			if (x.Tok == token.ADD_ASSIGN || x.Tok == token.SUB_ASSIGN) && len(x.Rhs) == 1 &&
				isFloat32(info, x.Lhs[0]) && (mulOperand(x.Rhs[0]) || len(held(x.Lhs[0])) > 0) {
				report(x, x.Lhs[0], x.Rhs[0])
			}
		}
		return true
	})
	return out
}
