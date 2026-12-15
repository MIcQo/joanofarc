package engine

import (
	"encoding/binary"
	"math"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
)

// Bow range mode, the ctl+0xAC controller (docs/ghidra/i45-camera-aim.md
// sec 4): enter/leave 0x42B3C0 / 0x42B6E0, per frame 0x42AD50, look
// 0x42BCD0, fire 0x42BA40, first-person camera slot 1 0x42CB20, crosshair
// 0x42A8A0.

// Bow phases (the hero action while ctl+0xAC is set).
const (
	bowOff   = iota
	bowIdle  // in range mode, action idle (no ammo, or between shots)
	bowLoad  // action 0x30: the draw
	bowReady // action 0x36: aimed, waiting for the shot
	bowShoot // action 0x33: the release
)

// Range-mode action ids [C i16 Q4.4].
const (
	actBowLoad  = 0x30
	actBowReady = 0x36
	actBowShoot = 0x33
)

// Aim camera placement 0x42CB20 [C].
const (
	aimEyeHeight float32 = 70 // _DAT_009CFA0C
	aimEyeSide   float32 = 10 // 0x41200000 along the hero model row 1
	// aimLookK is the FPS range look 0x42BCD0 scale before the sensitivity
	// term: deg per count = ((sens+1)*0.7+0.2)*0.08 (_DAT_009CF9E8).
	aimLookK = 0.08
	// aimKeyStepDeg is the K/J range look step at class 3 (_DAT_009CF9DC,
	// -3 deg per call); applied per 33 ms tick [H: the original steps once
	// per frame].
	aimKeyStepDeg float32 = 3
	aimKeyRefMs   float32 = 33
	// bowReleaseLeftMs: the hero's arrow leaves once at most 650 ms (0x28A)
	// of the release action remain (0x7C7AB0 case 0x33/0x38 with the
	// remaining time of 0x5045F0) [C].
	bowReleaseLeftMs uint32 = 650
	crosshairStep    uint32 = 100 // ms per crosshair frame (ctl+0xC0)
	crosshairCount          = 12
)

// heroBow is the range mode state of the controlled hero.
type heroBow struct {
	phase    int
	stamp    uint32 // ctl+0x97: start of the draw (or the shot)
	shootEnd uint32 // the release clip end on the sim clock
	lock     int    // aim-assist target recno (ctl+0xBB), 0 = none
	manual   bool   // ctl+0xB9: the player aimed this frame, no auto search
	refH     float32
	aimH     float32    // slot-1 h_dir (ctl+0xAD), degrees
	aimV     float32    // slot-1 v_dir, degrees (positive looks down)
	frame    int        // crosshair frame ctl+0xBF, 1..12
	frameAt  uint32     // ctl+0xC0
	moving   bool       // a movement clip replaced the bow clip
	lookAt   uint32     // sim clock of the last look call (K/J step scaling)
	dir      [3]float32 // U+0x365: the shot direction stored by the fire
	launched bool       // the arrow of this release has left
}

func (ps *playSession) bowClip(name string) *animation.Action {
	return ps.heroRow(animation.ActionKey{Position: "STAND", Movement: name})
}

// hasBow: a bow item is equipped, or the unit type carries a ranged weapon.
func (cb *combatSim) hasBow(cu *cunit) bool {
	if eq := cb.equipment(cu); eq != nil && eq.Equipped[eqBow] != nil {
		return true
	}
	return cu.ranged > 0
}

// ammoLeft is the ranged ammo count: the equipped ammo stack, else the script
// side counter that get_unit_arrow_quantity reads.
func (cb *combatSim) ammoLeft(cu *cunit) int {
	if eq := cb.equipment(cu); eq != nil && eq.Equipped[eqAmmo] != nil {
		return int(int16(binary.LittleEndian.Uint16(eq.Equipped[eqAmmo][2:])))
	}
	if cb.ps.mp != nil && cb.ps.mp.script != nil {
		return max(cb.ps.mp.script.Side().Get(ammoKey(int32(cu.rec))), 0)
	}
	return 0
}

// useAmmo is 0x497490(item, 1): one less in the stack; the item is dropped at
// 0 (0x497440).
func (cb *combatSim) useAmmo(cu *cunit) {
	if eq := cb.equipment(cu); eq != nil && eq.Equipped[eqAmmo] != nil {
		b := eq.Equipped[eqAmmo]

		n := int16(binary.LittleEndian.Uint16(b[2:])) - 1
		if sc := cb.ps.mp.script; sc != nil {
			sc.Side().Set(ammoKey(int32(cu.rec)), max(0, int(n)))
		}
		if n <= 0 {
			eq.Equipped[eqAmmo] = nil
			binary.LittleEndian.PutUint32(eq.Raw[entities.EquippedSlotPtrOffsets[eqAmmo]:], 0)
			return
		}
		binary.LittleEndian.PutUint16(b[2:], uint16(n))
		return
	}
	if cb.ps.mp != nil && cb.ps.mp.script != nil {
		side := cb.ps.mp.script.Side()
		side.Set(ammoKey(int32(cu.rec)), max(side.Get(ammoKey(int32(cu.rec)))-1, 0))
	}
}

