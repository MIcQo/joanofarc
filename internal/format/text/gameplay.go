package text

import "strings"

const gameplayDocSection = "doc 04 §4.1"

// GameplayEntry is a single [KEY]value item inside a GAMEPLAY.RES payload.
// Values are preserved as raw trimmed strings so callers (M4) can apply the
// original's exact per-key atoi/atof parsing semantics (S09 §1).
type GameplayEntry struct {
	Section string // enclosing {SECTION} name, may be empty before first section
	Key     string // key inside [...]
	Value   string // raw trimmed value after ']' (with trailing // comments removed)
	Line    int    // 1-based line number
}

// GameplaySection groups entries belonging to one {SECTION} block.
// Note: section names may repeat inside a single payload (e.g. {CRITICAL}, {R_ATT}).
type GameplaySection struct {
	Name    string
	Entries []GameplayEntry
	Line    int
}

// GameplayDoc represents a parsed GAMEPLAY.RES text payload (ECON, THROWI,
// UNIT, CHARMOVE, WEATHER, GAME).
type GameplayDoc struct {
	Sections []GameplaySection
	Entries  []GameplayEntry // all entries in file order
}

// Lookup returns the first entry matching key (case-sensitive, matching the
// original's uppercase keys).
func (d *GameplayDoc) Lookup(key string) (GameplayEntry, bool) {
	for _, e := range d.Entries {
		if e.Key == key {
			return e, true
		}
	}
	return GameplayEntry{}, false
}

// LookupInSection returns the first entry matching section and key.
func (d *GameplayDoc) LookupInSection(section, key string) (GameplayEntry, bool) {
	for _, e := range d.Entries {
		if e.Section == section && e.Key == key {
			return e, true
		}
	}
	return GameplayEntry{}, false
}

// ParseGameplay parses a GAMEPLAY.RES text payload (doc 04 §4.1).
//
// Grammar:
//
//	{SECTION}
//	[KEY]value   // optional comment
//	// whole-line comment
func ParseGameplay(b []byte) (*GameplayDoc, error) {
	lines := SplitLines(DecodeWin1252(b))
	doc := &GameplayDoc{}
	curSecIdx := -1
	curSecName := ""

	for i, raw := range lines {
		lineNo := i + 1
		s := strings.TrimSpace(stripLineComment(raw))
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "{") {
			end := strings.IndexByte(s, '}')
			if end < 0 {
				return nil, formatErr(gameplayDocSection, lineNo, "unterminated section header %q", s)
			}
			secName := strings.TrimSpace(s[1:end])
			doc.Sections = append(doc.Sections, GameplaySection{
				Name: secName,
				Line: lineNo,
			})
			curSecIdx = len(doc.Sections) - 1
			curSecName = secName
			continue
		}
		if strings.HasPrefix(s, "[") {
			end := strings.IndexByte(s, ']')
			if end < 0 {
				return nil, formatErr(gameplayDocSection, lineNo, "unterminated key bracket %q", s)
			}
			key := strings.TrimSpace(s[1:end])
			val := strings.TrimSpace(s[end+1:])
			entry := GameplayEntry{
				Section: curSecName,
				Key:     key,
				Value:   val,
				Line:    lineNo,
			}
			doc.Entries = append(doc.Entries, entry)
			if curSecIdx >= 0 {
				doc.Sections[curSecIdx].Entries = append(doc.Sections[curSecIdx].Entries, entry)
			}
			continue
		}
		return nil, formatErr(gameplayDocSection, lineNo, "unexpected line %q", s)
	}
	return doc, nil
}
