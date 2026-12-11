package script

import (
	"fmt"
	"strconv"
	"strings"
)

// Opener returns the bytes of an included script. The path has backslashes
// converted to '/' (e.g. "script/scenario/S1L1_tactic.sce").
type Opener func(path string) ([]byte, error)

// Error is a parse error with the file and line.
type Error struct {
	File string
	Line int
	Msg  string
}

func (e *Error) Error() string {
	if e.File != "" {
		return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg)
	}
	return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
}

const maxIncludeDepth = 16

type shared struct {
	open  Opener
	slots int
	stack []string
}

type parser struct {
	sh   *shared
	ts   []Token
	p    int
	file string
	vars map[string]*Var
	sc   *Script
}

// Parse parses src. name labels errors. open resolves SCRIPT("file")
// includes at parse time; it may be nil when the script has none.
func Parse(src []byte, name string, open Opener) (*Script, error) {
	sh := &shared{open: open}
	sc, err := parseFile(sh, src, name)
	if err != nil {
		return nil, err
	}
	sc.NumVars = sh.slots
	return sc, nil
}

func parseFile(sh *shared, src []byte, file string) (*Script, error) {
	ts, err := Lex(src)
	if err != nil {
		return nil, &Error{File: file, Line: lexLine(err), Msg: err.Error()}
	}
	ps := &parser{sh: sh, ts: ts, file: file, vars: map[string]*Var{}, sc: &Script{Path: file}}
	if err := ps.file_(); err != nil {
		return nil, err
	}
	return ps.sc, nil
}

func lexLine(err error) int {
	var n int
	fmt.Sscanf(err.Error(), "line %d:", &n)
	return n
}

func (ps *parser) errf(line int, f string, a ...any) error {
	return &Error{File: ps.file, Line: line, Msg: fmt.Sprintf(f, a...)}
}

func (ps *parser) peek() Token { return ps.ts[ps.p] }
func (ps *parser) next() Token {
	t := ps.ts[ps.p]
	if t.Kind != TEOF {
		ps.p++
	}
	return t
}
func (ps *parser) isP(s string) bool {
	t := ps.peek()
	return t.Kind == TPunct && t.S == s
}
func (ps *parser) isW(s string) bool {
	t := ps.peek()
	return t.Kind == TIdent && t.S == s
}
func (ps *parser) expectP(s string) error {
	t := ps.peek()
	if t.Kind != TPunct || t.S != s {
		return ps.errf(t.Line, "expected %q, got %s", s, t)
	}
	ps.p++
	return nil
}

// file := ( STRING? block )+
func (ps *parser) file_() error {
	var blocks []*Block
	for ps.peek().Kind != TEOF {
		if ps.peek().Kind == TString {
			n := ps.next().S
			if ps.sc.Name == "" {
				ps.sc.Name = n
			}
		}
		b, err := ps.block()
		if err != nil {
			return err
		}
		blocks = append(blocks, b)
	}
	switch len(blocks) {
	case 0:
		return ps.errf(1, "empty script")
	case 1:
		ps.sc.Body = blocks[0]
	default:
		nb := &Block{Line: blocks[0].Line}
		for _, b := range blocks {
			nb.Stmts = append(nb.Stmts, b)
		}
		ps.sc.Body = nb
	}
	return nil
}

func (ps *parser) block() (*Block, error) {
	open := ps.peek()
	if err := ps.expectP("{"); err != nil {
		return nil, err
	}
	b := &Block{Line: open.Line}
	for !ps.isP("}") {
		if ps.peek().Kind == TEOF {
			return nil, ps.errf(open.Line, "unexpected end of file in block")
		}
		if ps.isP(";") {
			ps.p++
			continue
		}
		s, err := ps.stmt()
		if err != nil {
			return nil, err
		}
		b.Stmts = append(b.Stmts, s...)
	}
	ps.p++
	return b, nil
}

// body parses the statement after if/else, flattening a block.
func (ps *parser) body() ([]Stmt, error) {
	if ps.isP("{") {
		b, err := ps.block()
		if err != nil {
			return nil, err
		}
		return b.Stmts, nil
	}
	return ps.stmt()
}

// stmt returns a statement list (a declaration list yields several).
func (ps *parser) stmt() ([]Stmt, error) {
	t := ps.peek()
	if t.Kind == TPunct && t.S == "{" {
		b, err := ps.block()
		return []Stmt{b}, err
	}
	if t.Kind != TIdent {
		return nil, ps.errf(t.Line, "unexpected %s at statement start", t)
	}
	switch t.S {
	case "INT", "STRING", "FLOAT":
		return ps.decl()
	case "init":
		ps.p++
		b, err := ps.block()
		if err != nil {
			return nil, err
		}
		return []Stmt{&Init{Line: t.Line, Body: b}}, nil
	case "WAIT":
		ps.p++
		return ps.wait(t)
	case "exit":
		ps.p++
		return []Stmt{&Exit{Line: t.Line}}, nil
	case "if":
		ps.p++
		return ps.ifStmt(t)
	case "SCRIPT":
		ps.p++
		return ps.include(t)
	case "FUNC", "DIALOG", "CAMERA", "ACTION":
		c, err := ps.call()
		if err != nil {
			return nil, err
		}
		return []Stmt{&CallStmt{Line: t.Line, Call: c}}, nil
	}
	// The original keyword table 0xA21528 (i33 3) also holds ID, RESET, SPEAKER,
	// UNIT, OBJECT, CHOICE, GOTO and EVENTSYSTEM. No shipped script uses them
	// (0 of 353 files), so they fall through to the assignment path below and
	// raise "Variable not found", on purpose. If they are ever added: ID n {}
	// = block with id; RESET {} = run-once block; SPEAKER/UNIT/OBJECT : "s" and
	// CHOICE { "s", ... } = no-ops returning 1; GOTO : n = jump to the root
	// level ID n block (code 2, unknown id -2). The original exit returns -1,
	// not 2 (0x6409D0).
	// assignment
	ps.p++
	v, ok := ps.vars[strings.ToLower(t.S)]
	if !ok {
		return nil, ps.errf(t.Line, "Variable not found ! (%s)", t.S)
	}
	if err := ps.expectP("="); err != nil {
		return nil, err
	}
	e, err := ps.mathExpr()
	if err != nil {
		return nil, err
	}
	return []Stmt{&Assign{Line: t.Line, Var: v, Expr: e}}, nil
}

func (ps *parser) decl() ([]Stmt, error) {
	kw := ps.next()
	typ := Int
	switch kw.S {
	case "STRING":
		typ = String
	case "FLOAT":
		typ = Float
	}
	var out []Stmt
	for {
		id := ps.next()
		if id.Kind != TIdent {
			return nil, ps.errf(id.Line, "expected variable name, got %s", id)
		}
		v, ok := ps.vars[strings.ToLower(id.S)]
		if !ok {
			v = &Var{Name: id.S, Type: typ, Slot: ps.sh.slots}
			ps.sh.slots++
			ps.vars[strings.ToLower(id.S)] = v
			ps.sc.Vars = append(ps.sc.Vars, v)
		}
		d := &Decl{Line: id.Line, Var: v}
		if ps.isP("=") {
			ps.p++
			e, err := ps.mathExpr()
			if err != nil {
				return nil, err
			}
			d.Init = e
		}
		out = append(out, d)
		if !ps.isP(",") {
			return out, nil
		}
		ps.p++
	}
}

func (ps *parser) wait(t Token) ([]Stmt, error) {
	b, err := ps.block()
	if err != nil {
		return nil, err
	}
	for _, s := range b.Stmts {
		switch s.(type) {
		case *CallStmt, *Assign:
		default:
			return nil, ps.errf(s.StmtLine(), "WAIT may contain only FUNC/DIALOG/CAMERA/ACTION calls and assignments")
		}
	}
	return []Stmt{&Wait{Line: t.Line, Stmts: b.Stmts}}, nil
}

func (ps *parser) ifStmt(t Token) ([]Stmt, error) {
	if err := ps.expectP("("); err != nil {
		return nil, err
	}
	cond, err := ps.cond()
	if err != nil {
		return nil, err
	}
	if !ps.isP(")") {
		return nil, ps.errf(ps.peek().Line, "Conditions must be ended with ) (got %s)", ps.peek())
	}
	ps.p++
	n := &If{Line: t.Line, Cond: cond}
	if n.Then, err = ps.body(); err != nil {
		return nil, err
	}
	if ps.isW("else") {
		ps.p++
		if n.Else, err = ps.body(); err != nil {
			return nil, err
		}
	}
	return []Stmt{n}, nil
}

func (ps *parser) include(t Token) ([]Stmt, error) {
	if err := ps.expectP("("); err != nil {
		return nil, err
	}
	f := ps.next()
	if f.Kind != TString {
		return nil, ps.errf(f.Line, "expected script file name")
	}
	if err := ps.expectP(")"); err != nil {
		return nil, err
	}
	path := strings.ReplaceAll(f.S, "\\", "/")
	if ps.sh.open == nil {
		return nil, ps.errf(t.Line, "Cannot open script %s (no opener)", f.S)
	}
	key := strings.ToLower(path)
	for _, s := range ps.sh.stack {
		if s == key {
			return nil, ps.errf(t.Line, "recursive SCRIPT include of %s", f.S)
		}
	}
	if len(ps.sh.stack) >= maxIncludeDepth {
		return nil, ps.errf(t.Line, "SCRIPT includes nested too deeply")
	}
	src, err := ps.sh.open(path)
	if err != nil {
		return nil, ps.errf(t.Line, "Cannot open script %s: %v", f.S, err)
	}
	ps.sh.stack = append(ps.sh.stack, key)
	sub, err := parseFile(ps.sh, src, path)
	ps.sh.stack = ps.sh.stack[:len(ps.sh.stack)-1]
	if err != nil {
		return nil, err
	}
	return []Stmt{&Include{Line: t.Line, Path: path, Script: sub}}, nil
}

