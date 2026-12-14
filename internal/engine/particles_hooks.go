package engine

import (
	"math"
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/physics"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// Particle triggers of the combat code (i47 section 3). The animscr.res
// record of an action carries six emitter slots (record +0x77 + slot*0x21
// name, +0x13D start ms, +0x155 end ms, +0x185 offset, +0x1CD lock type,
// +0x1D3 weapon type); 0x41B640 spawns one slot through 0x41A2A0 at the
// unit position plus the offset turned by the unit heading, starting
// StartTime ms and ending EndTime ms from now. Slot use:
//   - 0 and 1: the action start (0x501190 after 0x50DB80 posted the action
//     sounds); slot 1 is attached to the unit actor (0x41BD60 / 0x41B0D0);
//   - 2 and 3: weapon emitters (0x4991E0, weapon type +0x1D5/+0x1D6): at the
//     weapon item position, attached to the weapon actor node; the port
//     places them at the unit and attaches them to the unit [H: no weapon
//     node in the simulation; the two-handle reuse of 0x4991E0 is not
//     modelled];
//   - 4: on the victim when a melee hit is not blocked (0x5048B0);
//   - 5 of the DEFEND script: on the blocking victim (0x5048B0, 0x5051E0).
// The record's EmitterFlag (+0x75) gates every slot; a "none" name or a
// script that does not exist spawns nothing (0x4C2060 returns 0). A record
// with TerrainEmitterFlag (+0x76) takes the terrain path of 0x41B640
// (terrainSlot), also run every update for the hero's current action by
// 0x416680 (terrainFX).

const (
	fxSlotStart    = 0
	fxSlotAttached = 1
	fxSlotWeapon0  = 2
	fxSlotWeapon1  = 3
	fxSlotHit      = 4
	fxSlotBlock    = 5
)

// fx returns the emitter manager of the session (nil before the world
// objects exist).
func (ps *playSession) fx() *particleFX {
	if ps == nil || ps.pv == nil || ps.pv.objs == nil {
		return nil
	}
	return ps.pv.objs.fx
}

// spawnSlot is 0x41B640(script, actor, slot, unit) for a non-terrain record.
func (cb *combatSim) spawnSlot(h *resources.AnimScript, slot int, cu *cunit, attach bool) {
	fx := cb.ps.fx()
	if fx == nil || h == nil || cu == nil || h.EmitterFlag == 0 || slot >= len(h.Emitters) {
		return
	}
	em := h.Emitters[slot]
	if !em.Used() {
		return
	}
	name := em.FileName
	if h.TerrainEmitterFlag != 0 {
		if name = cb.ps.terrainScript(h, slot, cu.rec, cb.pos(cu)); name == "" {
			return
		}
		attach = attach || em.LockType != 0
	}
	off := [3]float32{em.X, em.Y, em.Z}
	yaw := cb.heading(cu)
	if slot == fxSlotWeapon0 || slot == fxSlotWeapon1 {
		yaw = 0 // 0x4991E0 passes yaw 0 (push at 0x502314)
	}
	f := fx.spawn(name, cb.pos(cu), off, yaw, em.StartTime, em.EndTime, 0)
	if f != nil && slot != fxSlotWeapon0 && slot != fxSlotWeapon1 {
		// 0x41A2A0 sets the unit's emitter clock +0x3A4 on every 0x41B640
		// spawn (the terrain gate reads it).
		if fx.dustAt == nil {
			fx.dustAt = map[int]uint32{}
		}
		fx.dustAt[cu.rec] = uint32(cb.ps.mm.clock)
	}
	if f == nil || !attach {
		return
	}
	f.attach = func() ([3]float32, bool) {
		if !cb.alive(cu) {
			return [3]float32{}, false
		}
		return rotOffset(cb.pos(cu), off, cb.heading(cu)), true
	}
}

// actionStartFX spawns slots 0 and 1 of the started attack action.
func (cb *combatSim) actionStartFX(cu *cunit, act *animation.Action) {
	if act == nil || act.Hit == nil {
		return
	}
	cb.spawnSlot(&act.Hit.AnimScript, fxSlotStart, cu, false)
	cb.spawnSlot(&act.Hit.AnimScript, fxSlotAttached, cu, true)
	// 0x501190 then the weapon slots 2 and 3 (0x4991E0, yaw 0 pushed at
	// 0x502314), each gated on its own: the slot's emitter name is not
	// "none" (spawnSlot) and its hand selector (EmitterWeaponType, record
	// +0x1D5+k [S: the parser field mapping]) picks a hand item that exists
	// and has an actor (+0x86) [C i52 r33, i57 row 37]. [PORT] attached to the unit, not the weapon
	// node.
	sc := &act.Hit.AnimScript
	for k, slot := range [2]int{fxSlotWeapon0, fxSlotWeapon1} {
		if slot < len(sc.Emitters) && cb.handItemShown(cu, sc.Emitters[slot].WeaponType) {
			cb.spawnSlot(sc, fxSlotWeapon0+k, cu, true)
		}
	}
}

// handItemShown is the hand selector of 0x501190 (l.538-600): 0 = the item
// in slot A (+0x1BD), 1 = slot B (+0x1BF), any other value none; the item
// must have an actor (+0x86), here a loaded model. The shot arrow taken into
// the hand sits in slot A. Every shipped weapon-slot emitter has selector 0.
// [PORT] the hero's slot B model is not drawn by the port and counts as
// absent.
func (cb *combatSim) handItemShown(cu *cunit, sel int) bool {
	if sel != 0 && sel != 1 {
		return false
	}
	if a := cu.act; a != nil {
		if sel == 0 && a.hand != nil {
			return true
		}
		hideA := cb.ps != nil && cb.ps.mp != nil && ownHandAHidden(cb.ps.mp.ents, int32(cu.rec))
		for _, w := range a.weapons {
			if w.slotB == (sel == 1) && !(hideA && !w.slotB) {
				return true
			}
		}
		return false
	}
	ps := cb.ps
	return sel == 0 && ps.pv != nil && ps.hero != nil && (ps.hero.weapon != nil || ps.hero.hand != nil)
}

// terrainScript is the terrain gate and name of 0x41B640 for slot of a
// TerrainEmitterFlag record and unit rec at pos; "" when nothing spawns:
//   - the unit made a terrain emitter less than MinSeparateDist ms ago
//     (unit +0x3A4, compared as milliseconds);
//   - the unit stands below a water surface (0x469D10);
//   - the unit is not the controlled hero (DAT_00A5B9E8);
//   - it rains or snows (0x41BF10(1) / (2));
//   - the ground texture is "none" (0x560EE0, case-insensitive).
//
// The name is "<slot name>_" + mud | snow | other (strstr on the ground
// texture name, case-sensitive, mud first) + ".txt", and must exist. On
// success the unit's terrain clock is set (0x41A2A0 writes +0x3A4). Last,
// the unit's OWN body (+0x2F5 -> +0x5C, not a mount) [C i52 #1, i55 Q8]:
// nothing when the body is more than 0.5 m above its floor (+0x218 / 46.1 +
// 0.5 < +0x1FE) or stands on a polygon with a model reference (+0x20E,
// polygon +0x24 != 0: a building floor). +0x1FE is the body z in metres:
// 0x6B18A0 writes +0x1F6..+0x1FE = actor position x 0x3CB1B35E (1/46.1) [C];
// +0x218 is the floor height in game units (the test divides it by 46.1).
// [PORT] the port takes the floor from the nav mesh at the unit.
func (ps *playSession) terrainScript(h *resources.AnimScript, slot, rec int, pos [3]float32) string {
	fx := ps.fx()
	if fx == nil || slot >= len(h.Emitters) || ps.mp == nil || ps.pv == nil || ps.pv.stage == nil {
		return ""
	}
	em := h.Emitters[slot]
	now := uint32(ps.mm.clock)
	if fx.dustAt == nil {
		fx.dustAt = map[int]uint32{}
	}
	if now-fx.dustAt[rec] < uint32(int32(em.MinSeparateDist)) {
		return ""
	}
	if inWater(ps.waterRegions(), pos) || rec != int(ps.recno) {
		return ""
	}
	if ps.raining() || ps.snowing() {
		return ""
	}
	tex := terrainTextureAt(ps.pv.stage.GRI, pos[0], pos[1])
	if strings.EqualFold(tex, "none") {
		return ""
	}
	kind := "other"
	switch {
	case strings.Contains(tex, "mud"):
		kind = "mud"
	case strings.Contains(tex, "snow"):
		kind = "snow"
	}
	name := strings.TrimSpace(em.FileName) + "_" + kind + ".txt"
	if fx.def(name) == nil {
		return ""
	}
	if ps.mp.stage != nil && ps.mp.stage.Nav != nil && terrainBodySkips(ps.mp.stage.Nav, pos) {
		return ""
	}
	return name
}

// terrainFX is the terrain part of 0x416680 for the controlled hero, run
// every update outside RTS mode: when the current action's record has
// EmitterFlag, TerrainEmitterFlag and a slot 0 name other than "none", slot
// 0 goes through 0x41B640 (terrainScript) at the hero, attached by its lock
// type. [C: 0x416680 l.51-67, 0x4F5210 l.676-687, 0x546BF0, map/*/*.stg] the water splash of 0x416680 needs a water box with two
// ParticleEffect entries (box +0x2C >= 2, script entry count - 1); no
// shipped CreateWater block has a second entry, so it never fires and is
// not ported.
func (ps *playSession) terrainFX() {
	if ps.rts.Active || ps.cb == nil || ps.current == nil || ps.current.Hit == nil {
		return
	}
	h := &ps.current.Hit.AnimScript
	if h.EmitterFlag == 0 || h.TerrainEmitterFlag != 1 || len(h.Emitters) == 0 || !h.Emitters[0].Used() {
		return
	}
	if cu := ps.cb.get(int(ps.recno)); cu != nil {
		ps.cb.spawnSlot(h, fxSlotStart, cu, false)
	}
}

// hitFX spawns slot 4 of the attacker's script on the victim.
func (cb *combatSim) hitFX(a, v *cunit) {
	if a.sw != nil && a.sw.hit != nil {
		cb.spawnSlot(&a.sw.hit.AnimScript, fxSlotHit, v, false)
	}
}

// blockFX spawns slot 5 of the DEFEND script (0x41A0E0("DEFEND")) on the
// blocking victim.
func (cb *combatSim) blockFX(v *cunit) {
	if fx := cb.ps.fx(); fx != nil && fx.defend != nil {
		cb.spawnSlot(fx.defend, fxSlotBlock, v, false)
	}
}

// levelUpFX is the level-up flash of 0x522C40: flash.txt at the unit, lock
// mode 1, no delay, 5000 ms, attached to the unit actor (0x41BD60 /
// 0x41B0D0). The quiet flag param_1 of 0x522C40 skips it
// (unitsHost.LevelUpQuiet, set by SetLevel).
func (ps *playSession) levelUpFX(rec int) {
	fx := ps.fx()
	if fx == nil || ps.cb == nil {
		return
	}
	cu := ps.cb.get(rec)
	if cu == nil {
		return
	}
	cb := ps.cb
	if f := fx.spawn("flash.txt", cb.pos(cu), [3]float32{}, 0, 0, 5000, 0); f != nil {
		f.attach = func() ([3]float32, bool) {
			if !cb.alive(cu) {
				return [3]float32{}, false
			}
			return cb.pos(cu), true
		}
	}
}

// Weather emitters of the weather object 0x689CA0 (rain 0x68B380, snow
// 0x68B600, ripple 0x68B900): they live outside the emitter manager and are
// stepped by the weather update 0x68A170 itself (0x675E90 with the frame
// time), only while their kind is on and the hero is outside a shelter;
// otherwise they are frozen and not drawn (0x68A010 detaches the planes,
// 0x42CF20(0) hides them) [C].
const (
	fxRain = iota
	fxRipple
	fxSnow
)

var weatherScripts = [...]string{fxRain: "rain.txt", fxRipple: "ripple.txt", fxSnow: "snow.txt"}

// weatherSys returns weather emitter i, made on first use (nil when the
// script does not exist). The ripple starts stopped [H: 0x68B900 sets the
// started flag 0x41B170 but never 0x677250].
func (fx *particleFX) weatherSys(i int) *fxSystem {
	if fx == nil {
		return nil
	}
	if s := fx.weather[i]; s != nil {
		return s
	}
	d := fx.def(weatherScripts[i])
	if d == nil {
		return nil
	}
	s := &fxSystem{sys: rendering.NewPSystem(d, [3]float32{}, 0, 0, 0, 0), meshes: make([]platform.MeshID, len(d.Seqs))}
	if i == fxRipple {
		// Started but stopped, so StepDirect does not start it.
		s.sys.Restart(0)
		s.sys.Stop()
	}
	fx.weather[i] = s
	return s
}

// stepWeatherFX is the particle part of one 0x68A170(kind) call: kind 1 rain
// (rain emitter 250 above the hero, then roll() - the lightning roll - then
// the ripple), kind 2 snow (at the hero height). It returns whether kind 1
// ran its body (the lightning roll is made in between by the caller via
// roll). A hero inside an UMBRELLA place box (heroSheltered) skips the
// whole body (rain, lightning roll, ripple; snow) and hides the rain / snow
// emitter (0x42CF20(0)) [C i57 D48]. The original puts the rain emitter at
// the ridden mount's +0x218 + 250 while riding (confirmed; cosmetic, not
// added).
func (ps *playSession) stepWeatherFX(kind int, on bool, dtMs int, roll func()) {
	fx := ps.fx()
	heroOK := !ps.heroDead() // 0x428B70(hero) == 0 and the hero actor
	idx := fxRain
	if kind == 2 {
		idx = fxSnow
	}
	if !on {
		// 0x68A010: the planes of a kind that is off are detached.
		if fx != nil && fx.weather[idx] != nil {
			fx.weather[idx].sys.Hidden = true
		}
		if kind == 1 && fx != nil && fx.weather[fxRipple] != nil {
			fx.weather[fxRipple].sys.Hidden = true
		}
		return
	}
	if heroOK && ps.heroSheltered() {
		if fx != nil && fx.weather[idx] != nil {
			fx.weather[idx].sys.Hidden = true // 0x42CF20(0)
		}
		return
	}
	g := ps.cb.rng
	if kind == 1 {
		if heroOK {
			if s := fx.weatherSys(fxRain); s != nil {
				s.sys.Pos = [3]float32{ps.pos[0], ps.pos[1], ps.pos[2] + 250}
				s.sys.Hidden = false
				s.sys.StepDirect(dtMs, fx.nowMs, g)
			}
			if roll != nil {
				roll() // 0x590660 > 0.999 -> 0x68C600(rand(2, 5))
			}
			if s := fx.weatherSys(fxRipple); s != nil {
				// 0x469D10 at the hero: a water box with its byte +2 set
				// restarts the ripple at the water z + 0.1, else it stops.
				// [C: 0x4F5210 l.174-182, 674, 0x546B50] byte +2 is taken as the CreateWater "Ripple" key, 0 in
				// every shipped block, so the ripple never emits.
				s.sys.Stop()
				s.sys.Hidden = false
				s.sys.StepDirect(dtMs, fx.nowMs, g)
			}
		}
		return
	}
	if heroOK {
		if s := fx.weatherSys(fxSnow); s != nil {
			s.sys.Pos = ps.pos
			s.sys.Hidden = false
			s.sys.StepDirect(dtMs, fx.nowMs, g)
		}
	}
}

// heroSheltered is the shelter test of 0x68A170 (l.63-82): outside RTS mode
// (DAT_00A5B9F8 != 4), the places from the highest recno down whose kind
// byte +4 is 4 (UMBRELLA); the hero's world position is moved into place
// space by inverse(Rz(+0x36) * T(+0x2A)) when +0x36 != 0, then tested
// against the +0x3A box (0x60D5F0, bounds inclusive) [C i57 D48].
func (ps *playSession) heroSheltered() bool {
	if ps.rts != nil && ps.rts.Active || ps.mp == nil || ps.mp.ents == nil || ps.mp.stage == nil {
		return false
	}
	places := ps.mp.ents.Places
	w := [3]float32{ps.pos[0] + ps.mp.stage.Origin[0], ps.pos[1] + ps.mp.stage.Origin[1], ps.pos[2]}
	for rec := places.Slots(); rec >= 1; rec-- {
		p, ok := places.Get(int32(rec))
		if !ok || p.Raw[placeOffKind] != placeUmbrella {
			continue
		}
		if placeContains(p.Raw[:], w) {
			return true
		}
	}
	return false
}

// placeContains is the 0x68A170 point test of one place record.
func placeContains(raw []byte, w [3]float32) bool {
	f := func(off int) float32 { return rdF32(raw, off) }
	q := w
	if hd := f(placeOffHD); hd != 0 {
		dx, dy, dz := float64(w[0]-f(placeOffPos)), float64(w[1]-f(placeOffPos+4)), w[2]-f(placeOffPos+8)
		s, c := math.Sincos(float64(hd))
		q = [3]float32{float32(c*dx + s*dy), float32(-s*dx + c*dy), dz}
	}
	for i := range 3 {
		if q[i] < f(placeOffBox+4*i) || q[i] > f(placeOffBox+12+4*i) {
			return false
		}
	}
	return true
}

// stageFX starts the CreateParticle emitters of the shown stage (0x551930
// via 0x41BAF0: zero offset, follow byte 1, no delay, no end time), e.g. the
// S1L1 waterfall spray. Positions are stage-local, as the .stg stores them.
func (wo *worldObjects) stageFX() {
	ss := wo.pv.stage
	if wo.fx == nil || ss == nil || ss.Prefix == "" || wo.e == nil || wo.e.FS == nil {
		return
	}
	for _, p := range resources.LoadStageParticles(wo.e.FS, ss.Prefix) {
		wo.fx.spawn(p.Name, [3]float32{p.X, p.Y, p.Z}, [3]float32{}, p.Yaw, 0, 0, 1)
	}
}

// terrainBodySkips is the body test of 0x41B640 l.94-109 for a unit at pos.
// The original reads the stored body polygon +0x20E and floor +0x218 [C i69
// Q2]. [PORT] Only the played hero reaches this test (terrainScript), and the
// port keeps no stored polygon for the hero (physics/drive.go looks it up per
// step and is out of this change's scope), so it looks the polygon up here.
func terrainBodySkips(nav *world.NavMesh, pos [3]float32) bool {
	p := nav.FindPolygon(pos[0], pos[1], pos[2], 0)
	floor := nav.GridHeight(pos[0], pos[1])
	if p != nil {
		floor = nav.PolyHeight(p, pos[0], pos[1])
	}
	if floor*1.0/physics.UnitsPerMetre+0.5 < pos[2]/physics.UnitsPerMetre {
		return true
	}
	return p != nil && p.ModelRef != 0
}
