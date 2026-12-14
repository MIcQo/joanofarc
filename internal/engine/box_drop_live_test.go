package engine

import (
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
)

// actionKey is a frame with the keyboard binding of act pressed.
func actionKey(t *testing.T, ps *playSession, act input.Action) platform.InputSnapshot {
	t.Helper()
	in := keys()
	for _, b := range ps.bindings.Get(ps.scheme, act) {
		if b.Device != input.DeviceKeyboard {
			continue
		}
		if k, ok := input.KeyOf(input.Scancode(b.Code)); ok {
			in.KeysPressed[k] = true
			in.KeysDown[k] = true
			return in
		}
	}
	t.Skip("no keyboard binding")
	return in
}

// TestBoxBreakDropsContentLive: on mission 1 the hero's light attacks break a
// placed box (0x48A1F0) and its content lands on the floor as a ground item
// the world drawer shows.
func TestBoxBreakDropsContentLive(t *testing.T) {
	t.Parallel()
	eng, ps := bootPlay(t, 1, false)
	var box *structure.Structure
	for _, s := range ps.cb.structs.All() {
		if s.Proto.Class == structure.ClassBox && s.Content > 0 && !s.Proto.OpenWithInteract {
			box = s
			break
		}
	}
	if box == nil {
		t.Fatal("no breakable box with content on mission 1")
	}
	items := func() int {
		n := 0
		ps.mp.ents.Items.ForEachLive(func(_ int32, it *entities.Item) {
			if it.Tail != nil {
				n++
			}
		})
		return n
	}
	keepOnFloor(ps, box.Content) // the swing distance is inside the item's pick-up reach
	n0 := items()
	const d = 50
	from := [3]float32{box.Pos[0] - d, box.Pos[1], box.Pos[2]}
	placeHeroAt(ps, from, 0) // facing +x, towards the box
	for i := 0; i < 400 && box.Level > 0; i++ {
		if i%20 == 0 {
			ps.feed(actionKey(t, ps, input.ActLightAttack))
		} else {
			ps.feed(keys())
		}
		ps.tick(33)
		if i%20 == 19 {
			placeHeroAt(ps, from, 0)
		}
	}
	if box.Level != 0 {
		t.Fatalf("box not broken: level %d, struct hits %d", box.Level, ps.cb.StructHits)
	}
	for i := 0; i < 90; i++ { // the box fades out (2000 ms); the item stays
		ps.feed(keys())
		ps.tick(33)
	}
	t.Logf("hero at %v box at %v picked %d", ps.pos, ps.cb.structLocal(box.Pos), ps.pick.Picked)
	if ps.cb.BoxContents != 1 || items() != n0+1 {
		t.Fatalf("box content not on the floor: contents %d, floor items %d -> %d", ps.cb.BoxContents, n0, items())
	}
	// The world drawer shows it (stage_preview refreshActors -> Scene.Actors).
	eng.preview.refreshActors()
	l := ps.cb.structLocal(box.Pos)
	shown := false
	for _, pl := range eng.preview.stage.Scene.Actors {
		if pl.Name == "item" && absf(pl.Model[12]-l[0]) < 1 && absf(pl.Model[13]-l[1]) < 1 {
			shown = true
		}
	}
	if !shown {
		t.Fatal("dropped box content not drawn at the box")
	}
}
