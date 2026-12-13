package text

import (
	"strings"
)

const (
	dialogueDocSection = "doc 04 §4.7"
	txrDocSection      = "doc 04 §4.8"
)

// DialogueEntry is one record from a dialogue *EX.res text file (doc 04 §4.7):
//
//	[0001N]
//	text line(s)
//	~
//
// A header whose flag (header index 5, the fifth tag character) is 'M' or 'm'
// is followed by a second '~'-terminated block, the speech script (the loader
// 0x6381A0 stores it at entry +8 with its length at +0xE and sets the
// has-speech byte +2) [C i65 2]. No shipped header carries 'M' (all 1158 are
// [nnnnN]), so Speech is always empty with shipped data.
type DialogueEntry struct {
	ID     string // raw tag inside [...], e.g. "0001N"
	Text   string // UTF-8 lines joined with '\n'
	Speech string // the 'M' entry's speech-script block, '\n'-joined [C i65 2]
	Line   int    // 1-based line number of the [ID] header
}

// HasSpeech is the entry's has-speech byte (+2): the header flag is M/m.
func (e DialogueEntry) HasSpeech() bool {
	return len(e.ID) >= 5 && (e.ID[4] == 'M' || e.ID[4] == 'm')
}

// ParseDialogue parses a *EX.res dialogue text file.
func ParseDialogue(b []byte) ([]DialogueEntry, error) {
	lines := SplitLines(DecodeWin1252(b))
	var out []DialogueEntry
	var cur *DialogueEntry
	var body []string
	speech := false // reading the second block of an 'M' entry

	for i, raw := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(raw)
		if cur == nil {
			if trimmed == "" {
				continue
			}
			if !strings.HasPrefix(trimmed, "[") || !strings.HasSuffix(trimmed, "]") {
				return nil, formatErr(dialogueDocSection, lineNo, "expected [ID] header, got %q", trimmed)
			}
			id := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			if id == "" {
				return nil, formatErr(dialogueDocSection, lineNo, "empty dialogue ID")
			}
			cur = &DialogueEntry{ID: id, Line: lineNo}
			body = body[:0]
			speech = false
			continue
		}
		if trimmed == "~" {
			if speech {
				cur.Speech = strings.Join(body, "\n")
			} else {
				cur.Text = strings.Join(body, "\n")
			}
			body = body[:0]
			if !speech && cur.HasSpeech() {
				speech = true
				continue
			}
			out = append(out, *cur)
			cur = nil
			speech = false
			continue
		}
		body = append(body, raw)
	}
	if cur != nil {
		return nil, formatErr(dialogueDocSection, cur.Line, "unterminated dialogue entry [%s] (missing '~')", cur.ID)
	}
	return out, nil
}

// Resource\help.res is deliberately not parsed: the original loads it at
// startup (0x4D6FE0 -> 0x488400) and widgets register hover codes, but the
// tooltip draw 0x488F00 (thunk 0x405C72) has no caller, so HELP.RES tooltips
// never show [C i65 4].
