// Package script parses the scenario script language (.sce files and the
// payloads of unitAI.res) into an AST (S08 §2, docs/ghidra/g1-script-vm.md).
// It does not execute anything; the interpreter lives in internal/gameplay/script.
package script

import "fmt"

// TokKind is a lexical token class.
type TokKind int

// Token kinds.
const (
	TEOF TokKind = iota
	TIdent
	TInt
	TFloat
	TString
	TPunct
)

// Token is one lexeme. Strings keep their Windows-1252 bytes unchanged.
type Token struct {
	Kind TokKind
	S    string
	Line int
}

func (t Token) String() string {
	switch t.Kind {
	case TEOF:
		return "end of file"
	case TString:
		return fmt.Sprintf("%q", t.S)
	}
	return fmt.Sprintf("%q", t.S)
}

// Lex splits Windows-1252 source into tokens. Comments run from // to the end
// of the line; CRLF and tabs are whitespace; a NUL (the terminator of banked
// payloads) ends the input. The pow operator is written '^' (token table 0xA214C8, i30e);
// there is no '%' operator.
func Lex(src []byte) ([]Token, error) {
	var ts []Token
	line := 1
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == 0:
			i = len(src)
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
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
			ts = append(ts, Token{TString, string(src[i+1 : j]), line})
			i = j + 1
		case isDigit(c) || (c == '.' && i+1 < len(src) && isDigit(src[i+1])):
			j := i
			float := false
			for j < len(src) && (isDigit(src[j]) || src[j] == '.') {
				if src[j] == '.' {
					float = true
				}
				j++
			}
			k := TInt
			if float {
				k = TFloat
			}
			ts = append(ts, Token{k, string(src[i:j]), line})
			i = j
		case c == '_' || isAlpha(c):
			j := i
			for j < len(src) && (src[j] == '_' || isAlpha(src[j]) || isDigit(src[j])) {
				j++
			}
			ts = append(ts, Token{TIdent, string(src[i:j]), line})
			i = j
		default:
			if i+1 < len(src) {
				switch two := string(src[i : i+2]); two {
				case "==", "!=", "<=", ">=", "&&", "||":
					ts = append(ts, Token{TPunct, two, line})
					i += 2
					continue
				}
			}
			switch c {
			case '(', ')', '{', '}', '[', ']', ',', '=', '<', '>', '!', '+', '-', '*', '/', '^', ';':
				ts = append(ts, Token{TPunct, string(c), line})
				i++
				continue
			}
			return nil, fmt.Errorf("line %d: unexpected character %q", line, c)
		}
	}
	ts = append(ts, Token{TEOF, "", line})
	return ts, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isAlpha(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }
