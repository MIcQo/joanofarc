// Package script is the Phase 4 parser spike for scenario scripts (.sce) and the
// script payloads of unitAI.res (S08). It validates the grammar documented in
// src/docs/subsystems/S08-scenario-scripting.md; it does not execute scripts.
package script

import (
	"fmt"
	"strings"
)

// Token kinds.
type Kind int

const (
	EOF Kind = iota
	Ident
	Number
	String
	Punct
)

type Token struct {
	K    Kind
	S    string
	Line int
}

// Lex tokenises Windows-1252 text (bytes are passed through; only ASCII matters
// for the grammar). Comments: // to end of line.
func Lex(src []byte) ([]Token, error) {
	var ts []Token
	line := 1
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == 0: // banked text payloads (RES38) are NUL-terminated C strings
			i = len(src)
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '"':
			j := i + 1
			for j < len(src) && src[j] != '"' {
				if src[j] == '\n' {
					return nil, fmt.Errorf("line %d: unterminated string", line)
				}
				j++
			}
			if j >= len(src) {
				return nil, fmt.Errorf("line %d: unterminated string", line)
			}
			ts = append(ts, Token{String, string(src[i+1 : j]), line})
			i = j + 1
		case c >= '0' && c <= '9' || (c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9'):
			j := i
			for j < len(src) && (src[j] >= '0' && src[j] <= '9' || src[j] == '.') {
				j++
			}
			ts = append(ts, Token{Number, string(src[i:j]), line})
			i = j
		case c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z':
			j := i
			for j < len(src) && (src[j] == '_' || src[j] >= 'A' && src[j] <= 'Z' || src[j] >= 'a' && src[j] <= 'z' || src[j] >= '0' && src[j] <= '9') {
				j++
			}
			ts = append(ts, Token{Ident, string(src[i:j]), line})
			i = j
		default:
			two := ""
			if i+1 < len(src) {
				two = string(src[i : i+2])
			}
			switch two {
			case "==", "!=", "<=", ">=", "&&", "||":
				ts = append(ts, Token{Punct, two, line})
				i += 2
				continue
			}
			if strings.ContainsRune("(){}[],=<>!+-*/%;", rune(c)) {
				ts = append(ts, Token{Punct, string(c), line})
				i++
				continue
			}
			return nil, fmt.Errorf("line %d: unexpected character %q", line, c)
		}
	}
	ts = append(ts, Token{EOF, "", line})
	return ts, nil
}

// Stats collects what the parser saw.
type Stats struct {
	Calls      map[string]map[string]int // kind (FUNC/ACTION/DIALOG/CAMERA) → name → count
	Scripts    []string                  // SCRIPT("file") includes
	Waits, Ifs int
	Vars       map[string]bool
}

type parser struct {
	ts []Token
	p  int
	st *Stats
}

func (ps *parser) peek() Token { return ps.ts[ps.p] }
func (ps *parser) next() Token { t := ps.ts[ps.p]; ps.p++; return t }
func (ps *parser) is(s string) bool {
	t := ps.peek()
	return (t.K == Punct || t.K == Ident) && t.S == s
}
func (ps *parser) expect(s string) error {
	if !ps.is(s) {
		t := ps.peek()
		return fmt.Errorf("line %d: expected %q, got %q", t.Line, s, t.S)
	}
	ps.p++
	return nil
}

var callKinds = map[string]bool{"FUNC": true, "ACTION": true, "DIALOG": true, "CAMERA": true}

// Parse checks a whole file: one or more blocks, each optionally preceded by a
// quoted name ("S1L1.sce" { … } or "HUMAN_ARCHER" { … }).
func Parse(src []byte) (*Stats, error) {
	ts, err := Lex(src)
	if err != nil {
		return nil, err
	}
	st := &Stats{Calls: map[string]map[string]int{}, Vars: map[string]bool{}}
	ps := &parser{ts: ts, st: st}
	for ps.peek().K != EOF {
		if ps.peek().K == String {
			ps.next()
		}
		if err := ps.block(); err != nil {
			return st, err
		}
	}
	return st, nil
}

func (ps *parser) block() error {
	if err := ps.expect("{"); err != nil {
		return err
	}
	for !ps.is("}") {
		if ps.peek().K == EOF {
			return fmt.Errorf("unexpected EOF in block")
		}
		if err := ps.stmt(); err != nil {
			return err
		}
	}
	ps.p++
	return nil
}

func (ps *parser) stmt() error {
	t := ps.peek()
	switch {
	case t.K == Punct && t.S == "{":
		return ps.block()
	case t.K == Punct && t.S == ";":
		ps.p++
		return nil
	case t.K != Ident:
		return fmt.Errorf("line %d: unexpected %q at statement start", t.Line, t.S)
	}
	switch t.S {
	case "INT", "STRING", "FLOAT":
		ps.p++
		for {
			v := ps.next()
			if v.K != Ident {
				return fmt.Errorf("line %d: expected variable name", v.Line)
			}
			ps.st.Vars[v.S] = true
			if ps.is("=") { // initialiser
				ps.p++
				if err := ps.expr(); err != nil {
					return err
				}
			}
			if !ps.is(",") {
				return nil
			}
			ps.p++
		}
	case "init":
		ps.p++
		return ps.block()
	case "WAIT":
		ps.p++
		ps.st.Waits++
		return ps.block()
	case "exit":
		ps.p++
		return nil
	case "if":
		ps.p++
		ps.st.Ifs++
		if err := ps.expect("("); err != nil {
			return err
		}
		if err := ps.expr(); err != nil {
			return err
		}
		if err := ps.expect(")"); err != nil {
			return err
		}
		if err := ps.stmt(); err != nil { // block (or single statement)
			return err
		}
		if ps.is("else") {
			ps.p++
			return ps.stmt() // "else if (…)" or "else { … }"
		}
		return nil
	case "SCRIPT":
		ps.p++
		if err := ps.expect("("); err != nil {
			return err
		}
		f := ps.next()
		if f.K != String {
			return fmt.Errorf("line %d: expected script file name", f.Line)
		}
		ps.st.Scripts = append(ps.st.Scripts, f.S)
		return ps.expect(")")
	}
	if callKinds[t.S] {
		return ps.call()
	}
	// assignment: ident = expr   (array element: ident[expr] = expr)
	ps.p++
	if ps.is("[") {
		ps.p++
		if err := ps.expr(); err != nil {
			return err
		}
		if err := ps.expect("]"); err != nil {
			return err
		}
	}
	if err := ps.expect("="); err != nil {
		return fmt.Errorf("line %d: unknown statement %q (%v)", t.Line, t.S, err)
	}
	return ps.expr()
}

func (ps *parser) call() error {
	kind := ps.next().S
	if err := ps.expect("("); err != nil {
		return err
	}
	name := ps.next()
	if name.K != String {
		return fmt.Errorf("line %d: %s needs a quoted name first", name.Line, kind)
	}
	if ps.st.Calls[kind] == nil {
		ps.st.Calls[kind] = map[string]int{}
	}
	ps.st.Calls[kind][name.S]++
	for ps.is(",") {
		ps.p++
		if err := ps.expr(); err != nil {
			return err
		}
	}
	return ps.expect(")")
}

var binops = map[string]bool{"+": true, "-": true, "*": true, "/": true, "%": true, "==": true, "!=": true,
	"<": true, ">": true, "<=": true, ">=": true, "&&": true, "||": true}

func (ps *parser) expr() error {
	if err := ps.unary(); err != nil {
		return err
	}
	for ps.peek().K == Punct && binops[ps.peek().S] {
		ps.p++
		if err := ps.unary(); err != nil {
			return err
		}
	}
	return nil
}

func (ps *parser) unary() error {
	for ps.is("!") || ps.is("-") {
		ps.p++
	}
	t := ps.peek()
	switch {
	case t.K == Number || t.K == String:
		ps.p++
		return nil
	case t.K == Punct && t.S == "(":
		ps.p++
		if err := ps.expr(); err != nil {
			return err
		}
		return ps.expect(")")
	case t.K == Ident && callKinds[t.S]:
		return ps.call()
	case t.K == Ident:
		ps.p++
		if ps.is("[") {
			ps.p++
			if err := ps.expr(); err != nil {
				return err
			}
			return ps.expect("]")
		}
		return nil
	}
	return fmt.Errorf("line %d: unexpected %q in expression", t.Line, t.S)
}
