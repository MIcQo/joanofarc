package engine

import (
	"math"
	"sort"

	"joanofarc/internal/animation"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// Ladders (docs/ghidra/i30b G7/G8, i34 3.4/3.5, i1 2.1; 0x4D6320 search,
// 0x4FAB10 climb start / end, 0x4AC910 attach offsets, 0x42D5C0 climb keys,
// 0x518890 up, 0x445000 down).
//
// A ladder is a stage item of class 0xB. INTERACT finds it through the item
// search 0x4D6320 (bottom end: within 90, on the ladder's forward side and
// facing it; top end: within 90 of base + height, behind it and facing out)
// and 0x4FAB10 attaches the hero (0x4AC910): heading = ladder yaw - 180,
// position = base + axis * d; from the top z = base + height - top - k and
// action 0x60 C_DN_SC, from the bottom action 0x66 C_UP_SA. While attached
// the climb handler replaces all movement: up from C_IDLE_A / C_IDLE_B starts
// C_UP_AB / C_UP_BA, or C_UP_AC / C_UP_BC once z + 22 * 5 (4.5 for LAHIRE,
// ALENCON, JEAN_DE_METZ) is not below the top (0x518890); down starts C_DN_AB
// / C_DN_BA while z > base + 1e-4, else C_DN_AS (0x445000). Leaving at the
// top (0x4FAB10 mode 1) moves the hero forward by the exit distance and up by
// the exit height; leaving at the bottom (mode 0) puts the feet on the base z.
//
// [H] (i57 r24) The clip root motion is not read: each A/B step moves the hero by one
// rung (22 units, the rung pitch of the 0x518890 test and the 0x4AC910 odd
// offset), the C transitions keep z, and the over-the-top state sits at the
// top-entry height. The ladder axis is the item heading's forward vector (the
// original reads the ladder model's node vector). A climb clip missing from
// the hero's table lasts climbFallbackMs.

// Climb action ids (0x415820 names).
const (
	actCIdleA = 0x59
	actCIdleB = 0x5A
	actCDnAB  = 0x5B
	actCDnAS  = 0x5C
	actCDnBA  = 0x5D
	actCDnCA  = 0x5E
	actCDnCB  = 0x5F
	actCDnSC  = 0x60
	actCUpAB  = 0x61
	actCUpAC  = 0x62
	actCUpBA  = 0x63
	actCUpBC  = 0x64
	actCUpCS  = 0x65
	actCUpSA  = 0x66
)

var climbNames = map[int]string{
	actCIdleA: "C_IDLE_A", actCIdleB: "C_IDLE_B", actCDnAB: "C_DN_AB", actCDnAS: "C_DN_AS", actCDnBA: "C_DN_BA",
	actCDnCA: "C_DN_CA", actCDnCB: "C_DN_CB", actCDnSC: "C_DN_SC", actCUpAB: "C_UP_AB", actCUpAC: "C_UP_AC",
	actCUpBA: "C_UP_BA", actCUpBC: "C_UP_BC", actCUpCS: "C_UP_CS", actCUpSA: "C_UP_SA",
}

const (
	ladderClass     = 0xB
	ladderRung      = 22.0   // _DAT_009D75C0
	ladderBottomEps = 1.0e-4 // _DAT_009D5360
	climbFallbackMs = 600    // [PORT] a climb clip missing from the table
)

// ladderTable is one row of the 0x4AC910 / 0x4FAB10 tables.
type ladderTable struct {
	D, Top, KEven, KOdd float32 // attach distance, top offset, fine offset
	ExitFwd, ExitUp     float32 // 0x4FAB10 mode 1 exit
	UpFactor            float32 // 0x518890: rungs above z still to climb
}

// ladderTableFor is the case-sensitive name switch (strcmp) of 0x4AC910,
// 0x4FAB10 and 0x518890.
func ladderTableFor(code string) ladderTable {
	switch code {
	case "LAHIRE":
		return ladderTable{D: 33.754, Top: 78.083, KEven: 5.572, KOdd: 5.946, ExitFwd: 43.754, ExitUp: 80.073, UpFactor: 4.5}
	case "ALENCON":
		return ladderTable{D: 22.761, Top: 83.589, KEven: 3.097, KOdd: 2.949, ExitFwd: 42.761, ExitUp: 83.589, UpFactor: 4.5}
	case "JEAN_DE_METZ":
		return ladderTable{D: 22.761, Top: 85.0, KEven: 1.638, KOdd: 1.638, ExitFwd: 37.687, ExitUp: 85.0, UpFactor: 4.5}
	}
	return ladderTable{D: 22.405, Top: 66.877, KEven: 10.668, KOdd: 10.668, ExitFwd: 45.201, ExitUp: 66.886, UpFactor: 5.0}
}

// ladderItem is one class-0xB stage item (world coordinates).
type ladderItem struct {
	Recno  int
	Pos    [3]float32
	YawDeg float32
	Height int // item type +0x26
}

func (l ladderItem) axis() [3]float32 {
	r := float64(l.YawDeg) * math.Pi / 180
	return [3]float32{float32(math.Cos(r)), float32(math.Sin(r)), 0}
}

// buildLadders lists the class-0xB items of a mission world.
func buildLadders(vf *vfs.FS, w *world.World) []ladderItem {
	if vf == nil || w == nil {
		return nil
	}
	objs, _, ok := stageObjectItems(vf, w)
	if !ok {
		return nil
	}
	var out []ladderItem
	for _, o := range objs {
		if int(o.spec.Class) != ladderClass {
			continue
		}
		out = append(out, ladderItem{Recno: o.build, Pos: [3]float32{o.spec.X, o.spec.Y, o.spec.Z},
			YawDeg: float32(o.spec.HD), Height: o.ty.Proto.Height})
	}
	return out
}

// ladderTopGrip is the hero's step after the top entry C_DN_SC (0x7C7AB0
// case 0x60, l.1250-1265): n = (i16)type+0x26 / 22 (C division), n % 2 == 0
// goes on to C_DN_CA (0x5E), else C_DN_CB (0x5F) [C i53 r42, i57 row 25].
// Only the AI / RTS path always takes 0x5E.
func ladderTopGrip(height int) int {
	if (int16(height)/22)%2 != 0 {
		return actCDnCB
	}
	return actCDnCA
}

// ladderAttach is 0x4AC910: the hero's position and heading on the ladder.
// top selects the top entry (dir == 0).
func ladderAttach(l ladderItem, code string, top bool) (pos [3]float32, headingDeg float32) {
	t := ladderTableFor(code)
	ax := l.axis()
	pos = [3]float32{l.Pos[0] + ax[0]*t.D, l.Pos[1] + ax[1]*t.D, l.Pos[2]}
	if top {
		k := t.KEven
		if (int16(l.Height)/22)&1 != 0 {
			k = t.KOdd
		}
		pos[2] += float32(l.Height) - t.Top - k
	}
	return pos, float32(wrap180(l.YawDeg - 180))
}

// climbState is the hero's ladder link (+0x1FD) and the running climb clip.
type climbState struct {
	ladder ladderItem
	active bool
	act    int // current climb action
	leftMs int // ms left of a one-shot climb clip; 0 = idle (C_IDLE_*)
	// Climbs counts attaches, Exits leaves (tests).
	Climbs, Exits int
}

// climbing is 0x42D690() != 0.
func (ps *playSession) climbing() bool { return ps.climb.active }

// ladderCandidates are the ladders as 0x4D6320 items.
func (ps *playSession) ladderCandidates() []interactItem {
	if ps.cb == nil || ps.mountOf(int(ps.recno)) != 0 {
		return nil // the mounted handler never reaches the climb start
	}
	out := make([]interactItem, 0, len(ps.cb.ladders))
	for _, l := range ps.cb.ladders {
		out = append(out, interactItem{Recno: l.Recno, Pos: l.Pos, Class: ladderClass, Busy: ps.climbing(),
			TopZ: float32(l.Height), Axis: l.axis(), YawDeg: l.YawDeg})
	}
	return out
}

// mergeItems puts the structure and ladder candidates in recno order (the
// original walks one item array).
func mergeItems(a, b []interactItem) []interactItem {
	out := append(append([]interactItem(nil), a...), b...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Recno < out[j].Recno })
	return out
}

