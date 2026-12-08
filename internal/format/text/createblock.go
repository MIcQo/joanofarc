package text

import "strings"

const createBlockDocSection = "doc 04 §4.2"

// CreateItem is one statement inside a Create*{ ... } block: either a
// key:value; pair or a bare marker such as ENTRANCE_END;.
type CreateItem struct {
	Key    string // verbatim key spelling (e.g. "TerritroyAreaX") or bare marker name
	Value  string // empty when Marker is true
	Marker bool   // true for bare markers without ':'
	Line   int
}

// CreateBlock is one exporter block of the form:
//
//	CreateKind
//	{
//	    key:value;
//	    MARKER_END;
//	}
type CreateBlock struct {
	Kind     string
	Items    []CreateItem
	Children []CreateBlock // nested blocks, if any
	Line     int
}

// Get returns the first value for key inside b (exact match).
func (b *CreateBlock) Get(key string) (string, bool) {
	for _, it := range b.Items {
		if !it.Marker && it.Key == key {
			return it.Value, true
		}
	}
	return "", false
}

// GetAll returns all values for key inside b in appearance order.
func (b *CreateBlock) GetAll(key string) []string {
	var out []string
	for _, it := range b.Items {
		if !it.Marker && it.Key == key {
			out = append(out, it.Value)
		}
	}
	return out
}

// ParseCreateBlocks parses a Create*{} exporter file (doc 04 §4.2):
// .stg, .uni, .pla, .ter, .wor, .cm, .trk, .pth, .wav (map), .bm, and
// scenarioN.res payloads.
func ParseCreateBlocks(b []byte) ([]CreateBlock, error) {
	lines := SplitLines(DecodeWin1252(b))
	var roots []CreateBlock
	var stack []*CreateBlock
	var pendingKind string
	pendingLine := 0

	pushBlock := func(kind string, lineNo int) {
		blk := CreateBlock{Kind: kind, Line: lineNo}
		if len(stack) == 0 {
			roots = append(roots, blk)
			stack = append(stack, &roots[len(roots)-1])
		} else {
			parent := stack[len(stack)-1]
			parent.Children = append(parent.Children, blk)
			stack = append(stack, &parent.Children[len(parent.Children)-1])
		}
	}

	for i, raw := range lines {
		lineNo := i + 1
		s := strings.TrimSpace(stripLineComment(raw))
		if s == "" {
			continue
		}

		// Handle opening brace for a previously seen block header.
		if s == "{" {
			if pendingKind == "" {
				return nil, formatErr(createBlockDocSection, lineNo, "unexpected '{' without block kind")
			}
			pushBlock(pendingKind, pendingLine)
			pendingKind = ""
			continue
		}

		// Handle "CreateKind {" on a single line.
		if strings.HasSuffix(s, "{") && !strings.Contains(s, ";") && !strings.Contains(s, ":") {
			if pendingKind != "" {
				return nil, formatErr(createBlockDocSection, lineNo, "block kind %q (line %d) missing '{'", pendingKind, pendingLine)
			}
			kind := strings.TrimSpace(strings.TrimSuffix(s, "{"))
			if kind == "" {
				return nil, formatErr(createBlockDocSection, lineNo, "empty block kind before '{'")
			}
			pushBlock(kind, lineNo)
			continue
		}

		// Handle closing brace.
		if s == "}" {
			if pendingKind != "" {
				return nil, formatErr(createBlockDocSection, lineNo, "block kind %q (line %d) missing '{'", pendingKind, pendingLine)
			}
			if len(stack) == 0 {
				return nil, formatErr(createBlockDocSection, lineNo, "unexpected '}' outside any block")
			}
			stack = stack[:len(stack)-1]
			continue
		}

		// Inside a block: statements end with ';' (or start a nested block if no ';' and no ':').
		if len(stack) > 0 && pendingKind == "" {
			if strings.Contains(s, ";") {
				if err := parseCreateStatements(stack[len(stack)-1], s, lineNo); err != nil {
					return nil, err
				}
				continue
			}
			if strings.Contains(s, ":") {
				// Tolerate a key:value line that omits trailing ';'.
				k, v, _ := strings.Cut(s, ":")
				stack[len(stack)-1].Items = append(stack[len(stack)-1].Items, CreateItem{
					Key:   strings.TrimSpace(k),
					Value: strings.TrimSpace(v),
					Line:  lineNo,
				})
				continue
			}
			// Otherwise treat as a nested block kind whose '{' follows on the next line.
			pendingKind = s
			pendingLine = lineNo
			continue
		}

		if pendingKind != "" {
			return nil, formatErr(createBlockDocSection, lineNo, "expected '{' after %q (line %d), got %q", pendingKind, pendingLine, s)
		}

		// Top-level block kind name; '{' expected on next non-empty line.
		pendingKind = s
		pendingLine = lineNo
	}

	if pendingKind != "" {
		return nil, formatErr(createBlockDocSection, pendingLine, "block kind %q missing '{'", pendingKind)
	}
	if len(stack) != 0 {
		top := stack[len(stack)-1]
		return nil, formatErr(createBlockDocSection, top.Line, "unclosed block %q", top.Kind)
	}
	return roots, nil
}

func parseCreateStatements(blk *CreateBlock, s string, lineNo int) error {
	// Multiple semicolon-terminated statements may appear on one line.
	parts := strings.Split(s, ";")
	for idx, p := range parts {
		stmt := strings.TrimSpace(p)
		if stmt == "" {
			continue
		}
		// If the trailing part after the last ';' is '}', close is handled cleanly
		// only if not mixed; flag stray braces.
		if stmt == "}" || stmt == "{" {
			return formatErr(createBlockDocSection, lineNo, "unexpected brace %q on statement line", stmt)
		}
		if k, v, hasColon := strings.Cut(stmt, ":"); hasColon {
			blk.Items = append(blk.Items, CreateItem{
				Key:   strings.TrimSpace(k),
				Value: strings.TrimSpace(v),
				Line:  lineNo,
			})
		} else {
			// Bare marker such as ENTRANCE_END; or PARKING_END;
			if idx == len(parts)-1 && !strings.HasSuffix(strings.TrimSpace(s), ";") {
				return formatErr(createBlockDocSection, lineNo, "unterminated statement %q", stmt)
			}
			blk.Items = append(blk.Items, CreateItem{
				Key:    stmt,
				Marker: true,
				Line:   lineNo,
			})
		}
	}
	return nil
}
