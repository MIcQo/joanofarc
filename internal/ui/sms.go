package ui

// SMS ticker (i_sms.cpp, queue 0x6E5700, state machine 0x6E5280) [C: i10 Q1c].
// It carries pickups, "entering/leaving" notices and "Loading map...". Nothing
// in it is logged. Draw geometry and colour are not decoded [U], so only the
// model is built here.

// Rows of the SMS text table (0x9D6300, 15 rows, 1-based).
const (
	SMSEntering      = 1  // "You are now entering %1s."
	SMSLeaving       = 2  // "You are now leaving %1s."
	SMSPickedUp      = 3  // "You have picked up %1s."
	SMSGiven         = 4  // "You have been given %1s!"
	SMSBarrel        = 11 // "You have collected %1d barrel of gold"
	SMSBarrels       = 12 // "You have collected %1d barrels of gold"
	SMSLoading       = 13 // "Loading map..."
	SMSLoaded        = 14 // "Map loaded."
	SMSDestroyed     = 15 // "The %1s has been destroyed."
	smsDefaultShow   = 3000
	smsKindInterrupt = 2 // kinds 1 and 2 interrupt the current head
)

// SMSNode is one queued line (0x14-byte node {text, kind, flag}).
type SMSNode struct {
	Text string
	Kind int
	Flag int
}

// SMSTicker is the queue. Head is the line being shown.
type SMSTicker struct {
	Nodes []SMSNode
	// ShowMs is how long the head is held (+0x178, 3000 ms by default).
	ShowMs int
	// HeldMs accumulates real ms while the head is held (+0x17C).
	HeldMs int
}

// Push is 0x6E5700: with flag 1 every queued node with flag 1 is dropped first;
// kinds 1 and 2 interrupt (dismiss the head, insert at the head), others are
// appended at the tail.
func (t *SMSTicker) Push(text string, kind, flag int) {
	if t.ShowMs == 0 {
		t.ShowMs = smsDefaultShow
	}
	if flag == 1 {
		kept := t.Nodes[:0]
		for _, n := range t.Nodes {
			if n.Flag != 1 {
				kept = append(kept, n)
			}
		}
		t.Nodes = kept
	}
	n := SMSNode{Text: text, Kind: kind, Flag: flag}
	if kind == 1 || kind == smsKindInterrupt {
		if len(t.Nodes) > 0 {
			t.Nodes = t.Nodes[1:] // 0x6E5D00 dismisses the current head
		}
		t.Nodes = append([]SMSNode{n}, t.Nodes...)
		t.HeldMs = 0
		return
	}
	t.Nodes = append(t.Nodes, n)
}

// Advance adds a frame's real dt; once the head has been held ShowMs it pops.
func (t *SMSTicker) Advance(dtMs int) {
	if len(t.Nodes) == 0 {
		return
	}
	t.HeldMs += dtMs
	if t.HeldMs >= t.ShowMs {
		t.Nodes = t.Nodes[1:]
		t.HeldMs = 0
	}
}

// Head is the line currently shown, "" when empty.
func (t *SMSTicker) Head() string {
	if len(t.Nodes) == 0 {
		return ""
	}
	return t.Nodes[0].Text
}

// SMSSuppressed reports the modal gate: the ticker is not drawn while the
// cut-scene object is active (DAT_00A5D384) or another modal flag is set.
func SMSSuppressed(cutActive bool) bool { return cutActive }
