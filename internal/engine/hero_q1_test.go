package engine

import (
	"encoding/binary"
	"joanofarc/internal/gameplay/structure"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
)

// Tranche Q1: live-path checks of hero and unit combat bugs seen in windowed
// play of mission 1.

// q1Boot boots mission 1 with Joan under the FPS scheme (mouse attacks), no
// AI and no mission script, on the fixed tick.
func q1Boot(t *testing.T) *playSession {
	t.Helper()
	_, ps := q1BootE(t)
	return ps
}

func q1BootE(t *testing.T) (*Engine, *playSession) {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{ConfigPath: filepath.Join(t.TempDir(), "joa.toml"), DataDir: root, Headless: true,
		Width: 640, Height: 480, Mission: 1, Play: true, Actor: "JOAN_OF_ARC", Scheme: "FPS", NoAI: true,
		SimSeed: 7, CosmeticSeed: 7, Pose: "8200,4950,0,0,25,0,500", FixedTick: true, NoMissionScript: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	return eng, eng.preview.play
}

// tapSnap is a poll in which the left button was pressed and released again:
// the button is not down, only the latched press shows.
func tapSnap() platform.InputSnapshot {
	s := keys()
	s.MousePressed = map[platform.MouseButton]bool{platform.MouseLeft: true}
	return s
}

// TestQ1MouseTapStartsAttack: every attack ends (action back to 0), and a
// left click whose press and release land in one poll then starts the light
// attack (action 0x1C), at 2, 7, 16 and 33 ms frames, with the tap in the
// first, a middle or the last of several polls folded into one tick. Before
// the fix the hero's swing never ended (locomotion swapped the finished clip
// for IDLE before the combat tick tested it), so action 0x1C stuck and later
// clicks were refused; and the sampler only saw MouseDown transitions, so a
// tap inside one poll was lost.
func TestQ1MouseTapStartsAttack(t *testing.T) {
	t.Parallel()
	ps := q1Boot(t)
	settle(ps)
	rec := int(ps.recno)
	for _, dt := range []int{2, 7, 16, 33} {
		for _, polls := range []int{1, 3} {
			for at := 0; at < polls; at++ {
				for i := 0; i < 4000/dt && ps.cb.actionOf(rec) != 0; i++ {
					ps.feed(keys())
					ps.tick(dt)
				}
				if ps.cb.actionOf(rec) != 0 {
					_, c, _ := ps.hero.anim.Clip()
					t.Fatalf("dt %d polls %d at %d: hero never returned to idle (action %#x sw %v oneShot %v clip %q el %d fin %v queued %c combo %q)", dt, polls, at, ps.cb.actionOf(rec), ps.heroCU().sw != nil, ps.oneShot, c.Name, ps.hero.anim.ElapsedMs(), ps.hero.anim.Finished(), ps.queued, ps.combo)
				}
				// The original refuses a new start for 250 ms after an attack
				// clip ends (+0x23F, 0x7C7AB0 / 0x4367C0; not ported): tap later.
				for i := 0; i < 300/dt+1; i++ {
					ps.feed(keys())
					ps.tick(dt)
				}
				for p := 0; p < polls; p++ { // frames without a tick fold into the next one
					if p == at {
						ps.feed(tapSnap())
					} else {
						ps.feed(keys())
					}
				}
				ps.tick(dt)
				if got := ps.cb.actionOf(rec); got != 0x1C || ps.combo != "A" {
					t.Fatalf("dt %d polls %d tap at %d: action %#x combo %q, want a light attack", dt, polls, at, got, ps.combo)
				}
			}
		}
	}
}

// TestQ1ComboStepsNeedTheSkill: a chain step plays only when its row is
// COMBOAVAIL 'Y' or the NEW_COMBO skill of that combo string is learned
// (0x4367C0 -> 0x416ED0 / 0x50D170). Joan's A..AAAA rows are 'Y' in the
// shipped data and chain from the start; AAAAA is 'N' and needs the skill.
func TestQ1ComboStepsNeedTheSkill(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	byCombo := map[string]*animation.Action{}
	for _, a := range ps.actions.Actions {
		if a.Row.Position == "STAND" && a.Row.Movement == "ATTACK" && a.HasClip {
			byCombo[a.Row.Combo] = a
		}
	}
	for _, c := range []string{"AA", "AAA", "AAAA"} {
		if a := byCombo[c]; a == nil || !ps.comboStepAllowed(a) {
			t.Fatalf("%s: want available from the start (COMBOAVAIL Y)", c)
		}
	}
	locked := byCombo["AAAAA"]
	if locked == nil || strings.TrimSpace(locked.Row.ComboAvail) != "N" {
		t.Skip("no AAAAA row with COMBOAVAIL N")
	}
	uh := ps.mp.script.unitsHost
	uh.putSkills(int(ps.recno), &entities.SkillTable{Entries: []entities.SkillEntry{}})
	if ps.comboStepAllowed(locked) {
		t.Fatal("AAAAA chains without the skill")
	}
	// The chain itself: AAAA queued plus A ends the chain instead of AAAAA.
	ps.combo = "AAAA"
	if ps.startCombo('A') || ps.combo != "" {
		t.Fatalf("AAAA+A started (combo %q)", ps.combo)
	}
	// Learn the NEW_COMBO skill whose code (Para1) is AAAAA.
	item := 0
	for i, r := range uh.std.UpItem {
		if upKind(r.Type) == skillNewCombo && strings.TrimSpace(r.Para1) == "AAAAA" {
			item = i + 1
		}
	}
	if item == 0 {
		t.Skip("no NEW_COMBO UPITEM row for AAAAA")
	}
	uh.putSkills(int(ps.recno), &entities.SkillTable{Entries: []entities.SkillEntry{{Item: item, Slots: 1, Taken: 0, Learned: 1}}})
	if ps.comboStepAllowed(locked) {
		t.Fatal("a purchasable (not taken) skill must not unlock the step")
	}
	uh.putSkills(int(ps.recno), &entities.SkillTable{Entries: []entities.SkillEntry{{Item: item, Slots: 1, Taken: 1, Learned: 1}}})
	if !ps.comboStepAllowed(locked) {
		t.Fatal("learned AAAAA skill does not unlock the step")
	}
	ps.combo = "AAAA"
	if !ps.startCombo('A') || ps.combo != "AAAAA" {
		t.Fatalf("learned AAAAA did not start (combo %q)", ps.combo)
	}
}

// TestQ1GuardPlaysOnceAndHolds: holding the defend key plays GUARD1 once and
// holds its last frame (action 0x2B does not loop, 0x4FF9F0), the same at 2
// and 33 ms frames.
func TestQ1GuardPlaysOnceAndHolds(t *testing.T) {
	t.Parallel()
	ps := q1Boot(t)
	var key platform.Key
	for _, b := range ps.bindings.Get(ps.scheme, input.ActDefend) {
		if b.Device == input.DeviceKeyboard {
			if k, ok := input.KeyOf(input.Scancode(b.Code)); ok {
				key = k
				break
			}
		}
	}
	if key == 0 || ps.anims["GUARD"] == nil {
		t.Skip("no defend key or GUARD row")
	}
	settle(ps)
	guard := ps.anims["GUARD"]
	dur := guard.Clip.DurationMs()
	for _, dt := range []int{2, 33} {
		last := -1
		for el := 0; el < 3000; el += dt {
			ps.feed(keys(key))
			ps.tick(dt)
			_, c, _ := ps.hero.anim.Clip()
			if c.Name != guard.Clip.Name || !rules.IsGuarding(ps.cb.actionOf(int(ps.recno))) {
				t.Fatalf("dt %d at %d ms: clip %q action %#x, want GUARD1 held", dt, el, c.Name, ps.cb.actionOf(int(ps.recno)))
			}
			if e := ps.hero.anim.ElapsedMs(); e < last {
				t.Fatalf("dt %d: guard clip restarted at %d ms", dt, el)
			} else {
				last = e
			}
		}
		if !ps.hero.anim.Finished() || ps.hero.anim.LocalMs() != dur {
			t.Fatalf("dt %d: guard not holding its last frame (local %v of %v)", dt, ps.hero.anim.LocalMs(), dur)
		}
		for i := 0; i < 20; i++ { // release
			ps.feed(keys())
			ps.tick(dt)
		}
		if rules.IsGuarding(ps.cb.actionOf(int(ps.recno))) {
			t.Fatal("guard kept after release")
		}
	}
}

// TestQ1SwordUnitShowsNoBow: equipment mode 1 (a melee weapon) draws the
// primary and secondary weapons only, mode 2 (bow alone) the bow (0x52B970,
// 0x4F8550). ENGLISH_LIGHT_INFANTRY carries a sword and a bow and shows the
// sword; ENGLISH_ARCHER shows its bow.
func TestQ1SwordUnitShowsNoBow(t *testing.T) {
	t.Parallel()
	eng, ps := q1BootE(t)
	got := map[string]int{}
	for _, a := range ps.mp.actors {
		got[a.unit.Code] = len(a.weapons)
	}
	for code, want := range map[string]int{"ENGLISH_LIGHT_INFANTRY": 1, "ENGLISH_ARCHER": 1, "FRENCH_LIGHT_INFANTRY": 1} {
		n, ok := got[code]
		if !ok {
			t.Logf("%s not in mission 1", code)
			continue
		}
		if n != want {
			t.Errorf("%s draws %d weapons, want %d", code, n, want)
		}
	}
	for _, a := range ps.mp.actors {
		if a.unit.Code != "ENGLISH_LIGHT_INFANTRY" {
			continue
		}
		items, err := resources.LoadItems(eng.FS)
		if err != nil {
			t.Fatal(err)
		}
		if keys := drawnWeaponKeys(items, a.unit); len(keys) != 2 || keys[0] != "pweaponid" {
			t.Fatalf("sword+bow unit keys %v", keys)
		}
		break
	}
}

// TestQ1KilledWalkerFalls: a unit killed while walking an order stops where
// it fell and keeps its DIE clip until the corpse is removed; before, the
// mover carried the body on and played IDLE on arrival, so it faded out
// standing. Same at 2 and 33 ms frames.
func TestQ1KilledWalkerFalls(t *testing.T) {
	t.Parallel()
	for _, dt := range []int{2, 33} {
		ps := q1Boot(t)
		settle(ps)
		var a *missionActor
		var cu *cunit
		for _, c := range ps.mp.actors {
			if u := ps.cb.get(int(c.recno)); u != nil && !u.hero && ps.cb.clip(u, "DIE") != nil && c.run != nil {
				a, cu = c, u
				break
			}
		}
		if a == nil {
			t.Skip("no unit with DIE and RUN rows")
		}
		goal := [3]float32{a.pos[0] + 400, a.pos[1], a.pos[2]}
		if !ps.mp.orderMove(a, goal) {
			goal = [3]float32{a.pos[0] - 400, a.pos[1], a.pos[2]}
			if !ps.mp.orderMove(a, goal) {
				t.Skip("no walkable route next to the unit")
			}
		}
		for i := 0; i < 200/dt; i++ {
			ps.mp.advanceUnits(dt)
			ps.tick(dt)
		}
		if a.mover == nil {
			t.Skip("walk ended early")
		}
		cu.hp = 0
		ps.cb.syncRecord(cu)
		ps.cb.afterDamage(cu, ps.heroCU())
		fell := a.pos
		die := ps.cb.clip(cu, "DIE")
		for el := 0; el < int(die.Clip.DurationMs())+3000; el += dt {
			ps.mp.advanceUnits(dt)
			ps.tick(dt)
			_, c, _ := cu.anim.Clip()
			if c.Name != die.Clip.Name || cu.action != rules.ActionDie {
				t.Fatalf("dt %d: %d ms after death clip %q action %#x, want DIE", dt, el, c.Name, cu.action)
			}
		}
		if a.pos != fell || a.mover != nil {
			t.Fatalf("dt %d: corpse moved %v -> %v (mover %v)", dt, fell, a.pos, a.mover != nil)
		}
	}
}

// TestQ1PickupReachUsesItemRadius: the walk-over pick-up reaches the item's
// collision sphere radius plus the hero's cylinder radius (0x49DA30, sphere
// from 0x41E850), not the hero radius alone.
func TestQ1PickupReachUsesItemRadius(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	sc := ps.mp.script
	id := 0
	for i := range sc.unitsHost.items.Items {
		d := &sc.unitsHost.items.Items[i]
		if d.Pickable && ui.ItemClassID(d.ItemClass) == itemClassGold && ps.itemPickRadius(i+1) > 0 {
			id = i + 1
			break
		}
	}
	if id == 0 {
		t.Skip("no pickable gold item with a model")
	}
	r := ps.itemPickRadius(id)
	reach := r + ps.heroRadius()
	t.Logf("item %d radius %v reach %v", id, r, reach)
	o := ps.mp.stage.Origin
	at := func(d float32) int32 {
		p := [3]float32{o[0] + ps.pos[0] + d, o[1] + ps.pos[1], ps.pos[2]}
		return int32(sc.spawnFloorItem(id, 1, 1, p, 0, 0))
	}
	far := at(reach + 1)
	ps.pickupScan()
	if _, ok := ps.mp.ents.Items.Get(far); !ok || ps.pick.Gold != 0 {
		t.Fatal("item beyond the reach was picked up")
	}
	sc.DeleteItem(int(far))
	near := at(reach - 1)
	ps.pickupScan()
	if it, ok := ps.mp.ents.Items.Get(near); ok && it.Tail != nil && binary.LittleEndian.Uint16(it.Raw[0x0A:]) == uint16(id) || ps.pick.Gold == 0 {
		t.Fatalf("item inside the reach (%v of %v) not picked up", reach-1, reach)
	}
	if math.IsNaN(float64(r)) {
		t.Fatal("radius NaN")
	}
}

// keepOnFloor gives item type id a zero collision radius, so the hero's
// pick-up reach is her own radius only: tests that break a box at swing
// distance keep its content on the floor.
func keepOnFloor(ps *playSession, id int) {
	if ps.pick.radius == nil {
		ps.pick.radius = map[int]float32{}
	}
	ps.pick.radius[id] = 0
	if ps.pick.boxRadius == nil {
		ps.pick.boxRadius = map[int]float32{}
	}
	ps.pick.boxRadius[id] = 0 // a box content spawn (itemRecPickRadius)
}

// i71 Q1: an ammo type 0xD..0x12 lying on the floor has the radius-10
// sphere of 0x41E850, but the same type spawned as box content (0x48A1F0 /
// 0x48BA70, through the structure Drop hook) has its mesh-bounds sphere.
func TestQ1BoxSpawnPickRadius(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	sc := ps.mp.script
	id := 0
	var mesh float32
	for i := range sc.unitsHost.items.Items {
		d := &sc.unitsHost.items.Items[i]
		if t := ui.ItemTypeID(d.ItemType); t < 0xD || t > 0x12 {
			continue
		}
		if r := modelSphereRadius(sc.unitsHost.fsys, itemWorldModel(d)); r > 0 && r != pickupAmmoR {
			id, mesh = i+1, r
			break
		}
	}
	if id == 0 || ps.cb.structs == nil || ps.cb.structs.Drop == nil {
		t.Skip("no ammo item with a model, or no structure hook")
	}
	o := ps.mp.stage.Origin
	p := [3]float32{o[0] + ps.pos[0] + 500, o[1] + ps.pos[1], ps.pos[2]}
	floor := int32(sc.spawnFloorItem(id, 1, 1, p, 0, 0))
	if r := ps.itemRecPickRadius(sc, floor, id); r != pickupAmmoR {
		t.Fatalf("floor ammo radius %v, want %v", r, pickupAmmoR)
	}
	box := structure.New(9999, &structure.Proto{Class: structure.ClassBox}, p, 0, 0)
	box.Content, box.ContentLevel = id, 1
	n := ps.cb.BoxContents
	ps.cb.structs.Drop(box)
	if ps.cb.BoxContents != n+1 {
		t.Fatal("box content not spawned")
	}
	var spawned int32
	for rec, fl := range sc.floor {
		if fl.boxSpawn {
			spawned = rec
		}
	}
	if spawned == 0 {
		t.Fatal("box spawn not marked")
	}
	if r := ps.itemRecPickRadius(sc, spawned, id); r != mesh {
		t.Fatalf("box spawn radius %v, want mesh %v", r, mesh)
	}
}
