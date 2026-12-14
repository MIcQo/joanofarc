package engine

import (
	"strconv"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/entities"
	"joanofarc/internal/rendering"
	"joanofarc/internal/ui"
)

// Overhead unit name labels (0x520E80 create, 0x5215F0 update, driver
// 0x43B890) [C i62 Q1]. A label exists only on units that also have an
// overhead HP bar (same creation filter and driver gates as the bar), that
// lead a team (0x44A660 = +0x33 != 0) or have a valid leader (0x4216D0). In
// RTS mode only the selected units show one. Text = name + " (" + level + ")":
// a leader shows its own +0x3D name, a member its leader's +0x7F ShortName;
// the level is the labelled unit's own (+0x124). Font verdana12_reg_outline,
// colour 0x42A260(r,g,b,a) = (245,65,33,255) hostile to the controlled hero
// else (76,127,255,255) [C i63 Q6.1: the vertex packer 0x5E95B0 stores a
// little-endian D3DCOLOR, so the arguments are R, G, B, A]. Companions are
// labelled too: every spawn path sets +0x102 = 1 and only the controlled hero
// has 0 [C i63 Q6.3]; the port's filter has no +0x102 test, so nothing to do.
//
// Anchor: feet + 96 (+30 mounted) + 0.064 * k with k = depth / near, the text
// centred on it. The original draws a camera-facing glyph mesh (quads in the
// local YZ plane, one mesh unit = one font pixel, 0x625C50 scale 1.0) sized
// h = k * 0.0044 * (+0x33), w = k * 0.0044 * (+0x2F) [C i63 Q6.2]: a constant
// 0.0044/near * yScale * H/2 screen px per font px = 0.0011 * cot(22.5 deg) *
// 384 = 1.02 at 768 lines with the default 45 deg fov (nameGlyphScale). The
// port has no world-space text pass, so the label is queued as HUD text at the
// font's native size centred on the projected anchor (2 % smaller) [H].
const (
	// nameGlyphScale is the label's screen px per font px at 768 lines:
	// 0.0044 / overheadNear * cot(22.5 deg) * 384 [C i63 Q6.2].
	nameGlyphScale = 0.0044 / overheadNear * 2.4142135 * 384
	nameAnchorZ    = 96.0  // 0x9D7A80
	nameLiftK      = 0.064 // 0x9D7A88
	nameMountedZ   = 30.0  // 0x9CFC04
)

// nameOn is the +0x2B flag. F11 (0x562F40, key 0x5700) flips +0x23, +0x27
// and +0x2B together, and the driver 0x43B890 calls 0x522850 (remove bar and
// name) when +0x27 == 0, so F11 hides the labels [C i63 Q6.4]. The i62
// "frozen label" case needs +0x27 != 0 && +0x2B == 0, which F11 cannot
// produce; a cut scene zeroes all three (0x6CB9E0 / 0x6CAD50) and 0x6CC6A0
// restores them. Off therefore hides the label.
func (f *overheadFlags) nameOn() bool { return !f.set || f.name }

// overheadNameText is the label text of 0x520E80: the leader's own name or the
// leader's ShortName, then " (" + level + ")".
func overheadNameText(name string, level int) string {
	return name + " (" + strconv.Itoa(level) + ")"
}

// unitNameSource returns the name source of a unit's label and whether the
// unit may have one at all (it leads a team or has a valid leader record).
// [H] an empty record name falls back to the type's unit.res Name / ShortName
// (initUnit copies them into +0x3D / +0x7F as 0x4F8550 does, so this only
// covers a record that was not built through it).
func (ps *playSession) unitNameSource(u *entities.Unit) (string, bool) {
	if ps.mp == nil || ps.mp.ents == nil {
		return "", false
	}
	typeName := func(r *entities.Unit, key string) string {
		sc := ps.mp.script
		if sc == nil || sc.unitsHost == nil || sc.unitsHost.utypes == nil {
			return ""
		}
		if ut, ok := sc.unitsHost.utypes.ByID(unitTypeID(r)); ok {
			return ut.Def.Raw[key]
		}
		return ""
	}
	if teamLeader(u) {
		n := cString(u.Raw[0x3D : 0x3D+0x40])
		if n == "" {
			n = typeName(u, "name")
		}
		return n, true
	}
	l := rdI16(u.Raw[:], entities.UnitOffLeader)
	lr, ok := ps.mp.ents.Units.Get(int32(l))
	if l == 0 || !ok {
		return "", false
	}
	n := cString(lr.Raw[0x7F : 0x7F+0x20])
	if n == "" {
		n = typeName(lr, "shortname")
	}
	return n, true
}

// project maps a world point to the 1024x768 canvas, ok false behind the eye.
func projectToCanvas(vp mgl32.Mat4, p [3]float32) (x, y int, ok bool) {
	c := vp.Mul4x1(mgl32.Vec4{p[0], p[1], p[2], 1})
	if c[3] <= 0 {
		return 0, 0, false
	}
	nx, ny := c[0]/c[3], c[1]/c[3]
	if nx < -1.2 || nx > 1.2 || ny < -1.2 || ny > 1.2 {
		return 0, 0, false
	}
	return int((nx*0.5 + 0.5) * rendering.VirtualWidth), int((1 - (ny*0.5 + 0.5)) * rendering.VirtualHeight), true
}

// overheadNames lists the visible name labels of this frame (HUD model).
func (ps *playSession) overheadNames() []ui.NameLabel {
	pv := ps.pv
	if ps.cb == nil || pv == nil || pv.mission == nil || ps.mp == nil || ps.mp.ents == nil ||
		ps.cutActive() || !ps.overhead.barsOn() || !ps.overhead.nameOn() {
		return nil
	}
	rts := ps.rts != nil && ps.rts.Active
	cam := pv.cull.camera(pv)
	eye := cam.EyePosition()
	fwd := mgl32.Vec3(cam.Forward())
	vp := cam.ViewProj()
	heroU := ps.cb.get(ps.cb.hero)
	refPos := [3]float32(eye)
	if heroU != nil && !rts {
		refPos = ps.cb.pos(heroU)
	}
	var out []ui.NameLabel
	for _, rec := range ps.cb.order {
		cu := ps.cb.units[rec]
		// Same gates as the bar (a label exists only with a bar) [C i62 Q1.2].
		if cu == nil || cu.trig&overheadTriggerMask == 0 || !ps.cb.alive(cu) || cu.maxH <= 0 {
			continue
		}
		main := rec == ps.cb.hero
		if main && !rts {
			continue
		}
		if !main && cu.act == nil {
			continue
		}
		if !main && pv.mission.modelHidden != nil && pv.mission.modelHidden(rec) {
			continue
		}
		if rts && !ps.rts.Selected[int32(rec)] {
			continue // RTS: only the current selection shows names (0x453590)
		}
		p := ps.cb.pos(cu)
		if !main && !overheadLOD(refPos, p, heroU != nil) {
			continue
		}
		u, ok := ps.mp.ents.Units.Get(int32(rec))
		if !ok {
			continue
		}
		name, ok := ps.unitNameSource(u)
		if !ok {
			continue
		}
		z0 := p[2] + nameAnchorZ
		if ps.cb.mounted(cu) {
			z0 += nameMountedZ
		}
		base := mgl32.Vec3{p[0], p[1], z0}
		if !rts && base.Sub(eye).Len() > overheadMaxDist {
			continue // sizes drop to 0.01: invisible
		}
		depth := base.Sub(eye).Dot(fwd)
		if depth <= 0 {
			continue
		}
		k := depth / overheadNear
		x, y, vis := projectToCanvas(vp, [3]float32{p[0], p[1], z0 + nameLiftK*k})
		if !vis {
			continue
		}
		out = append(out, ui.NameLabel{
			Text: overheadNameText(name, entities.UnitLevel(u)), X: x, Y: y,
			Hostile: heroU != nil && ps.cb.hostile(cu, heroU),
		})
	}
	return out
}
