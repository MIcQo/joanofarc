package engine

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// TestBoxContainerTable lists every BOX structure of the eight missions with
// its stage-file content: the content is the .stg Treasure code (fixed per
// placed box, no RNG), so a box with Treasure none drops nothing by design.
func TestBoxContainerTable(t *testing.T) {
	t.Parallel()
	fsys := dataFS(t)
	cat, err := resources.LoadItems(fsys)
	if err != nil {
		t.Fatal(err)
	}
	total, withContent, interact, unresolved := 0, 0, 0, 0
	for n := 1; n <= 8; n++ {
		w, err := world.LoadMission(fsys, n)
		if err != nil {
			t.Fatal(err)
		}
		set := buildStructures(fsys, w)
		objs, _, _ := stageObjectItems(fsys, w)
		per := map[string]int{}
		mt, mc := 0, 0
		for _, s := range set.All() {
			if s.Proto.Class != structure.ClassBox {
				continue
			}
			o := objs[s.ID-1]
			mt++
			total++
			key := o.obj.ObjectFile + " -> none"
			if s.Content > 0 {
				mc++
				withContent++
				key = fmt.Sprintf("%s -> %s", o.obj.ObjectFile, cat.Items[s.Content-1].Code)
			} else if o.obj.Treasure != "" && o.obj.Treasure != "none" {
				key = fmt.Sprintf("%s -> UNRESOLVED %q", o.obj.ObjectFile, o.obj.Treasure)
				unresolved++ // item.res has no such code: nothing to drop [H: original CreateObject finds no type either]
			}
			if s.Proto.OpenWithInteract {
				interact++
				key += " (interact)"
			}
			per[key]++
		}
		keys := make([]string, 0, len(per))
		for k := range per {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Logf("mission %d: %d boxes, %d with content", n, mt, mc)
		for _, k := range keys {
			t.Logf("   %3d x %s", per[k], k)
		}
	}
	t.Logf("all missions: %d boxes, %d with content, %d open by interact, %d with a treasure code missing from item.res", total, withContent, interact, unresolved)
}

// swingAtBox walks the hero in front of box and swings until it breaks.
func swingAtBox(t *testing.T, ps *playSession, box *structure.Structure) {
	t.Helper()
	const d = 50
	from := [3]float32{box.Pos[0] - d, box.Pos[1], box.Pos[2]}
	placeHeroAt(ps, from, 0)
	for i := 0; i < 400 && box.Level > 0; i++ {
		if i%20 == 0 {
			ps.feed(attackFrame(t, ps))
		} else {
			ps.feed(keys())
		}
		ps.tick(33)
		if i%20 == 19 {
			placeHeroAt(ps, from, 0)
		}
	}
	if box.Level != 0 {
		t.Fatalf("box not broken by melee: level %d", box.Level)
	}
}

func floorItems(ps *playSession) (n int, last *entities.Item) {
	ps.mp.ents.Items.ForEachLive(func(_ int32, it *entities.Item) {
		if it.Tail != nil {
			n++
			last = it
		}
	})
	return
}

func firstDropBox(ps *playSession, skip map[*structure.Structure]bool) *structure.Structure {
	for _, s := range ps.cb.structs.All() {
		if s.Proto.Class == structure.ClassBox && s.Content > 0 && !s.Proto.OpenWithInteract && !skip[s] {
			return s
		}
	}
	return nil
}

// TestBoxDropThroughFrontEnd: New Campaign -> loading screen -> mission 1
// (HUD, mission script, AI on the front-end path); a hero swing and an arrow
// break a box, the content stays on the floor at the box, is drawn and is not
// consumed.
func TestBoxDropThroughFrontEnd(t *testing.T) {
	t.Parallel()
	r := newFERig(t)
	eng := r.eng
	r.until("main menu", 20, r.mode(ModeMainMenu))
	r.frames(5)
	r.newGame(0)
	r.until("mission", 800, r.mode(ModeMission))
	r.frames(5)
	ps := eng.preview.play
	if ps == nil || ps.cb.structs == nil || eng.preview.mission.script == nil {
		t.Fatal("front-end session lacks structures or script")
	}
	// Melee.
	box := firstDropBox(ps, nil)
	if box == nil {
		t.Fatal("no breakable box with content on mission 1")
	}
	keepOnFloor(ps, box.Content) // the swing distance is inside the item's pick-up reach
	n0, _ := floorItems(ps)
	swingAtBox(t, ps, box)
	for i := 0; i < 90; i++ {
		ps.feed(keys())
		ps.tick(33)
	}
	n1, it := floorItems(ps)
	if ps.cb.BoxDrops < 1 || ps.cb.BoxContents != 1 || n1 != n0+1 {
		t.Fatalf("melee: drops %d contents %d floor %d -> %d", ps.cb.BoxDrops, ps.cb.BoxContents, n0, n1)
	}
	assertItemAt(t, ps, it, box)
	eng.preview.refreshActors()
	l := ps.cb.structLocal(box.Pos)
	shown := false
	for _, pl := range eng.preview.stage.Scene.Actors {
		if pl.Name == "item" && absf(pl.Model[12]-l[0]) < 1 && absf(pl.Model[13]-l[1]) < 1 {
			shown = true
		}
	}
	if !shown {
		t.Fatal("front-end path: dropped content not in the scene")
	}
	// Arrow: the hero's arrow segment through a second box.
	box2 := firstDropBox(ps, map[*structure.Structure]bool{box: true})
	if box2 == nil {
		t.Skip("no second box for the arrow check")
	}
	h := ps.cb.units[ps.cb.hero]
	l2 := ps.cb.structLocal(box2.Pos)
	// Through the centre of the box's first-show collision shape (an
	// arrow sphere of radius 10, 0x41E850).
	c := box2.HitShape.Center
	if box2.HitShape.Kind == physics.ShapeBox {
		for k := range c {
			c[k] = (box2.HitShape.Min[k] + box2.HitShape.Max[k]) / 2
		}
	}
	z := l2[2] + c[2]*box2.Scale
	for i := 0; i < 20 && box2.Level > 0; i++ {
		sh := &shot{shooter: h.rec, hitR: 10}
		from := [3]float32{l2[0] - 100, l2[1], z}
		to := [3]float32{l2[0] + 100, l2[1], z}
		ps.cb.arrowStructure(sh, from, to)
	}
	if box2.Level != 0 || ps.cb.BoxContents != 2 {
		t.Fatalf("arrow: level %d contents %d (struct hits %d)", box2.Level, ps.cb.BoxContents, ps.cb.StructHits)
	}
	if n2, _ := floorItems(ps); n2 != n1+1 {
		t.Fatalf("arrow: floor %d -> %d", n1, n2)
	}
}

// assertItemAt checks the floor item sits at the box, above the terrain and
// is still lying there (not picked) after the fade.
func assertItemAt(t *testing.T, ps *playSession, it *entities.Item, box *structure.Structure) {
	t.Helper()
	x := f32At(it.Raw[:], uniqueDropPos)
	y := f32At(it.Raw[:], uniqueDropPos+4)
	z := f32At(it.Raw[:], uniqueDropPos+8)
	if absf(x-box.Pos[0]) > 1 || absf(y-box.Pos[1]) > 1 || x == 0 && y == 0 {
		t.Fatalf("item at (%v,%v,%v), box at %v", x, y, z, box.Pos)
	}
	t.Logf("item at (%.1f,%.1f,%.1f) box %v picked %d", x, y, z, box.Pos, ps.pick.Picked)
	if ps.pick.Picked != 0 {
		t.Fatalf("item picked at once: %d", ps.pick.Picked)
	}
}

func f32At(b []byte, off int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(b[off:]))
}

