package script

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string, open Opener) *Script {
	t.Helper()
	sc, err := Parse([]byte(src), "test", open)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

// expr parses "{ INT a INT b a = <e> }" and returns the assigned expression.
func expr(t *testing.T, e string) Expr {
	t.Helper()
	sc := mustParse(t, "{ INT a INT b INT c a = "+e+" }", nil)
	return sc.Body.Stmts[len(sc.Body.Stmts)-1].(*Assign).Expr
}

// show renders an expression fully parenthesised.
func show(e Expr) string {
	switch n := e.(type) {
	case *Num:
		if n.IsFloat {
			return "f" + formatF(n.F)
		}
		return formatI(n.I)
	case *Str:
		return `"` + n.S + `"`
	case *VarRef:
		return n.Var.Name
	case *Unary:
		return "(" + n.Op + show(n.X) + ")"
	case *Binary:
		op := n.Op
		if n.Eager {
			op += "!"
		}
		return "(" + show(n.L) + " " + op + " " + show(n.R) + ")"
	case *Call:
		s := n.Name + "["
		for i, a := range n.Args {
			if i > 0 {
				s += ","
			}
			s += show(a)
		}
		return s + "]"
	}
	return "?"
}

func formatI(i int) string     { return strconv.Itoa(i) }
func formatF(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func TestPrecedenceAndAssociativity(t *testing.T) {
	cases := map[string]string{
		"1 + 2 * 3":        "(1 + (2 * 3))",
		"1 - 2 - 3":        "((1 - 2) - 3)",
		"8 / 4 / 2":        "((8 / 4) / 2)",
		"2 ^ 3 * 4":        "((2 ^ 3) * 4)",
		"2 * 3 ^ 2":        "(2 * (3 ^ 2))",
		"2 ^ 3 ^ 2":        "((2 ^ 3) ^ 2)",
		"a < b == c":       "((a < b) == c)",
		"a + 1 < b * 2":    "((a + 1) < (b * 2))",
		"a == 1 && b == 2": "((a == 1) && (b == 2))",
		"a || b && c":      "(a || (b && c))",
		"a && b || c":      "((a && b) || c)",
		"a || b || c":      "((a || b) || c)",
		"!a && b":          "((!a) && b)",
		"-a * 2":           "((-a) * 2)",
		"(1 + 2) * 3":      "((1 + 2) * 3)",
		`"x" == "y"`:       `("x" == "y")`,
		"1.5 + 2":          "(f1.5 + 2)",
	}
	for in, want := range cases {
		if got := show(expr(t, in)); got != want {
			t.Errorf("%s: got %s want %s", in, got, want)
		}
	}
}

func TestConditionLevel(t *testing.T) {
	cases := map[string]string{
		"a == 1":               "(a == 1)",
		"a && b && c":          "((a && b) && c)",
		"(a || b) && c":        "((a || b) &&! c)",
		"(a || b)":             "(a || b)",
		"(a + b) * 2 > 3":      "(((a + b) * 2) > 3)",
		"(a || b) && c || b":   "((a || b) &&! (c || b))",
		"((a || b) && c) || b": "(((a || b) &&! c) ||! b)",
	}
	for in, want := range cases {
		sc := mustParse(t, "{ INT a INT b INT c if ("+in+") exit }", nil)
		got := show(sc.Body.Stmts[len(sc.Body.Stmts)-1].(*If).Cond)
		if got != want {
			t.Errorf("%s: got %s want %s", in, got, want)
		}
	}
}

func TestStatements(t *testing.T) {
	sc := mustParse(t, `"X.sce"
{
	INT a, b = 2
	STRING s
	init { a = 1 }
	WAIT { FUNC("pause_script", 5) a = 3 }
	if (a == 1) { exit } else if (a == 2) a = 4 else { a = 5 }
	ACTION("give_task", a, "SPECIAL3", 1)
	ACTION("give_order", a, "MOVE", 1)
	ACTION("give_order", a, "bogus", 1)
	DIALOG("add_dialog", a, "hi")
}`, nil)
	if sc.Name != "X.sce" || len(sc.Vars) != 3 || sc.NumVars != 3 {
		t.Fatalf("name %q vars %d", sc.Name, len(sc.Vars))
	}
	st := sc.Body.Stmts
	ifs := st[len(st)-5].(*If)
	if len(ifs.Then) != 1 || len(ifs.Else) != 1 {
		t.Fatal("if shape")
	}
	if _, ok := ifs.Else[0].(*If); !ok {
		t.Fatal("else if")
	}
	ids := []int{}
	for _, s := range st[len(st)-4:] {
		ids = append(ids, s.(*CallStmt).Call.NameID)
	}
	if ids[0] != 103 || ids[1] != 5 || ids[2] != 0 || ids[3] != 0 {
		t.Fatalf("name ids %v", ids)
	}
}

func TestTaskIDs(t *testing.T) {
	for n, w := range map[string]int{"FOLLOW_UNIT": 10, "DEFEND_UNIT": 18, "RTS_ATTACK_ITEM": 17, "SPECIAL1": 101, "special5": 105, "nonsense": 0, "follow_unit": 10} {
		if g := TaskID(n); g != w {
			t.Errorf("%s: %d want %d", n, g, w)
		}
	}
	if OrderID("SPECIAL_MOVEMENT") != 22 || OrderID("x") != 0 || OrderID("special_movement") != 22 {
		t.Fatal("order ids")
	}
}

func TestErrors(t *testing.T) {
	bad := []string{
		`{ x = 1 }`,                      // variable not found
		`{ FUNC("no_such_function") }`,   // wrong function name
		`{ INT a a = 1 + }`,              // illegal expression
		`{ INT a a = (1 + 2 }`,           // unmatched paren
		`{ INT a if (a == 1 exit }`,      // condition not closed
		`{ INT a a = 5 % 2 }`,            // no % operator
		`{ WAIT { exit } }`,              // WAIT body restrictions
		`{ SCRIPT("x.sce") }`,            // no opener
		`{ FUNC("pause_script", "oops }`, // unterminated string
	}
	for _, s := range bad {
		if _, err := Parse([]byte(s), "t", nil); err == nil {
			t.Errorf("expected error for %s", s)
		}
	}
}

func TestIncludeAndScopes(t *testing.T) {
	files := map[string]string{
		"script/a.sce": "\"a\" { INT x x = 1 SCRIPT(\"script\\b.sce\") }",
		"script/b.sce": "{ INT x INT y y = 2 exit }",
		"loop.sce":     `{ SCRIPT("loop.sce") }`,
	}
	open := func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	}
	sc, err := Parse([]byte(files["script/a.sce"]), "a", open)
	if err != nil {
		t.Fatal(err)
	}
	inc := sc.Body.Stmts[len(sc.Body.Stmts)-1].(*Include)
	if inc.Path != "script/b.sce" || sc.NumVars != 3 || len(inc.Script.Vars) != 2 {
		t.Fatalf("include %+v numvars %d", inc, sc.NumVars)
	}
	if inc.Script.Vars[0].Slot == sc.Vars[0].Slot {
		t.Fatal("slots must be unique across files")
	}
	if _, err := Parse([]byte(files["loop.sce"]), "loop", open); err == nil {
		t.Fatal("expected include cycle error")
	}
}

func TestBuiltinTable(t *testing.T) {
	if len(Builtins) != 407 {
		t.Fatal(len(Builtins))
	}
	seen := map[int]bool{}
	for _, b := range Builtins {
		if b.ID < 1 || b.ID > 407 || seen[b.ID] {
			t.Fatalf("bad or duplicate id %d", b.ID)
		}
		seen[b.ID] = true
	}
	n := map[ResultType]int{}
	for _, b := range Builtins {
		n[b.Result]++
	}
	if n[Int] != 395 || n[Float] != 8 || n[String] != 4 {
		t.Fatalf("result types %v", n)
	}
	for id, name := range map[int]string{0x143: "give_order", 0x144: "stop_all_order", 0x146: "give_task", 0x147: "give_team_task", 0x14A: "pause_script", 0x78: "get_unit_name"} {
		if b, _ := ByID(id); b.Name != name {
			t.Errorf("%#x = %s want %s", id, b.Name, name)
		}
	}
}

func dataDir(t *testing.T) string {
	d := os.Getenv("JOA_DATA_DIR")
	if d == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	return d
}

// ciOpener resolves an install-relative path case-insensitively.
func ciOpener(root string) Opener {
	return func(p string) ([]byte, error) {
		dir := root
		parts := strings.Split(p, "/")
		for i, part := range parts {
			ents, err := os.ReadDir(dir)
			if err != nil {
				return nil, err
			}
			found := ""
			for _, e := range ents {
				if strings.EqualFold(e.Name(), part) {
					found = e.Name()
					break
				}
			}
			if found == "" {
				return nil, os.ErrNotExist
			}
			dir = filepath.Join(dir, found)
			_ = i
		}
		return os.ReadFile(dir)
	}
}

func TestParseAllScenarioScripts(t *testing.T) {
	root := dataDir(t)
	files, _ := filepath.Glob(filepath.Join(root, "script", "scenario", "*.sce"))
	if len(files) != 35 {
		t.Fatalf("found %d .sce files, want 35", len(files))
	}
	open := ciOpener(root)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(b, filepath.Base(f), open); err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
		}
	}
}

func TestParseAllUnitAIScripts(t *testing.T) {
	root := dataDir(t)
	b, err := os.ReadFile(filepath.Join(root, "script", "unit", "unitAI.res"))
	if err != nil {
		t.Fatal(err)
	}
	n := int(binary.LittleEndian.Uint32(b))
	if n != 18 {
		t.Fatalf("%d scripts, want 18", n)
	}
	off := func(i int) int { return int(binary.LittleEndian.Uint32(b[4+38*i+34:])) }
	for i := 0; i < n; i++ {
		raw := b[4+38*i : 4+38*i+34]
		name := string(raw[:bytes.IndexByte(raw, 0)])
		if _, err := Parse(b[off(i):off(i+1)], name, nil); err != nil {
			t.Errorf("unitAI.res/%s: %v", name, err)
		}
	}
}
