package text

import "strings"

const keyValueDocSection = "doc 04 §4.3"

// KeyValuePair is one "Key : value" line from .scr, .day, .lgt, .pro,
// item.res, unit.res, animscr.res, or texteff.res.
type KeyValuePair struct {
	Key   string
	Value string
	Line  int
}

// KeyValueDoc holds parsed Key : value lines plus optional VERSION header and
// END marker seen in property files and animscr.res (doc 04 §4.3, §10b).
type KeyValueDoc struct {
	Version string // e.g. "1.0" from "VERSION 1.0" header line, if present
	Pairs   []KeyValuePair
	HasEnd  bool
	// Skipped lists lines without a colon that ParseKeyValueLenient ignored
	// (Value holds the line text).
	Skipped []KeyValuePair
}

// Get returns the first value for key (case-insensitive).
func (d *KeyValueDoc) Get(key string) (string, bool) {
	for _, p := range d.Pairs {
		if strings.EqualFold(p.Key, key) {
			return p.Value, true
		}
	}
	return "", false
}

// GetAll returns all values for key (case-insensitive) in order.
func (d *KeyValueDoc) GetAll(key string) []string {
	var out []string
	for _, p := range d.Pairs {
		if strings.EqualFold(p.Key, key) {
			out = append(out, p.Value)
		}
	}
	return out
}

// ParseKeyValue parses a colon-separated Key : value file (doc 04 §4.3).
func ParseKeyValue(b []byte) (*KeyValueDoc, error) { return parseKeyValue(b, false) }

// ParseKeyValueLenient is ParseKeyValue except that lines without a colon
// are recorded in Skipped instead of failing. unit.res needs it: its
// ENGLISH_SPY entry wraps an empty CFileName value onto a line of its own
// (a "CFileName : " line followed by a "None" line).
func ParseKeyValueLenient(b []byte) (*KeyValueDoc, error) { return parseKeyValue(b, true) }

func parseKeyValue(b []byte, lenient bool) (*KeyValueDoc, error) {
	lines := SplitLines(DecodeWin1252(b))
	doc := &KeyValueDoc{}

	for i, raw := range lines {
		lineNo := i + 1
		s := strings.TrimSpace(stripLineComment(raw))
		if s == "" {
			continue
		}
		if strings.EqualFold(s, "END") {
			doc.HasEnd = true
			continue
		}
		// Optional "VERSION 1.0" header (without a colon).
		if !strings.Contains(s, ":") {
			fields := strings.Fields(s)
			if len(fields) >= 2 && strings.EqualFold(fields[0], "VERSION") && doc.Version == "" && len(doc.Pairs) == 0 {
				doc.Version = strings.Join(fields[1:], " ")
				continue
			}
			if lenient {
				doc.Skipped = append(doc.Skipped, KeyValuePair{Value: s, Line: lineNo})
				continue
			}
			return nil, formatErr(keyValueDocSection, lineNo, "expected 'Key : value', got %q", s)
		}
		k, v, _ := strings.Cut(s, ":")
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if key == "" {
			return nil, formatErr(keyValueDocSection, lineNo, "empty key in %q", s)
		}
		if strings.EqualFold(key, "Version") && doc.Version == "" && len(doc.Pairs) == 0 {
			doc.Version = val
		}
		doc.Pairs = append(doc.Pairs, KeyValuePair{
			Key:   key,
			Value: val,
			Line:  lineNo,
		})
	}
	return doc, nil
}
