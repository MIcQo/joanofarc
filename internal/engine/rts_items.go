package engine

import (
	"math"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
)

// RTS hover kind 2 (item attack target) of 0x44AC60 [C i63 Q6.5]: with a
// non-empty selection group the nearest picked item is kind 2 when it is
//   - a GATE (class 1) with HP +0xC2 > 0, +0xD2 (FinalState) == 1 and the
//     state +0xD1 != +0xD2, hostile by 0x509590;
//   - a WALL (class 4) with HP +0xC6 > 0, hostile;
//   - a KEG (class 18), hostile;
//   - a BOX (class 10) whose type +0x25E (OpenWithInteract) is 0, with no
//     hostility test.
// 0x509590 is the 0x4B6860 hostility of the ECX unit's nation (+2) against the
// item nation and is 0 for item nation 0 [C]; ECX is taken to be the
// controlled hero [S]. 0x4450F0 then calls 0x6FE340(item) every frame while
// the cursor animation kind is 0 (hud rtsModel), so the item target panel
// stays up while hovered.

// rtsItemKind2 is the class filter of 0x44AC60 for one structure.
func (ps *playSession) rtsItemKind2(s *structure.Structure, nation int16) bool {
	if s == nil || s.Removed || s.Proto == nil {
		return false
	}
	hostile := func() bool {
		return s.Nation != 0 && ps.nationsHostile(nation, int16(s.Nation))
	}
	switch s.Proto.Class {
	case structure.ClassGate:
		return hostile() && s.HP > 0 && s.FinalState == 1 && s.State != s.FinalState
	case structure.ClassWall:
		return hostile() && s.HP > 0
	case structure.ClassKeg:
		return hostile()
	case structure.ClassBox:
		return !s.Proto.OpenWithInteract
	}
	return false
}

// rtsPickRadius is the item's world pick radius: half its larger .pro
// footprint, at least 40 (the unit pick radius) [H: the original picks the
// scene node's geometry].
func rtsPickRadius(s *structure.Structure) float32 {
	r := float32(max(s.Proto.Width, s.Proto.Height)) / 2
	return max(r, 40)
}

// rtsScreenItems projects the kind 2 candidates for PickAt; none without a
// selection (the 0x44AC60 group test).
func (ps *playSession) rtsScreenItems(vp mgl32.Mat4, eye mgl32.Vec3, w, h int) []input.ScreenItem {
	if ps.rts == nil || len(ps.rts.Selection()) == 0 || ps.cb == nil || ps.cb.structs == nil {
		return nil
	}
	nation := ps.heroNation()
	var out []input.ScreenItem
	for _, s := range ps.cb.structs.All() {
		if !ps.rtsItemKind2(s, nation) {
			continue
		}
		pos := ps.cb.structLocal(s.Pos)
		r := rtsPickRadius(s)
		center := mgl32.Vec3{pos[0], pos[1], pos[2] + r}
		x, y, ok := project(vp, center, w, h)
		if !ok {
			continue
		}
		d := center.Sub(eye).Len()
		if d <= 0 || math.IsNaN(float64(d)) {
			continue
		}
		out = append(out, input.ScreenItem{Recno: int32(s.ID), X: x, Y: y, Radius: float32(h) * r / d, Depth: d, Pos: pos})
	}
	return out
}