// ladderByRecno finds a ladder of the session.
func (ps *playSession) ladderByRecno(rec int) (ladderItem, bool) {
	if ps.cb == nil {
		return ladderItem{}, false
	}
	for _, l := range ps.cb.ladders {
		if l.Recno == rec {
			return l, true
		}
	}
	return ladderItem{}, false
}

// heroCode is the controlled hero's unit type code.
func (ps *playSession) heroCode() string {
	if ps.cb != nil {
		if cu := ps.cb.get(int(ps.recno)); cu != nil {
			return cu.code
		}
	}
	return ""
}

// startClimb is 0x4FAB10(ladder, 1, dir): attach and start the entry clip.
// top is decided by the end the search matched.
func (ps *playSession) startClimb(l ladderItem, top bool) {
	o := ps.mp.stage.Origin
	pos, hd := ladderAttach(l, ps.heroCode(), top)
	ps.pos = [3]float32{pos[0] - o[0], pos[1] - o[1], pos[2]}
	ps.heading = hd
	ps.climb = climbState{ladder: l, active: true, Climbs: ps.climb.Climbs + 1, Exits: ps.climb.Exits}
	ps.oneShot, ps.queued, ps.combo = false, 0, ""
	if top {
		ps.climbPlay(actCDnSC)
	} else {
		ps.climbPlay(actCUpSA)
	}
	ps.climbPlace()
}