// aimEye is the slot-1 pivot = eye (dist 0) of 0x42CB20: the hero feet moved
// 10 units against model row 1 ((-sin h, cos h) for heading h), 70 up.
func (ps *playSession) aimEye() [3]float32 {
	hr := float64(ps.heading) * math.Pi / 180
	return [3]float32{ps.pos[0] + aimEyeSide*float32(math.Sin(hr)), ps.pos[1] - aimEyeSide*float32(math.Cos(hr)), ps.pos[2] + aimEyeHeight}
}

// aimView is the slot-1 camera in the form the aim assist reads.
func (ps *playSession) aimView() rules.AimView {
	return rules.AimView{Eye: ps.aimEye(), H: ps.bow.aimH, V: ps.bow.aimV, AimH: ps.bow.refH, AimV: 0,
		FPS: ps.scheme == input.SchemeFPS}
}

// aimCandidates are the hostile, living, non-horse, non-animal units with the
// body half-height lift, in the scan order of 0x42C260: recno descending, so
// with the strict distance compare a tie goes to the higher recno [C: i71 Q3e].
func (cb *combatSim) aimCandidates(self *cunit) []rules.AimCandidate {
	var out []rules.AimCandidate
	for i := len(cb.order) - 1; i >= 0; i-- {
		rec := cb.order[i]
		n := cb.units[rec]
		if n == self || !cb.alive(n) || !cb.hostile(self, n) || n.special == "HORSE" || n.special == "ANIMAL" {
			continue
		}
		p := cb.pos(n)
		p[2] += n.height * 0.5
		out = append(out, rules.AimCandidate{ID: rec, Pos: p})
	}
	return out
}

// bowAim keeps or searches the aim-assist lock (0x42C260/0x42C7C0 then
// 0x42C830), only while the player is not aiming by hand (ctl+0xB9 == 0).
func (ps *playSession) bowAim(cu *cunit) {
	if ps.bow.manual {
		return
	}
	cb, v := ps.cb, ps.aimView()
	ps.bow.lock = cb.aim.FindAimTarget(v, cb.aimCandidates(cu))
	if t := cb.units[ps.bow.lock]; ps.bow.lock != 0 {
		if t == nil || !cb.alive(t) || !cb.aim.AimLockHeld(v, cb.pos(cu), cb.pos(t)) {
			ps.bow.lock = 0
		}
	}
}

// bowEnter is 0x42B3C0: idle, first-person slot 1 at the hero heading with a
// level view, the hero model hidden (0x42CF20(0)), the draw if there is ammo
// and a first target search.
func (ps *playSession) bowEnter(cu *cunit) {
	cb := ps.cb
	ps.combo, ps.queued = "", 0
	cb.setGuard(cu.rec, false)
	h := float32(math.Mod(float64(ps.heading), 360))
	if h < 0 {
		h += 360
	}
	ps.bow = heroBow{phase: bowIdle, stamp: cb.clock, refH: h, aimH: h, frame: 1, frameAt: cb.clock, lookAt: cb.clock}
	cb.toIdle(cu)
	ps.setAnim(ps.anims["IDLE"], true)
	ps.oneShot = false
	if cb.ammoLeft(cu) > 0 {
		ps.bowDraw(cu)
	}
	ps.cam.Mode = input.CameraAim
	ps.placeAimCamera()
	ps.hero.hidden = true
	ps.setHeroZones(false) // 0x42B3C0: 0x427CC0(0) on the node's camera set (node_camera.go)
	ps.bowAim(cu)
}

// bowLeaveFor is 0x42B6E0 as its outside callers use it (cut-scene start
// 0x6CB9E0 / 0x6CAD50, hero switch 0x432300, victory 0x6E7900, game over
// 0x6B8AF0, load 0x41EA60): each calls it with 0 and with 1, so it leaves in
// every scheme except under RTS control (ctl[4] == 4 returns 0) [C: dq
// 0x42B6E0 l.19-33].
func (ps *playSession) bowLeaveFor() {
	if ps.rts.Active {
		return
	}
	ps.bowLeave()
}

