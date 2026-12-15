package ui

import (
	"image/color"
	"strings"
)

// Message log (M, message_log ctor 0x6E0E40, draw 0x6E1130/0x6E22E0) [C:
// docs/ghidra/i2-map-rts-ui.md sec 3.3]: a two-page book of up to 4 entries per
// page, grouped by mission. Opening it pauses the world (Engine.SetPaused).

// Tables used by the book.
const (
	TableLog     = "MSGLOG"
	TableMessage = "MESSAGE" // ICON_1/ICON_2 frames and the 72x72 / 48x48 portraits
	TableCommon2 = "COMMELE2"
)

// Fonts [C: i9 Q1.3]. Page text is the white sheet tinted (0,0,0,0xBB), i.e.
// dark on the parchment; entry text is a file font (Times_10) wrapped with a
// 2 px line spacing.
const (
	FontLogTitle = "Goudy_bold_18"
	FontLogText  = "Times_10"
	FontLogPage  = "Goudy14(22) white"
	logTextGap   = 2 // LINEH spacing argument of the log (0x6E275D)
)

// logPageTint is the colour argument of the page numbers (0,0,0,0xBB).
var logPageTint = color.NRGBA{0, 0, 0, 0xBB}

// Record kinds of the log (record +2) [C: i10 Q1a].
const (
	LogDialog    uint8 = 0 // an add_dialog line
	LogAttention uint8 = 1 // an attention-call pop-up
)

// LogEntry is one logged message.
type LogEntry struct {
	Mission  int
	Kind     uint8  // LogDialog or LogAttention
	Portrait string // MESSAGE sprite, "" = none
	Text     string
	Stamp    uint32 // game clock ms when the record was added (record +0xF)
}

// MsgLog is the persistent message store (msglog.cpp, append 0x4B2D30) [C: i10
// Q1a]. Only dialog lines and attention pop-ups are ever added; an entry whose
// (mission, text) already exists (text compared case-insensitively) is
// refused, there is no capacity limit and no eviction.
type MsgLog struct{ recs []LogEntry }

// Add appends a record; it returns false when the duplicate rule suppressed it.
func (l *MsgLog) Add(mission int, kind uint8, text, portrait string) bool {
	return l.AddAt(0, mission, kind, text, portrait)
}

// AddAt is Add with the game-clock stamp of the record (saved in .SAV
// section 20).
func (l *MsgLog) AddAt(stamp uint32, mission int, kind uint8, text, portrait string) bool {
	if text == "" {
		return false
	}
	for _, r := range l.recs {
		if r.Mission == mission && strings.EqualFold(r.Text, text) {
			return false
		}
	}
	if kind == LogAttention && strings.EqualFold(portrait, "M0000") {
		portrait = "M0009" // 0x4AD710 / 0x4AD9A0 (i10 Q1a): the attention popup name M0000 is replaced
	}
	l.recs = append(l.recs, LogEntry{Mission: mission, Kind: kind, Portrait: portrait, Text: text, Stamp: stamp})
	return true
}

// Restore replaces the whole log with recs (a loaded save).
func (l *MsgLog) Restore(recs []LogEntry) { l.recs = append([]LogEntry(nil), recs...) }

// Entries returns the records in insertion order.
func (l *MsgLog) Entries() []LogEntry { return l.recs }

// ClearMission deletes a mission's records (0x4B31F0, only from the in-game
// menu when the player leaves a mission).
func (l *MsgLog) ClearMission(mission int) {
	kept := l.recs[:0]
	for _, r := range l.recs {
		if r.Mission != mission {
			kept = append(kept, r)
		}
	}
	l.recs = kept
}

// LogPage is one page of the book: at most 4 entries of one mission.
type LogPage struct {
	Mission int
	Entries []LogEntry
}

// logPerPage is the maximum entries per page (the draw loops i = 0..3).
const logPerPage = 4

// PaginateLog groups consecutive entries of the same mission and splits each
// group into pages of 4 (chained through record +0x0B while the mission id
// matches [C]).
func PaginateLog(entries []LogEntry) []LogPage {
	var pages []LogPage
	for _, e := range entries {
		n := len(pages)
		if n == 0 || pages[n-1].Mission != e.Mission || len(pages[n-1].Entries) == logPerPage {
			pages = append(pages, LogPage{Mission: e.Mission})
			n++
		}
		pages[n-1].Entries = append(pages[n-1].Entries, e)
	}
	return pages
}

// BuildMessageLog draws the open book at spread index spread (pages 2k and
// 2k+1, shown as page numbers 2k+1 and 2k+2).
func BuildMessageLog(a Assets, l Layout, pages []LogPage, spread int) *DrawList {
	out := &DrawList{}
	out.Sprite(2, TableLog, "cover", 72, 136)
	out.Sprite(2, TableLog, "page_l", 104, 152)
	out.Sprite(2, TableLog, "page_r", 512, 152)
	total := len(pages)
	title := a.String("MSGLOG", 2)
	pageFmt := a.String("MSGLOG", 1)
	for side := 0; side < 2; side++ {
		idx := spread*2 + side
		if idx >= total {
			continue
		}
		pg := pages[idx]
		x := 124
		if side == 1 {
			x = 532
		}
		t := Format(title, pg.Mission)
		if side == 0 {
			out.Text(2, FontLogTitle, t, 124, 160, White)
		} else {
			out.Num(2, FontLogTitle, t, 900, 160, White) // NUM, right edge x = 900
		}
		for i, e := range pg.Entries {
			y := 202 + 112*i
			out.Sprite(2, TableMessage, "icon_1", x, y)
			if e.Portrait != "" {
				dx := 0
				if len(e.Portrait) > 1 && (e.Portrait[0] == 'M' || e.Portrait[0] == 'm') && e.Portrait[1] == '0' {
					dx = 10 // the 48x48 "M000n" portraits are drawn at +10,+10
				}
				out.Sprite(2, TableMessage, e.Portrait, x+dx, y+dx)
			}
			out.Sprite(2, TableMessage, "icon_2", x, y)
			out.TextBoxEx(2, FontLogText, e.Text, x+80, y, 270, AlignLeft, White, logTextGap, 0)
		}
		txt := Format(pageFmt, idx+1, total)
		if side == 0 {
			out.Text(2, FontLogPage, txt, 164, 652, logPageTint)
		} else {
			out.Num(2, FontLogPage, txt, 857, 652, logPageTint) // NUM right edge 857, before the arrow at 868
		}
	}
	if spread > 0 {
		out.Sprite(2, TableCommon2, "aw_l_ot", 120, 652)
	}
	if spread*2+2 < total {
		out.Sprite(2, TableCommon2, "aw_r_ot", 868, 652)
	}
	// BACK: LONGBAR slides to (0,712); hit rect (462,712)-(561,742).
	out.Sprite(2, TableCommon2, "longbar", 0, 712)
	out.TextBox(2, FontLogPage, a.String("OBJMENU", 9), 462, 712, 100, AlignCenter, White)
	return out
}

// LogBackRect is the BACK hit rectangle (also Esc).
var LogBackRect = Rect{462, 712, 100, 30}