// climbClip is the hero's row for a climb action (any position).
func (ps *playSession) climbClip(act int) *animation.Action {
	if ps.actions == nil {
		return nil
	}
	if a, ok := ps.actions.Find(animation.ActionKey{Movement: climbNames[act]}); ok && a.HasClip {
		return a
	}
	return nil
}

// climbPlay starts a climb action; idles loop, the rest run once.
func (ps *playSession) climbPlay(act int) {
	ps.climb.act = act
	a := ps.climbClip(act)
	idle := act == actCIdleA || act == actCIdleB
	ps.climb.leftMs = 0
	if !idle {
		ps.climb.leftMs = climbFallbackMs
		if a != nil && a.DurationMs() > 0 {
			ps.climb.leftMs = a.DurationMs()
		}
	}
	if ps.hero != nil && ps.hero.anim != nil && a != nil {
		ps.setAnim(a, idle)
	}
	if ps.cb != nil {
		if cu := ps.cb.get(int(ps.recno)); cu != nil {
			cu.action = act
		}
	}
}

// climbPlace writes the hero pose (the body sleeps on the ladder).
func (ps *playSession) climbPlace() {
	ps.body = physics.Body{Z: ps.pos[2] / physics.UnitsPerMetre, OnGround: true}
	ps.bodyStepped = true
	ps.placeHeroSafe()
}

// climbLocomote is the climb frame handler 0x42D270; false when the hero is
// not on a ladder.
func (ps *playSession) climbLocomote(in input.Intent, dtMs int) bool {
	c := &ps.climb
	if !c.active {
		return false
	}
	if c.leftMs > 0 {
		c.leftMs -= dtMs
		if c.leftMs > 0 {
			return true
		}
		c.leftMs = 0
		ps.climbEnd()
		if !c.active {
			return true
		}
	}
	// Idle on the ladder: the climb keys (0x42D5C0; key angle above the
	// horizontal = up, below = down).
	switch {
	case in.Forward > 0:
		ps.climbUp()
	case in.Forward < 0:
		ps.climbDown()
	}
	ps.climbPlace()
	return true
}