// bowLeave is 0x42B6E0 / the forced exit of 0x42AD50: back to the follow
// camera with the slot-0 yaw it had, the hero shown and idle.
func (ps *playSession) bowLeave() {
	was := ps.bow.phase != bowOff
	ps.bow = heroBow{}
	ps.hero.hidden = false
	if !was {
		return
	}
	ps.setHeroZones(true) // 0x42B6E0 / 0x42AD50: 0x427CC0(1) (node_camera.go)
	// Idle only from the range actions 0x30..0x39 (0x42B6E0 / 0x42AD50).
	if cu := ps.heroCU(); cu != nil && ps.cb.alive(cu) && cu.action >= 0x30 && cu.action <= 0x39 {
		ps.oneShot, ps.current = false, nil
		ps.cb.toIdle(cu)
	}
	if was && ps.cam.Mode == input.CameraAim {
		// Slot 0 again (0x4297D0); 0x436190(1)/(0) then 0x4384E0 run until
		// the yaw reaches the hero heading: the camera ends behind the aim.
		ps.cam.Mode = input.CameraFollow
		ps.cam.YawOffset = 0
	}
}

func (ps *playSession) bowPlay(name string, loop bool) bool {
	a := ps.bowClip(name)
	if a == nil {
		return false
	}
	ps.current = nil
	ps.setAnim(a, loop)
	ps.oneShot = !loop
	return true
}

// bowDraw starts the draw 0x501190(0x30) and stamps ctl+0x97.
func (ps *playSession) bowDraw(cu *cunit) {
	ps.bow.phase, ps.bow.stamp = bowLoad, ps.cb.clock
	cu.action = actBowLoad
	if !ps.bow.moving {
		ps.bowPlay("SHTLOAD", false)
	}
}

// drawMs is the draw time of 0x42AD50: the SHTLOAD duration *
// 100/(q(RATE_OF_FIRE)+100).
func (ps *playSession) drawMs(cu *cunit) uint32 {
	a := ps.bowClip("SHTLOAD")
	if a == nil {
		return 0
	}
	return uint32(float32(a.DurationMs()) * 100 / float32(ps.cb.guarded(cu, rules.EnhRateOfFire)+100))
}

// heroBow runs the range mode controller for one frame (0x42A810 then
// 0x42AD50): toggle, fire on the light-attack edge in 0x36, mouse/key look,
// draw timing and the auto search. It reports whether range mode owns the
// frame (no melee, energy, rush or guard then).
func (ps *playSession) heroBow(f *input.Frame, light bool) bool {
	cb, cu := ps.cb, ps.heroCU()
	if cu == nil {
		return false
	}
	if ps.bow.phase == bowOff {
		// The toggle 0x42B3C0 is called only on the ctl+0xC4 == 0 side of the
		// three controllers: range mode cannot start on a horse.
		if f.IsPressed(input.ActRangeToggle) && ps.heroCanAct() && !ps.jumpPhase && !ps.ctlMounted {
			ps.bowEnter(cu) // no bow check on entry (0x42B3C0); draw and fire need one
			return true
		}
		return false
	}
	if !cb.alive(cu) || cb.heroLocked() || ps.jumpPhase {
		ps.bowLeave() // U+0x371 / dead [H: a hit reaction also leaves]
		return false
	}
	// 0x42A810: leave, else fire, else look.
	switch {
	case f.IsPressed(input.ActRangeToggle):
		ps.bowLeave()
		return true
	case light && ps.bow.phase == bowReady && cb.hasBow(cu) && cb.ammoLeft(cu) > 0:
		ps.bowFire(cu)
	default:
		ps.bowLook(f)
	}
	// Movement keys: manual aim, the lock is dropped (0x430480 range branch).
	if ps.scheme == input.SchemeFPS && (f.IsDown(input.ActMoveForward) || f.IsDown(input.ActMoveBack) ||
		f.IsDown(input.ActStrafeLeft) || f.IsDown(input.ActStrafeRight)) {
		ps.bow.manual, ps.bow.lock = true, 0
	}
	ps.bowFrame(cu)
	return true
}