func (ps *parser) call() (*Call, error) {
	kw := ps.next()
	c := &Call{Line: kw.Line}
	switch kw.S {
	case "FUNC":
		c.Kind = KindFunc
	case "DIALOG":
		c.Kind = KindDialog
	case "CAMERA":
		c.Kind = KindCamera
	case "ACTION":
		c.Kind = KindAction
	}
	if err := ps.expectP("("); err != nil {
		return nil, err
	}
	name := ps.next()
	if name.Kind != TString {
		return nil, ps.errf(name.Line, "Expecting a quoted function name after %s(", kw.S)
	}
	b, ok := Lookup(name.S)
	if !ok {
		return nil, ps.errf(name.Line, "Wrong function name (%s)!", name.S)
	}
	c.Name, c.ID, c.Result = b.Name, b.ID, b.Result
	for ps.isP(",") {
		ps.p++
		e, err := ps.mathExpr()
		if err != nil {
			return nil, err
		}
		c.Args = append(c.Args, e)
	}
	if err := ps.expectP(")"); err != nil {
		return nil, err
	}
	// Parse-time order/task name resolution (arg #2, a string literal).
	if len(c.Args) >= 2 {
		if s, ok := c.Args[1].(*Str); ok {
			switch c.ID {
			case IDGiveOrder:
				c.NameID = OrderID(s.S)
			case IDGiveTask, IDGiveTeamTask:
				c.NameID = TaskID(s.S)
			}
		}
	}
	return c, nil
}

// cond parses an if(...) condition up to (not including) the closing ')':
//
//	cond := operand [ ('&&'|'||') operand2 ]
//
// operand is '(' cond ')' when the next token is '(' (and what follows the
// ')' is a logical operator or the end), otherwise a whole math expression.
// Both operands are evaluated at this level (Eager).
func (ps *parser) cond() (Expr, error) {
	if ps.isP("(") {
		save := ps.p
		ps.p++
		c1, err := ps.cond()
		if err == nil && ps.isP(")") {
			ps.p++
			switch {
			case ps.isP(")"):
				return c1, nil
			case ps.isP("&&") || ps.isP("||"):
				op := ps.next().S
				rhs, err := ps.mathExpr()
				if err != nil {
					return nil, err
				}
				return &Binary{Op: op, L: c1, R: rhs, Eager: true}, nil
			}
		}
		ps.p = save // a math expression that merely starts with '('
	}
	return ps.mathExpr()
}

var binPrio = map[string]int{
	"^": 6, "*": 5, "/": 5, "+": 4, "-": 4,
	"<": 3, ">": 3, "<=": 3, ">=": 3, "==": 3, "!=": 3,
	"&&": 2, "||": 1,
}

// mathExpr is the shunting-yard equivalent: precedence climbing with all
// operators left-associative (pop while top priority >= current).
func (ps *parser) mathExpr() (Expr, error) { return ps.binary(1) }

func (ps *parser) binary(min int) (Expr, error) {
	l, err := ps.unary()
	if err != nil {
		return nil, err
	}
	for {
		t := ps.peek()
		if t.Kind != TPunct {
			return l, nil
		}
		pr, ok := binPrio[t.S]
		if !ok || pr < min {
			return l, nil
		}
		ps.p++
		r, err := ps.binary(pr + 1)
		if err != nil {
			return nil, err
		}
		l = &Binary{Op: t.S, L: l, R: r}
	}
}

func (ps *parser) unary() (Expr, error) {
	t := ps.peek()
	switch t.Kind {
	case TPunct:
		switch t.S {
		case "!", "-":
			ps.p++
			x, err := ps.unary()
			if err != nil {
				return nil, err
			}
			return &Unary{Op: t.S, X: x}, nil
		case "(":
			ps.p++
			e, err := ps.mathExpr()
			if err != nil {
				return nil, err
			}
			if !ps.isP(")") {
				return nil, ps.errf(ps.peek().Line, "Unmatched opening parenthesis")
			}
			ps.p++
			return e, nil
		case ")":
			return nil, ps.errf(t.Line, "Unmatched closing parenthesis")
		}
	case TInt:
		ps.p++
		n, err := strconv.ParseInt(t.S, 10, 64)
		if err != nil {
			return nil, ps.errf(t.Line, "bad integer %q", t.S)
		}
		return &Num{I: int(int32(n))}, nil
	case TFloat:
		ps.p++
		f, err := strconv.ParseFloat(t.S, 64)
		if err != nil {
			return nil, ps.errf(t.Line, "bad number %q", t.S)
		}
		return &Num{IsFloat: true, F: f}, nil
	case TString:
		ps.p++
		return &Str{S: t.S}, nil
	case TIdent:
		switch t.S {
		case "FUNC", "DIALOG", "CAMERA", "ACTION":
			return ps.call()
		}
		ps.p++
		v, ok := ps.vars[strings.ToLower(t.S)]
		if !ok {
			return nil, ps.errf(t.Line, "Variable not found ! (%s)", t.S)
		}
		return &VarRef{Var: v}, nil
	}
	return nil, ps.errf(t.Line, "Illegal expression: unexpected %s", t)
}
