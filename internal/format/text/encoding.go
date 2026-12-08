// Package text implements parsers for the game's line-oriented text formats
// documented in docs/04-file-formats.md §4 (GAMEPLAY.RES sections, Create*{}
// exporter blocks, Key : value files, dialogue *EX.res / help.res, and .TXR).
//
// All inputs are decoded from Windows-1252 to UTF-8 at parse time (doc 02 §9.2).
// Particle-system scripts (pscript) are added in M7 per docs/08-development-roadmap.md.
package text

import (
	"fmt"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// FormatError reports a syntax or structural error in a text data file.
type FormatError struct {
	File       string
	Line       int // 1-based line number
	DocSection string
	Msg        string
}

func (e *FormatError) Error() string {
	if e.File != "" {
		return fmt.Sprintf("text (%s) %s:%d: %s", e.DocSection, e.File, e.Line, e.Msg)
	}
	return fmt.Sprintf("text (%s) line %d: %s", e.DocSection, e.Line, e.Msg)
}

func formatErr(docSec string, line int, format string, args ...any) error {
	return &FormatError{
		Line:       line,
		DocSection: docSec,
		Msg:        fmt.Sprintf(format, args...),
	}
}

// DecodeWin1252 decodes Windows-1252 bytes into UTF-8. Pure-ASCII inputs take
// a fast path without allocation beyond the string conversion.
func DecodeWin1252(b []byte) string {
	ascii := true
	for _, c := range b {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return string(b)
	}
	out, err := charmap.Windows1252.NewDecoder().Bytes(b)
	if err != nil {
		// Windows-1252 has a few undefined code points (0x81, 0x8D, 0x8F, 0x90, 0x9D);
		// fall back byte-by-byte so malformed comments never abort parsing.
		var sb strings.Builder
		sb.Grow(len(b))
		dec := charmap.Windows1252.NewDecoder()
		var one [1]byte
		for _, c := range b {
			if c < 0x80 {
				sb.WriteByte(c)
				continue
			}
			one[0] = c
			if r, err := dec.Bytes(one[:]); err == nil {
				sb.Write(r)
			} else {
				sb.WriteRune(rune(c))
			}
		}
		return sb.String()
	}
	return string(out)
}

// SplitLines normalizes CRLF/CR line endings into LF and splits into lines.
func SplitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}

// stripLineComment removes a trailing "// ..." comment from a line.
func stripLineComment(line string) string {
	if idx := strings.Index(line, "//"); idx >= 0 {
		return line[:idx]
	}
	return line
}