// bowLook is 0x42BCD0. FPS: continuous, h -= dx*k, v += dy*k (inverted by the
// option); K/J: the arrows step by 3 deg along their screen angle. A pose
// outside AIM_HA of the entry heading (K/J) or of level (pitch) is dropped;
// a committed one turns the hero, clears the lock and marks manual aim. No
// mouse event: manual aim off, the auto search runs again.
func (ps *playSession) bowLook(f *input.Frame) {
	b := &ps.bow
	defer func() { b.lookAt = ps.cb.clock }()
	var dh, dv float32
	if ps.scheme == input.SchemeFPS {
		if f.MouseDX == 0 && f.MouseDY == 0 {
			b.manual = false
			return
		}
		sens := float64(ps.sampler.Sens)
		k := float32(((sens+1)*0.7 + 0.2) * aimLookK)
		inv := float32(1)
		if ps.sampler.InvertPitch {
			inv = -1
		}
		dh, dv = -f.MouseDX*k, f.MouseDY*k*inv
	} else {
		a := input.ScreenAngle(f.IsDown(input.ActMoveForward), f.IsDown(input.ActMoveBack), f.IsDown(input.ActTurnLeft), f.IsDown(input.ActTurnRight))
		if a < 0 {
			b.manual = false
			return
		}
		step := -aimKeyStepDeg * float32(ps.cb.clock-b.lookAt) / aimKeyRefMs
		ar := float64(a) * math.Pi / 180
		dv, dh = float32(math.Cos(ar))*step, float32(math.Sin(ar))*step
	}
	h, v := b.aimH+dh, b.aimV+dv
	for h > b.refH+180 {
		h -= 360
	}
	for h < b.refH-180 {
		h += 360
	}
	ha := ps.cb.aim.HalfAngle
	if (ps.scheme != input.SchemeFPS && float32(math.Abs(float64(h-b.refH))) >= ha) || float32(math.Abs(float64(v))) >= ha {
		return
	}
	b.aimH, b.aimV = h, v
	ps.heading = h
	ps.placeHero()
	b.lock, b.manual = 0, true
}

// bowFrame is 0x42AD50 after the camera placement: draw -> ready after the
// draw time, release end -> idle, idle with ammo -> draw again, the auto
// search, the crosshair frame.
func (ps *playSession) bowFrame(cu *cunit) {
	cb, b := ps.cb, &ps.bow
	if b.phase == bowLoad && cb.clock-b.stamp >= ps.drawMs(cu) {
		b.phase = bowReady
		cu.action = actBowReady
		if !b.moving && !ps.bowPlay("SHTIDLE", true) {
			ps.oneShot = false
		}
	}
	if b.phase == bowShoot && !b.launched && int32(b.shootEnd-cb.clock) <= int32(bowReleaseLeftMs) {
		ps.bowLaunch(cu)
	}
	if b.phase == bowShoot && int32(cb.clock-b.shootEnd) >= 0 {
		b.phase = bowIdle
		cu.action = 0
		if !b.moving {
			ps.setAnim(ps.anims["IDLE"], true)
			ps.oneShot = false
		}
	}
	if b.phase == bowIdle && cb.hasBow(cu) && cb.ammoLeft(cu) > 0 {
		ps.bowDraw(cu)
	}
	ps.bowAim(cu)
	for cb.clock-b.frameAt > crosshairStep {
		b.frameAt += crosshairStep + 1 // [PORT] the original re-stamps to now; this keeps 2 ms == 33 ms
		b.frame++
		if b.frame > crosshairCount {
			b.frame = 1
		}
	}
}

// bowFire is 0x42BA40: the direction is the lock target's feet + 60 z from
// the aim eye, else the camera forward; the release 0x33 starts. The arrow
// leaves when at most 650 ms of the release remain (bowLaunch).
func (ps *playSession) bowFire(cu *cunit) {
	cb, b := ps.cb, &ps.bow
	eye := ps.aimEye()
	dir := rules.AimRay(b.aimH, b.aimV)
	if t := cb.units[b.lock]; t != nil && b.lock != 0 && cb.alive(t) {
		p := cb.pos(t)
		d := [3]float32{p[0] - eye[0], p[1] - eye[1], p[2] + 60 - eye[2]}
		if l := len3f(d); l > 0 {
			dir = [3]float32{d[0] / l, d[1] / l, d[2] / l}
		}
	}
	b.phase, b.stamp = bowShoot, cb.clock
	cu.action = actBowShoot
	b.shootEnd = cb.clock
	if a := ps.bowClip("SHTOUT"); a != nil {
		b.shootEnd += uint32(a.DurationMs())
	}
	if !b.moving {
		ps.bowPlay("SHTOUT", false)
	}
	b.dir, b.launched = dir, false
	if int32(b.shootEnd-cb.clock) <= int32(bowReleaseLeftMs) {
		ps.bowLaunch(cu)
	}
}

