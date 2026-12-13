package ui

import "testing"

// The .txr formatter 0x5A31E0 grammar (i35 5, i37 11.4).
func TestFormatGrammar(t *testing.T) {
	months := "%2j{January|February|March|April|May|June|July|August|September|October|November|December}"
	tsa := "%2d %2p{minute|minutes}%3q{| and | and }%3z%3q{| second| seconds}"
	cases := []struct {
		in   string
		args []any
		want string
	}{
		{"%1d", []any{1500}, "1,500"},
		{"%1d", []any{-7}, "(7)"},
		{"%1d", []any{-1234567}, "(1,234,567)"},
		{"%1,1d", []any{999}, "999"},
		{"%1,2d", []any{1500}, "$1,500"},
		{"%1,3d", []any{1500}, "1,500%"},
		{"%1,4d (rewarded)", []any{1500}, "1500 (rewarded)"},
		{"%1,2d", []any{-5}, "($5)"},
		{"%1,9d", []any{1500}, "1,500"},
		{"[%1z]", []any{0}, "[]"},
		{"[%1z]", []any{3}, "[3]"},
		{"%1r", []any{1949}, "MCMXLIX"},
		{"[%1r]", []any{0}, "[]"},
		{"[%9r]", []any{1, 2, 3, 4, 5, 6, 7, 8, 9}, "[]"},
		{"%1f", []any{12.5}, "12.50"},
		{"%1f", []any{1234.5}, "1,234"},
		{"%1f", []any{0.05}, "0.05"},
		{"%1f", []any{-3.25}, "(3.25)"},
		{"%1,2f", []any{7.0}, "$7.00"},
		{"%1,3f", []any{7.5}, "7.50%"},
		{"%1,4f", []any{12345.0}, "12,345"},
		{"%1s's Inventory", []any{"Joan"}, "Joan's Inventory"},
		{months + " %1d, %3,4d", []any{8, 5, 1429}, "May 8, 1429"},
		{"[%1j{a|b}]", []any{3}, "[b]"}, // i64 D1: last alternative
		{"[%1j{a|b}]", []any{0}, "[b]"},
		{"%1p{one|many}", []any{0}, "one"},
		{"%1p{one|many}", []any{1}, "one"},
		{"%1p{one|many}", []any{2}, "many"},
		{tsa, []any{0, 2, 0}, "2 minutes"},
		{tsa, []any{0, 1, 5}, "1 minute and 5 seconds"},
		{tsa, []any{0, 3, 1}, "3 minutes and 1 second"},
		{"%1?{his|her}", []any{1}, "his"},
		{"%1?{his|her}", []any{0}, "her"},
		{"Press %%1s to talk to %1s.", []any{"Gilles"}, "Press %1s to talk to Gilles."},
		{"[%0d]", []any{5}, "[%0d]"}, // no code in pass 1: unchanged
		{"50% off", nil, "50% off"},  // no code: unchanged
		{"%1d% x", []any{5}, "5%x"},  // % + non-digit drops the next character
		{"[%1x]", []any{5}, "[]"},    // unknown type letter prints nothing
		{"[%0p{a|b}]%1d", []any{5}, "[]5"},
		{"%1d %2d", []any{1}, "1 %2d"}, // [PORT] the port formatter keeps a missing argument verbatim
		{"%1d%", []any{4}, "4"},
	}
	for _, c := range cases {
		if got := Format(c.in, c.args...); got != c.want {
			t.Errorf("Format(%q, %v) = %q, want %q", c.in, c.args, got, c.want)
		}
	}
	// Double expansion: the first pass leaves a code for the second.
	if got := Format(Format("Press %%1s to talk to %1s.", "Gilles"), "E"); got != "Press E to talk to Gilles." {
		t.Errorf("double expansion = %q", got)
	}
}

func TestRomanLimits(t *testing.T) {
	for v, want := range map[int]string{1: "I", 4: "IV", 3999: "MMMCMXCIX", 4000: "", 4001: "I", 12345: "MMCCCXLV", -3: ""} {
		if got := Roman(v); got != want {
			t.Errorf("Roman(%d) = %q want %q", v, got, want)
		}
	}
}
