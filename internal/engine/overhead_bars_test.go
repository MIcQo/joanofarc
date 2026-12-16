package engine

import (
	"testing"

	"joanofarc/internal/platform"
)

func TestOverheadRules(t *testing.T) {
	if overheadBodyZ(0) != 95 || overheadBodyZ(4) != 95 || overheadBodyZ(5) != 85 || overheadBodyZ(6) != 77 ||
		overheadBodyZ(8) != 825 || overheadBodyZ(10) != 625 || overheadBodyZ(11) != 360 {
		t.Fatal("BodyShape heights")
	}
	if c := overheadColour(true, 0); c != [4]float32{1, 0, 0, 128.0 / 255} {
		t.Fatalf("hostile rank 0 %v", c)
	}
	if c := overheadColour(false, 9); c[0] != 198.0/255 || c[3] != 128.0/255 {
		t.Fatalf("friendly rank clamp %v", c)
	}
	var f overheadFlags
	if !f.barsOn() {
		t.Fatal("bars default on")
	}
	f.toggle()
	if f.barsOn() || f.name || f.flag23 {
		t.Fatal("F11 turns all three off")
	}
	f.toggle()
	if !f.barsOn() || !f.name {
		t.Fatal("F11 again turns them on")
	}
}

// Live: an enemy near the hero gets a frame and two fill quads; F11 hides
// every bar and the controlled hero never has one outside RTS mode.
func TestOverheadBarsLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	wo := ps.pv.objs
	en, _ := aiSwingActor(ps)
	if en == nil {
		t.Skip("no hostile actor")
	}
	en.act.pos = [3]float32{ps.pos[0] + 100, ps.pos[1], ps.pos[2]}
	ps.pv.cull.on = false
	planes := wo.overheadBarPlanes(nil)
	n := 0
	for _, p := range planes {
		if p.Name != "lifebar" {
			t.Fatalf("unexpected plane %q", p.Name)
		}
		if mp := p.Model.Col(3); mp[0] == ps.pos[0] && mp[1] == ps.pos[1] {
			t.Fatal("the controlled hero has a bar outside RTS mode")
		}
		if mp := p.Model.Col(3); mp[0] == en.act.pos[0] && mp[1] == en.act.pos[1] {
			n++
			if mp[2] != en.act.pos[2]+95 {
				t.Fatalf("anchor z %v, want feet + 95", mp[2])
			}
		}
	}
	if n != 3 {
		t.Fatalf("enemy bar planes %d, want frame + 2 fills", n)
	}
	// An animated NPC can lack the AI flag required for label creation.
	r := ps.cb.record(ps.cb.get(en.rec))
	dropLabel(r)
	delete(ps.cb.shown, en.rec)
	putU16(r.Raw[:], 0x102, 0)
	ps.cb.showLabels()
	if !ps.cb.shown[en.rec] {
		t.Fatal("NPC outside world")
	}
	for _, p := range wo.overheadBarPlanes(nil) {
		if mp := p.Model.Col(3); mp[0] == en.act.pos[0] && mp[1] == en.act.pos[1] {
			t.Fatal("non-AI NPC has a bar")
		}
	}
	putU16(r.Raw[:], 0x102, 1)
	delete(ps.cb.shown, en.rec)
	ps.cb.showLabels()
	in := keys()
	in.KeysPressed[platform.KeyF11] = true
	ps.feed(in)
	if got := wo.overheadBarPlanes(nil); len(got) != 0 {
		t.Fatalf("F11: %d bar planes left", len(got))
	}
}