// bowLaunch is the hero branch of the 0x7C7AB0 release: 0x431480 launches the
// arrow along U+0x365 through 0x5133E0, which spends one ammo.
func (ps *playSession) bowLaunch(cu *cunit) {
	cb, b := ps.cb, &ps.bow
	b.launched = true
	if !cb.hasBow(cu) || cb.ammoLeft(cu) <= 0 {
		return
	}
	from := physics.LaunchPoint(cb.arw, cb.pos(cu))
	d := b.dir
	if fam := cb.shotFamily(cu); fam == physics.FamPROJ || fam == physics.FamEXPL {
		prm := cb.projs[physics.FamilyNames[fam]]
		if prm.TL > 0 {
			from = physics.LaunchPoint(prm, cb.pos(cu))
			// Without a unit/item order, the launcher raises the aim ray
			// before multiplying by force. It does not renormalize it.
			d[2] = float32(float64(d[2]) + 0.1)
			var l physics.Launch
			for i := range d {
				l.Impulse[i] = d[i] * prm.FC
			}
			l.Velocity = physics.ForceVelocity(l.Impulse, prm.M, 1)
			cb.emitShot(cu, fam, from, l)
			return
		}
	}
	cb.launchArrow(cu, [3]float32{from[0] + d[0]*1000, from[1] + d[1]*1000, from[2] + d[2]*1000})
}

// placeAimCamera installs slot 1 (0x42CB20) on the play camera.
func (ps *playSession) placeAimCamera() {
	if ps.bow.phase == bowOff || ps.cam.Mode != input.CameraAim {
		return
	}
	e := ps.aimEye()
	ps.cam.Pose = input.Pose{X: e[0], Y: e[1], Z: e[2], HDir: ps.bow.aimH, VDir: ps.bow.aimV, Dist: 0}
}

// bowIntent is the range-mode movement (0x430480 range branch): the strafe
// table and the forward run go through the movement layer 0x5124B0 and do
// not turn the hero; no mouse turn. K aims with the arrows and stands
// (0x4343E0 l.139/289: range mode skips the movement block, only 0x42A810
// runs). J does the same: 0x432D30 l.319 runs only 0x42A810 [C i56 row 8].
func (ps *playSession) bowIntent(in input.Intent) input.Intent {
	if ps.scheme != input.SchemeFPS {
		return input.Intent{MoveAngle: -1}
	}
	in.FaceCamera, in.TurnDeg, in.Drift = false, 0, false
	return in
}

// bowStand restores the bow clip when the hero stops moving in range mode
// [H: the original shows the idle row (0x5124B0(1)) until the next action].
func (ps *playSession) bowStand() {
	if !ps.bow.moving {
		return
	}
	ps.bow.moving = false
	switch ps.bow.phase {
	case bowLoad:
		ps.bowPlay("SHTLOAD", false)
	case bowReady:
		ps.bowPlay("SHTIDLE", true)
	default:
		ps.setAnim(ps.anims["IDLE"], true)
		ps.oneShot = false
	}
}

// bowCamera runs after the camera update each tick: slot 1 follows the hero.
// The range mode ends only through the paths of i56 D9 [C]: 0x42B6E0 at the
// cut-scene start, hero switch, victory, game over, load and the toggle
// (bowLeaveFor; nothing under RTS control), 0x42A770 at the controller clear
// and the mount, and per frame 0x42AD50 on +0x371 or the hero's death. A
// camera track does not end it: while another camera mode runs the aim
// camera is not placed, and when the follow camera comes back the aim slot
// is active again [H: the track's end restores the previous slot].
func (ps *playSession) bowCamera() {
	if ps.bow.phase == bowOff {
		return
	}
	if cu := ps.heroCU(); cu == nil || !ps.cb.alive(cu) {
		ps.bowLeave() // 0x42AD50 also leaves when the hero is dead (0x42D0E0)
		return
	}
	if ps.cam.Mode == input.CameraFollow {
		ps.cam.Mode = input.CameraAim
	}
	if ps.cam.Mode != input.CameraAim {
		return
	}
	// A heading change from outside the look (the wall-slide turn, which in
	// the original turns the current camera too, 0x6A9570) moves the aim.
	ps.bow.aimH = ps.heading
	ps.placeAimCamera()
}

// crosshair is the 0x42A8A0 model: shown in range mode; red without a bow or
// ammo, green with a lock, else yellow.
func (ps *playSession) crosshair() ui.CrosshairModel {
	if ps == nil || ps.cb == nil || ps.bow.phase == bowOff {
		return ui.CrosshairModel{}
	}
	cu := ps.heroCU()
	return ui.CrosshairModel{Show: true, Frame: ps.bow.frame, Locked: ps.bow.lock != 0,
		NoAmmo: cu == nil || !ps.cb.hasBow(cu) || ps.cb.ammoLeft(cu) <= 0}
}