// climbEnd applies the end of a one-shot climb clip.
func (ps *playSession) climbEnd() {
	c := &ps.climb
	t := ladderTableFor(ps.heroCode())
	topZ := func() float32 { p, _ := ladderAttach(c.ladder, ps.heroCode(), true); return p[2] }
	switch c.act {
	case actCUpSA, actCDnCA, actCUpBA:
		if c.act == actCUpBA {
			ps.pos[2] += ladderRung
		}
		ps.climbPlay(actCIdleA)
	case actCDnCB:
		ps.climbPlay(actCIdleB)
	case actCUpAB:
		ps.pos[2] += ladderRung
		ps.climbPlay(actCIdleB)
	case actCDnAB, actCDnBA:
		ps.pos[2] -= ladderRung
		if base := c.ladder.Pos[2]; ps.pos[2] < base {
			ps.pos[2] = base
		}
		if c.act == actCDnAB {
			ps.climbPlay(actCIdleB)
		} else {
			ps.climbPlay(actCIdleA)
		}
	case actCDnSC:
		ps.climbPlay(ladderTopGrip(c.ladder.Height))
	case actCUpAC, actCUpBC:
		ps.pos[2] = topZ()
		ps.climbPlay(actCUpCS)
	case actCUpCS:
		// 0x4FAB10(.., 0, 1): forward by the exit distance, up by the height.
		r := float64(ps.heading) * math.Pi / 180
		ps.pos[0] += float32(math.Cos(r)) * t.ExitFwd
		ps.pos[1] += float32(math.Sin(r)) * t.ExitFwd
		ps.pos[2] += t.ExitUp
		ps.leaveLadder()
	case actCDnAS:
		ps.pos[2] = c.ladder.Pos[2] // mode 0: feet on the ladder base
		ps.leaveLadder()
	}
}

// climbUp is 0x518890.
func (ps *playSession) climbUp() {
	c := &ps.climb
	t := ladderTableFor(ps.heroCode())
	top := c.ladder.Pos[2] + float32(c.ladder.Height)
	far := ladderRung*t.UpFactor+ps.pos[2] < top
	switch c.act {
	case actCIdleA:
		if far {
			ps.climbPlay(actCUpAB)
		} else {
			ps.climbPlay(actCUpAC)
		}
	case actCIdleB:
		if far {
			ps.climbPlay(actCUpBA)
		} else {
			ps.climbPlay(actCUpBC)
		}
	}
}

// climbDown is 0x445000.
func (ps *playSession) climbDown() {
	c := &ps.climb
	if c.act != actCIdleA && c.act != actCIdleB {
		return
	}
	if c.ladder.Pos[2]+ladderBottomEps < ps.pos[2] {
		if c.act == actCIdleA {
			ps.climbPlay(actCDnAB)
		} else {
			ps.climbPlay(actCDnBA)
		}
		return
	}
	ps.climbPlay(actCDnAS)
}

// leaveLadder is the detach of 0x4FAB10(.., 0, ..): +0x1FD = 0, the body
// wakes, the hero returns to idle.
func (ps *playSession) leaveLadder() {
	ps.climb.active = false
	ps.climb.Exits++
	if ps.cb != nil {
		if cu := ps.cb.get(int(ps.recno)); cu != nil {
			cu.action = 0
			cu.clbStamp = ps.cb.clock // +0x20F = DAT_00A500BA (0x4FAB10)
		}
	}
	ps.climbPlace()
	if ps.anims != nil {
		ps.setAnim(ps.anims["IDLE"], true)
	}
}

// interactLadder resolves a 0x4D6320 hit on a ladder: the end is the one the
// search matched (the bottom test runs first, as in the search).
func (ps *playSession) interactLadder(h interactHero, heroFwd [3]float32, rec int) bool {
	l, ok := ps.ladderByRecno(rec)
	if !ok {
		return false
	}
	ax := l.axis()
	bottom := dist3(l.Pos, h.Pos) <= ladderReach && dot3(ax, sub3(h.Pos, l.Pos)) >= 0 && dot3(ax, heroFwd) <= 0
	ps.startClimb(l, !bottom)
	return true
}

// setAll is Set.All for a possibly missing set.
func setAll(set *structure.Set) []*structure.Structure {
	if set == nil {
		return nil
	}
	return set.All()
}
