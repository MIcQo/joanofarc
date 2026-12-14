package engine

import (
	"strings"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/world"
)

// A blocked melee hit requests the victim's GUARDR action 0x2D (0x5048B0
// l.194-216); 0x2D still blocks, so the next hit is blocked as well.
func TestBlockRequestsGuardR(t *testing.T) {
	cb, a, v, _, _, _ := combatAudioRig(t)
	v.action = 0x2B
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if cb.Blocks != 1 || v.action != 0x2D {
		t.Fatalf("blocks %d victim action %#x, want 1 and 0x2D", cb.Blocks, v.action)
	}
	a.sw = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2, done: map[int]bool{}}
	cb.tick(33)
	if cb.Blocks != 2 || cb.Hits != 0 || v.hp != 50 {
		t.Fatalf("0x2D did not block: blocks %d hits %d hp %d", cb.Blocks, cb.Hits, v.hp)
	}
}

// A victim without a GUARDR row keeps its action (0x416DC0(0x2D) == 0).
func TestBlockWithoutGuardRRowKeepsGuard(t *testing.T) {
	cb, a, v := synthetic(t)
	v.action = 0x2B
	a.sw, a.action = &swing{action: 0x1C, hit: swingHS(0, 100), dmg: 2, done: map[int]bool{}}, 0x1C
	cb.tick(33)
	if cb.Blocks != 1 || v.action != 0x2B {
		t.Fatalf("blocks %d action %#x", cb.Blocks, v.action)
	}
}

// Live: the hero holds GUARD; a block switches her to GUARDR, which plays
// once and holds its last frame; a second block while it plays does not
// restart it, one after it finished does; releasing the key ends the guard.
// Same at 2 ms and 33 ms frames.
func TestQ1BlockGuardRHolds(t *testing.T) {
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
	hero := ps.cb.units[int(ps.recno)]
	gr := ps.cb.clip(hero, "GUARDR")
	if key == 0 || ps.anims["GUARD"] == nil || gr == nil {
		t.Skip("no defend key, GUARD or GUARDR row")
	}
	settle(ps)
	dur := int(gr.Clip.DurationMs())
	for _, dt := range []int{2, 33} {
		for el := 0; el < 600; el += dt { // guard up
			ps.feed(keys(key))
			ps.tick(dt)
		}
		ps.cb.blockReact(hero)
		if hero.action != 0x2D {
			t.Fatalf("dt %d: action %#x after a block, want 0x2D", dt, hero.action)
		}
		pos := ps.pos
		last, reBlocked := -1, false
		for el := 0; el < dur+1500; el += dt {
			ps.feed(keys(key))
			ps.tick(dt)
			_, c, _ := ps.hero.anim.Clip()
			if c.Name != gr.Clip.Name || !rules.IsGuarding(hero.action) {
				t.Fatalf("dt %d at %d ms: clip %q action %#x, want GUARDR held", dt, el, c.Name, hero.action)
			}
			if !reBlocked && el >= dur/2 {
				ps.cb.blockReact(hero) // mid-clip: no restart
				reBlocked = true
			}
			if e := ps.hero.anim.ElapsedMs(); e < last {
				t.Fatalf("dt %d: GUARDR restarted at %d ms", dt, el)
			} else {
				last = e
			}
		}
		if !ps.hero.anim.Finished() || ps.pos != pos {
			t.Fatalf("dt %d: GUARDR not holding (finished %v, moved %v)", dt, ps.hero.anim.Finished(), ps.pos != pos)
		}
		ps.cb.blockReact(hero) // clip finished: requested again
		if ps.hero.anim.Finished() {
			t.Fatalf("dt %d: a block after the clip ended did not restart GUARDR", dt)
		}
		for i := 0; i < 20; i++ {
			ps.feed(keys())
			ps.tick(dt)
		}
		if rules.IsGuarding(hero.action) {
			t.Fatalf("dt %d: guard kept after release", dt)
		}
	}
}

// The light-hit rule applies to every attacker (0x5048B0 l.61-72): an AI
// unit's 'A' swing does not hit a downed victim, a 'B' swing does.
func TestAILightHitSkipsDownedVictim(t *testing.T) {
	for _, tc := range []struct {
		combo string
		hits  int
	}{{"A", 0}, {"AB", 1}} {
		cb, a, v := synthetic(t)
		v.action = 0x40 // knocked down
		hs := swingHS(0, 100)
		act := &animation.Action{Row: resources.ActionRow{Movement: "ATTACK", Combo: tc.combo, EndTime: 1000}, Hit: hs}
		cb.beginSwing(a.rec, 0x1C, act)
		if a.sw.light != (tc.combo == "A") {
			t.Fatalf("combo %q: light %v", tc.combo, a.sw.light)
		}
		cb.melee(a, v) // the hit resolution itself (a tick would stand the clip-less victim up)
		if cb.Hits != tc.hits {
			t.Fatalf("combo %q: AI hits on a downed victim = %d, want %d", tc.combo, cb.Hits, tc.hits)
		}
	}
}

