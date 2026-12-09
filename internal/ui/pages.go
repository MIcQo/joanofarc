package ui

// Page is a hotkey-opened interface page of the mission command handler
// (0x6F5A70): the ingame menu and the six pause-capable screens [C, g8 Q4.8].
type Page int

const (
	PageNone    Page = 0
	PageMenu    Page = 1 // Esc, action 0x22
	PageCard    Page = 2 // F1, action 0x23 (0x24 combo window shares it)
	PageSave    Page = 3 // F7, 0x25
	PageLoad    Page = 4 // F8, 0x26
	PageOptions Page = 5 // F9, 0x27
	PageBrief   Page = 6 // F12, 0x28
	PageLog     Page = 7 // M, 0x29
)

// PageFromAction maps DEFAULTK action ids 0x22..0x29 to pages; ids are tested
// in order and later ones overwrite, so the highest pressed id wins.
func PageFromAction(ids ...int) Page {
	table := [...]Page{0x22: PageMenu, 0x23: PageCard, 0x24: PageCard, 0x25: PageSave, 0x26: PageLoad, 0x27: PageOptions, 0x28: PageBrief, 0x29: PageLog}
	p := PageNone
	for id := 0x22; id <= 0x29; id++ {
		for _, got := range ids {
			if got == id {
				p = table[id]
			}
		}
	}
	return p
}

// PageKey maps a hotkey to its page for the keyboard shortcut path.
func PageKey(k Key) Page {
	switch k {
	case KeyEscape:
		return PageMenu
	case KeyF1:
		return PageCard
	case KeyF7:
		return PageSave
	case KeyF8:
		return PageLoad
	case KeyF9:
		return PageOptions
	case KeyF12:
		return PageBrief
	case KeyM:
		return PageLog
	}
	return PageNone
}

// PageResult is what the dispatcher tells the caller to do.
type PageResult int

const (
	PageIgnored PageResult = iota // nothing happened
	PageOpened                    // open (or switch to) Pages.Current
	PageClosed                    // the same page was pressed: close it
)

// Pages is the page dispatcher 0x6F5A70/0x6F5CC0: pressing a page key opens
// it when nothing is open, closes it when it is already open (the key toggles)
// and switches directly when another page is open.
type Pages struct {
	Current Page
	// FromMenu is true when Current was opened while the ingame menu (page 1)
	// was the current page: the sub-screen returns to the menu on close.
	FromMenu bool
}

// Press handles a requested page.
func (p *Pages) Press(req Page) PageResult {
	switch {
	case req == PageNone:
		return PageIgnored
	case p.Current == PageNone:
		p.Current, p.FromMenu = req, false
		return PageOpened
	case p.Current == req:
		p.Current, p.FromMenu = PageNone, false
		return PageClosed
	}
	p.FromMenu = p.Current == PageMenu
	p.Current = req
	return PageOpened
}

// Close forces the dispatcher closed (the page closed itself, e.g. Esc or a
// BACK button).
func (p *Pages) Close() { p.Current, p.FromMenu = PageNone, false }

// Pause is the single-slot world pause of every modal [C, g8 Q4.8]: opening
// stores the speed truncated to an int and sets it to 0; closing restores it.
// There is no stack: any close resumes.
type Pause struct {
	paused bool
	saved  int
}

// Open pauses (idempotent) and returns the new game speed (0).
func (p *Pause) Open(speed float32) float32 {
	if !p.paused {
		p.paused, p.saved = true, int(speed)
	}
	return 0
}

// Close resumes (idempotent) and returns the speed to restore, or the current
// speed unchanged when nothing was paused.
func (p *Pause) Close(speed float32) float32 {
	if p.paused {
		p.paused = false
		return float32(p.saved)
	}
	return speed
}

// Paused reports whether a modal holds the pause (DAT_00A500D2 == 0).
func (p *Pause) Paused() bool { return p.paused }
