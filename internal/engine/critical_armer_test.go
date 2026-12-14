package engine

import (
	"testing"
	"time"

	"joanofarc/internal/animation"
	"joanofarc/internal/resources"
)

func critRow(pos, mov, combo, avail string) *animation.Action {
	return &animation.Action{Row: resources.ActionRow{Position: pos, Movement: mov, Combo: combo, ComboAvail: avail}}
}

// 0x45F860(0): POSITION id 0 (not JUMP) / ATTACK rows with a combo of length != 1 and no C/D.
func TestCritEligibleRows(t *testing.T) {
	for _, c := range []struct {
		a    *animation.Action
		want bool
	}{
		{critRow("DEFAULT", "ATTACK", "AB", "Y"), true},
		{critRow("DEFAULT", "ATTACK", "ABBBBB", "Y"), true},
		{critRow("DEFAULT", "ATTACK", "A", "Y"), false},
		{critRow("DEFAULT", "ATTACK", "", "Y"), false},
		{critRow("DEFAULT", "ATTACK", "AC", "Y"), false},
		{critRow("DEFAULT", "ATTACK", "BD", "Y"), false},
		{critRow("DEFAULT", "IDLE", "AB", "Y"), false},
		{critRow("JUMP", "ATTACK", "AB", "Y"), false},
		{critRow("STAND", "ATTACK", "AB", "Y"), true},
		{critRow("jump", "ATTACK", "AB", "Y"), true}, // 0x4157C0 is a case-sensitive strcmp
	} {
		if got := critEligible(c.a); got != c.want {
			t.Errorf("%+v: %v", c.a.Row, got)
		}
	}
}

// 0x462970: draw before the table test, redraw while COMBOAVAIL is not Y,
// copy the letters, length = A/B count.
func TestCritArmFromDraws(t *testing.T) {
	var c criticalStrip
	c.buildList(&animation.ActionSet{Actions: []*animation.Action{
		critRow("DEFAULT", "ATTACK", "AB", "N"),
		critRow("DEFAULT", "ATTACK", "A", "Y"), // not listed (length 1)
		critRow("DEFAULT", "ATTACK", "BBA", "y"),
	}})
	if len(c.list) != 2 {
		t.Fatalf("list %d", len(c.list))
	}
	draws := []int{0, 0, 1}
	n := 0
	rand := func(k int) int { d := draws[n]; n++; return d }
	if c.armFrom(false, true, 5, rand) || n != 0 {
		t.Fatal("switch off: no draw")
	}
	if c.armFrom(true, false, 5, rand) || n != 1 || c.stampMs != 5 {
		t.Fatalf("no table: one draw then return (draws %d)", n)
	}
	if !c.armFrom(true, true, 9, rand) || n != 3 || string(c.seq) != "BBA" || c.stampMs != 9 {
		t.Fatalf("armed %q after %d draws", c.seq, n)
	}
	// No available row: the original hangs; the port gives up [PORT].
	var d criticalStrip
	d.buildList(&animation.ActionSet{Actions: []*animation.Action{critRow("DEFAULT", "ATTACK", "AB", "N")}})
	if d.armFrom(true, true, 0, func(int) int { return 0 }) {
		t.Fatal("no available row armed")
	}
}

// The strip expires CRI_TIME ms after arming on the game clock, the same with
// 2 ms and 33 ms frames.
func TestCritExpiryFrameIndependent(t *testing.T) {
	run := func(dt int) int64 {
		c := criticalStrip{armed: true, seq: []byte("AB")}
		for now := int64(0); now < 20000; now += int64(dt) {
			c.expire(now, 10000)
			if !c.armed {
				return now
			}
		}
		return -1
	}
	a, b := run(2), run(33)
	if a != 10000 || b < 10000 || b-a >= 33 {
		t.Fatalf("expiry 2 ms %d, 33 ms %d", a, b)
	}
}

// Live path: a big HP loss of the controlled hero arms the strip from the
// hero's own table (with the script switch on) and copies HP into +0x139.
func TestCritArmerLive(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps := eng.preview.play
	uh := ps.mp.script.unitsHost
	uh.Side().Set("critical_attack", 1)
	frames(eng, win, 1, 33*time.Millisecond)
	cu := ps.cb.get(int(ps.recno))
	u, _ := ps.mp.ents.Units.Get(ps.recno)
	if cu == nil || u == nil {
		t.Fatal("no hero")
	}
	u.MaxHP = int32(cu.hp)
	cu.hp -= ps.cb.kc.CriDiff // exactly CRI_DIFF: strict test, no arming
	frames(eng, win, 1, 33*time.Millisecond)
	if ps.crit.Arms != 0 || ps.crit.armed {
		t.Fatal("a loss of exactly CRI_DIFF armed the strip")
	}
	cu.hp--
	frames(eng, win, 1, 33*time.Millisecond)
	c := ps.crit
	if !c.armed || u.MaxHP != int32(cu.hp) {
		t.Fatalf("not armed: %+v mirror %d hp %d", c.armed, u.MaxHP, cu.hp)
	}
	if len(c.list) > 0 && (c.Arms != 1 || len(c.seq) < 2) {
		t.Fatalf("armed from the table: arms %d seq %q", c.Arms, c.seq)
	}
	t.Logf("list %d seq %q", len(c.list), c.seq)
	// A red potion copies the new HP into the mirror (0x50B4F0).
	ps.cb.drink(cu, 0x15, 5)
	if u.MaxHP != int32(cu.hp) {
		t.Fatalf("potion left the mirror at %d (hp %d)", u.MaxHP, cu.hp)
	}
}