// The level-up notice reads the unit type's sex (0x522C40: +0x117 == 'F' ->
// CHARMOVE 3): Joan is female, the French infantry male.
func TestQ1LevelUpNoticeSex(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, false)
	sc := ps.mp.script
	if sc == nil {
		t.Skip("no script")
	}
	seen := map[bool]bool{}
	sc.ents.Units.ForEachLive(func(rec int32, u *entities.Unit) {
		code := unitCode(sc, u)
		switch {
		case code == "JOAN_OF_ARC":
			if !levelUpFemale(sc, u) {
				t.Errorf("JOAN_OF_ARC not female")
			}
			seen[true] = true
		case strings.HasPrefix(code, "FRENCH_"):
			if levelUpFemale(sc, u) {
				t.Errorf("%s female", code)
			}
			seen[false] = true
		}
	})
	if !seen[true] || !seen[false] {
		t.Skip("no Joan or French unit")
	}
}

const v3TrkSample = "CreateTrackArray { size:1; }\nCreateTrack {\nmap_name:sample\ncode:CartTrk\ntrack_point_count:3\n" +
	"track_point_recno:1\ntrack_point_type:0\ntrack_point_pos_x:0\ntrack_point_pos_y:0\ntrack_point_pos_z:0\nadj_point_count:1\n" +
	"track_point_recno:2\ntrack_point_type:0\ntrack_point_pos_x:200\ntrack_point_pos_y:100\ntrack_point_pos_z:0\nadj_point_count:2\n" +
	"track_point_recno:3\ntrack_point_type:0\ntrack_point_pos_x:400\ntrack_point_pos_y:0\ntrack_point_pos_z:0\nadj_point_count:1\n" +
	"edge_start:1\nedge_end:2\nedge_start:2\nedge_end:3\n}\n"

// Carts (class 9) route over their unit track (0x505DD0 -> 0x4EB810 ->
// 0x4D3790); MOVE_ON_TRACK stores the id at +0x3C9 (0x4BFD70); other units
// keep the nav mesh; unit_track_to_id resolves the code case-insensitively.
func TestCartRoutesOverUnitTrack(t *testing.T) {
	w := newT3(t)
	ps := w.cb.ps
	ps.tracks = world.ParseTrk([]byte(v3TrkSample), 0, 0)
	w.rt.wireTracks()
	if ps.tracks.ID("carttrk") != 1 {
		t.Fatal("track id")
	}
	cart := w.cb.units[2].act
	cart.unit.Raw = map[string]string{"unitclass": "CART"}
	cart.pos = [3]float32{5, 0, 0}
	if _, use := ps.mp.trackRoute(cart, [3]float32{400, 0, 0}); use {
		t.Fatal("cart without a track id must keep the nav mesh")
	}
	en := queueOrder(w, 2, ai.Order{ID: ai.OrderMoveOnTrack, Prio: 1, P: [4]int{1, 1, 0, 0}, Deadline: 60000})
	_ = en
	w.step(33, 33)
	if ps.unitTrackID(2) != 1 {
		t.Fatalf("+0x3C9 = %d, want 1", ps.unitTrackID(2))
	}
	r, use := ps.mp.trackRoute(cart, [3]float32{400, 0, 0})
	want := [][3]float32{{0, 0, 0}, {200, 100, 0}, {400, 0, 0}, {400, 0, 0}}
	if !use || len(r) != len(want) {
		t.Fatalf("route %v use %v", r, use)
	}
	for i := range r {
		if r[i] != want[i] {
			t.Fatalf("route %v, want %v", r, want)
		}
	}
	foot := w.cb.units[3].act
	foot.unit.Raw = map[string]string{"unitclass": "HEAVY_INFANTRY"}
	ps.setUnitTrackID(3, 1)
	if _, use := ps.mp.trackRoute(foot, [3]float32{400, 0, 0}); use {
		t.Fatal("infantry must path normally")
	}
}

// The place box of 0x55A090 (i53): z runs Z-64 .. Z+H+64 in world space; a
// place with a heading keeps the original's local box (its readers compare
// world points against it, the quirk).
func TestPlaceBoxZRange(t *testing.T) {
	b := placeBox(1000, 2000, resources.PlaceDef{Width: 100, Length: 40, Height: 30, Z: 10})
	if b != [6]float32{950, 1980, -54, 1050, 2020, 104} {
		t.Errorf("box %v", b)
	}
	b = placeBox(1000, 2000, resources.PlaceDef{Width: 100, Length: 40, Height: 30, Z: 10, HD: 90})
	if b != [6]float32{-50, -20, -64, 50, 20, 94} {
		t.Errorf("rotated box %v", b)
	}
}

// The stage camera (0x427D90) runs on now - start, so the pose after the
// same elapsed time is identical at 2 ms and 33 ms frames, delay included.
func TestStageCameraFrameLength(t *testing.T) {
	fs := dataFS(t)
	tracks, err := resources.LoadCM(fs, "map/scenario2/S2L1.cm")
	if err != nil || len(tracks) == 0 {
		t.Skip("no S2L1.cm")
	}
	tr := tracks[0]
	run := func(dt int) (input.Pose, float64) {
		cc := &cutCamera{tp: input.NewTrackPlayer(tr), stage: true, delayMs: 500, speed: 1}
		for ms := 0; ms < 20526; ms += dt {
			cc.advance(dt)
		}
		return cc.tp.Pose(), cc.tp.TimeMs
	}
	// 20526 = 6*3421 = 622*33: both reach the same elapsed time exactly.
	p2, t2 := run(2)
	p33, t33 := run(33)
	if t2 != t33 || t2 != 20026 || p2 != p33 {
		t.Fatalf("2 ms: %v %v / 33 ms: %v %v", t2, p2, t33, p33)
	}
	if d := input.NewTrackPlayer(tr).Duration(); d != 52000 {
		t.Errorf("S2L1 track %v ms, want 52000", d)
	}
}