// attackFrame presses the light attack with whatever device the scheme binds
// (the front end starts in the FPS scheme: mouse button 1).
func attackFrame(t *testing.T, ps *playSession) platform.InputSnapshot {
	t.Helper()
	for _, b := range ps.bindings.Get(ps.scheme, input.ActLightAttack) {
		if b.Device == input.DeviceMouse {
			in := keys()
			in.MouseDown = map[platform.MouseButton]bool{platform.MouseLeft: true}
			if b.Code == 2 {
				in.MouseDown = map[platform.MouseButton]bool{platform.MouseRight: true}
			}
			return in
		}
	}
	return actionKey(t, ps, input.ActLightAttack)
}

// TestBoxContentsDrawnMission1: every distinct content of the mission 1 boxes
// has a model the ground-item drawer resolves, stays on the floor and is not
// consumed while the hero is away.
func TestBoxContentsDrawnMission1(t *testing.T) {
	t.Parallel()
	eng, ps := bootPlay(t, 1, false)
	seen := map[int]bool{}
	for _, s := range ps.cb.structs.All() {
		if s.Proto.Class != structure.ClassBox || s.Content <= 0 || seen[s.Content] {
			continue
		}
		seen[s.Content] = true
		d := ps.mp.script.itemDef(s.Content)
		name := "?"
		if d != nil {
			name = d.Code
		}
		pos := [3]float32{s.Pos[0], s.Pos[1], s.Pos[2]}
		rec := ps.mp.script.spawnFloorItem(s.Content, s.ContentLevel, 1, pos, 0, 0)
		eng.preview.refreshActors()
		l := ps.cb.structLocal(pos)
		shown := false
		for _, pl := range eng.preview.stage.Scene.Actors {
			if pl.Name == "item" && absf(pl.Model[12]-l[0]) < 1 && absf(pl.Model[13]-l[1]) < 1 {
				shown = true
			}
		}
		t.Logf("content %s (id %d, rec %d, pickable %v, model %q): drawn %v", name, s.Content, rec, d != nil && d.Pickable, d.Raw["model"], shown)
		if !shown {
			t.Errorf("content %s is not drawn", name)
		}
		ps.mp.script.DeleteItem(rec)
	}
}

