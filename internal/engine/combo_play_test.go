package engine

import (
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/resources"
)

func comboRow(combo string, start, end int) *animation.Action {
	return &animation.Action{
		Row:     resources.ActionRow{Position: "STAND", Movement: "ATTACK", Combo: combo, ComboAvail: "Y", StartTime: start, EndTime: end},
		HasClip: true,
		Clip:    animation.Clip{Name: "c" + combo, EndMs: 1000},
	}
}

func TestNextComboRowLooksUpByString(t *testing.T) {
	set := &animation.ActionSet{Actions: []*animation.Action{
		comboRow("A", 100, 300), comboRow("AA", 100, 300), comboRow("AB", 0, 0), comboRow("B", 100, 300),
	}}
	cases := []struct {
		combo  string
		letter byte
		want   string
	}{
		{"", 'A', "A"}, {"A", 'A', "AA"}, {"A", 'B', "AB"}, {"", 'B', "B"},
		{"AA", 'A', ""}, {"B", 'A', ""}, {"AAAAAA", 'A', ""},
	}
	for _, c := range cases {
		got := nextComboRow(set, c.combo, c.letter)
		switch {
		case c.want == "" && got != nil:
			t.Errorf("%q+%c: got row %q, want none", c.combo, c.letter, got.Row.Combo)
		case c.want != "" && (got == nil || got.Row.Combo != c.want):
			t.Errorf("%q+%c: got %v, want %q", c.combo, c.letter, got, c.want)
		}
	}
	if nextComboRow(nil, "", 'A') != nil {
		t.Error("nil table")
	}
}

func TestHeroChainAdvancesToNextRow(t *testing.T) {
	cb, _, _ := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	ps.hero.anim = animation.NewAnimator(animation.NewRig(nil, 1))
	ps.actions = &animation.ActionSet{Actions: []*animation.Action{
		comboRow("A", 100, 300), comboRow("AA", 100, 300), comboRow("AB", 0, 0),
	}}
	cb.units[cb.hero].anim = ps.hero.anim

	ps.heroPress('A')
	if ps.current == nil || ps.current.Row.Combo != "A" || ps.combo != "A" {
		t.Fatalf("first press: %+v combo %q", ps.current, ps.combo)
	}
	ps.heroPress('A') // dt 0 < START_TIME: rejected
	if ps.queued != 0 {
		t.Fatal("press before START_TIME accepted")
	}
	ps.hero.anim.Advance(150)
	ps.heroPress('A') // inside the window: queued, not started
	if ps.queued != 'A' || ps.current.Row.Combo != "A" {
		t.Fatalf("queued %c current %q", ps.queued, ps.current.Row.Combo)
	}
	ps.heroQueued()
	if ps.queued != 'A' {
		t.Fatal("started before END_TIME")
	}
	ps.hero.anim.Advance(200) // dt 350 >= END_TIME
	ps.heroQueued()
	if ps.current == nil || ps.current.Row.Combo != "AA" || ps.combo != "AA" || ps.queued != 0 {
		t.Fatalf("after window: current %+v combo %q", ps.current, ps.combo)
	}
	// AA row has no AAA successor: the next queued press ends the chain.
	ps.hero.anim.Advance(150)
	ps.heroPress('A')
	ps.hero.anim.Advance(200)
	cur := ps.current
	ps.heroQueued()
	if ps.current != cur || ps.combo != "" {
		t.Fatalf("chain should end: combo %q", ps.combo)
	}
}

func TestPlayJoanLightChainRows(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	a1 := nextComboRow(ps.actions, "", 'A')
	if a1 == nil {
		t.Skip("no STAND/ATTACK A row")
	}
	a2 := nextComboRow(ps.actions, "A", 'A')
	if a2 == nil {
		t.Skip("no STAND/ATTACK AA row with a clip")
	}
	if a2 == a1 || a2.Row.Combo != "AA" {
		t.Fatalf("AA row: %q", a2.Row.Combo)
	}
	ps.heroPress('A')
	if ps.combo != "A" || ps.current != a1 {
		t.Fatalf("first press: combo %q", ps.combo)
	}
	ps.hero.anim.Advance(a1.Row.StartTime + 1)
	ps.heroPress('A')
	if ps.queued != 'A' {
		t.Skipf("press at START_TIME+1 not accepted (%d..%d)", a1.Row.StartTime, a1.Row.EndTime)
	}
	ps.hero.anim.Advance(a1.Row.EndTime)
	ps.heroQueued()
	if ps.current != a2 {
		t.Fatalf("queued press did not advance to AA")
	}
}
