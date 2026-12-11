package input

import "strings"

// ActionOfLabel maps a DEFAULTK KEY_ACTION label to the Go action; the
// original's action id is the 1-based DEFAULTK row number (0x4CB5B0 indexes
// its 0x30-byte records by it).
func ActionOfLabel(label string) (Action, bool) {
	l := strings.ToUpper(strings.Join(strings.Fields(label), " "))
	if a, ok := defaultKLabels[l]; ok {
		return a, true
	}
	a, ok := defaultKLabels[strings.ReplaceAll(l, "É", "E")]
	return a, ok
}