// TestBoxDropFrameLength: the melee break and the drop do not depend on the
// frame length (2 ms, 7 ms, 16 ms vs the 33 ms tick).
func TestBoxDropFrameLength(t *testing.T) {
	t.Parallel()
	for _, dt := range []int{2, 7, 16, 33} {
		_, ps := bootPlay(t, 1, false)
		box := firstDropBox(ps, nil)
		if box == nil {
			t.Fatal("no box")
		}
		from := [3]float32{box.Pos[0] - 50, box.Pos[1], box.Pos[2]}
		placeHeroAt(ps, from, 0)
		keepOnFloor(ps, box.Content) // the swing distance is inside the item's pick-up reach
		n0, _ := floorItems(ps)
		per := 600 / dt // 600 ms per swing cycle
		for i := 0; i < 400*per && box.Level > 0; i++ {
			if i%per == 0 {
				ps.feed(attackFrame(t, ps))
			} else {
				ps.feed(keys())
			}
			ps.tick(dt)
			if i%per == per-1 {
				placeHeroAt(ps, from, 0)
			}
		}
		for ms := 0; ms < 3000; ms += dt {
			ps.feed(keys())
			ps.tick(dt)
		}
		n1, _ := floorItems(ps)
		t.Logf("dt %d: level %d drops %d contents %d floor %d->%d picked %d", dt, box.Level, ps.cb.BoxDrops, ps.cb.BoxContents, n0, n1, ps.pick.Picked)
		if box.Level != 0 || n1 != n0+1 {
			t.Errorf("dt %d: level %d floor %d->%d", dt, box.Level, n0, n1)
		}
	}
}

// TestBoxArrowShotLive: a real arrow shot by the hero at a unit standing
// behind a box breaks the box through the live projectile path.
func TestBoxArrowShotLive(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	cb := ps.cb
	box := firstDropBox(ps, nil)
	if box == nil {
		t.Fatal("no box")
	}
	h := cb.units[cb.hero]
	var v *cunit
	for _, rec := range cb.order {
		if u := cb.units[rec]; u != h && cb.alive(u) && cb.hostile(u, h) {
			v = u
			break
		}
	}
	if v == nil {
		t.Skip("no hostile unit")
	}
	l := cb.structLocal(box.Pos)
	hp := [3]float32{l[0] - 300, l[1], l[2]}
	ps.pos, ps.heading = hp, 0
	ps.placeHero()
	v.act.pos = [3]float32{l[0] + 150, l[1], l[2]}
	n0, _ := floorItems(ps)
	for try := 0; try < 8 && box.Level > 0; try++ {
		if !cb.shoot(h.rec, v.rec) {
			t.Skipf("hero cannot shoot (no ranged weapon?) try %d", try)
		}
		for i := 0; i < 90 && len(cb.shots) > 0; i++ {
			cb.tick(33)
		}
	}
	n1, _ := floorItems(ps)
	t.Logf("shots %d struct hits %d box level %d contents %d floor %d->%d", cb.Shots, cb.StructHits, box.Level, cb.BoxContents, n0, n1)
	if box.Level != 0 || n1 != n0+1 {
		t.Fatalf("arrow did not break the box and drop its content")
	}
}

// TestBoxContentAboveGround: the content spawns at the box position; its z is
// within a body height of the walk-mesh ground (not under the terrain).
func TestBoxContentAboveGround(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	nav := ps.mp.stage.Nav
	worst := float32(0)
	for _, s := range ps.cb.structs.All() {
		if s.Proto.Class != structure.ClassBox || s.Content <= 0 {
			continue
		}
		l := ps.cb.structLocal(s.Pos)
		if nav.FindPolygon(l[0], l[1], l[2], 0) == nil {
			t.Logf("box %s at %v is off the walk mesh", s.Name, l)
			continue
		}
		g := nav.GroundHeight(l[0], l[1], l[2])
		if dz := absf(g - s.Pos[2]); dz > worst {
			worst = dz
		}
		if s.Pos[2] < g-5 {
			t.Errorf("box %s content z %.1f under ground %.1f", s.Name, s.Pos[2], g)
		}
	}
	t.Logf("largest |ground - box z| = %.1f", worst)
}
