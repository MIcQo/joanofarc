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
type DialogueEntry struct {
	ID   string // raw tag inside [...], e.g. "0001N"
	Text string // UTF-8 lines joined with '\n'
	Line int    // 1-based line number of the [ID] header
}

// ParseDialogue parses a *EX.res dialogue text file.
func ParseDialogue(b []byte) ([]DialogueEntry, error) {
	lines := SplitLines(DecodeWin1252(b))
	var out []DialogueEntry
	var cur *DialogueEntry
	var body []string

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
			continue
		}
		if trimmed == "~" {
			cur.Text = strings.Join(body, "\n")
			out = append(out, *cur)
			cur = nil
			body = body[:0]
			continue
		}
		body = append(body, raw)
	}
	if cur != nil {
		return nil, formatErr(dialogueDocSection, cur.Line, "unterminated dialogue entry [%s] (missing '~')", cur.ID)
	}
	return out, nil
}

// HelpEntry is one record from Resource\help.res (doc 04 §4.7):
//
//	code
//	TITLE
//	text...
//	~
type HelpEntry struct {
	Code  string
	Title string
	Text  string
	Line  int
}

// ParseHelp parses Resource\help.res records terminated by '~'.
func ParseHelp(b []byte) ([]HelpEntry, error) {
	lines := SplitLines(DecodeWin1252(b))
	var out []HelpEntry
	var cur *HelpEntry
	var body []string
	haveTitle := false

	for i, raw := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(raw)
		if cur == nil {
			if trimmed == "" {
				continue
			}
			cur = &HelpEntry{Code: trimmed, Line: lineNo}
			haveTitle = false
			body = body[:0]
			continue
		}
		if trimmed == "~" {
			cur.Text = strings.Join(body, "\n")
			out = append(out, *cur)
			cur = nil
			haveTitle = false
			body = body[:0]
			continue
		}
		if !haveTitle {
			cur.Title = trimmed
			haveTitle = true
			continue
		}
		body = append(body, raw)
	}
	if cur != nil {
		return nil, formatErr(dialogueDocSection, cur.Line, "unterminated help entry %q (missing '~')", cur.Code)
	}
	return out, nil
}
