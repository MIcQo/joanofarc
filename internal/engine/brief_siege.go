package engine

import (
	"strconv"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/rendering"
	"joanofarc/internal/ui"
)

// Objective menu page 9, the siege weapons (ui/siege.go has the layout):
// open 0x73B160 -> 0x73B2E0, rows 0x73A320, spin 0x73B040 (from the menu
// update 0x721270), close 0x73B1C0 [C].

// siegeViewport is the preview camera +0x179's viewport (0x738E30:
// 0x613BF0(.., 0x68, 0xC5, 0x1BB, 0x22C)).
const (
	siegeViewX1, siegeViewY1 = 0x68, 0xC5
	siegeViewX2, siegeViewY2 = 0x1BB, 0x22C
)

// siegeAmbient is the preview scene +0x175's only light (0x738E30): type 0
// ambient (0x5C58A0(0)), intensity +0x30 = 1.0, colour (0xCF, 0xCF, 0xCF).
const siegeAmbient = float32(0xCF) / 255

// siegeCam is the per-row camera of 0x73A320 (dis 0x73AA68-0x73AB8F): the
// pivot is the type's Box3d centre in x / y at z 20 + add, heading 0, pitch
// 0x3E32B8C2 (0.17453 rad), distance by row.
var siegeCam = [6]struct{ dist, zAdd float32 }{
	{700, 70}, {200, 10}, {350, 20}, {300, 0}, {200, 0}, {950, 230},
}

// siegePreview is the preview actor +0x17D: the type's model at the origin,
// yaw +0xFE, playing F_IDLE.
type siegePreview struct {
	ua      *unitAssets
	anim    *animation.Animator
	yaw     float32 // radians (+0xFE)
	acc     int     // +0x1BF
	pose    rendering.Pose
	palette [][16]float32
}

// siegeAvail is 0x73B2E0's +0x1AD scan: a row is set when a live unit of
// its type exists. The flags are only ever set (the ctor 0x738E30 clears
// them once per menu object), so they accumulate over the mission.
func (h *hudRuntime) siegeAvail(sc *missionScript) [6]bool {
	if sc != nil && sc.ents != nil && sc.utypes != nil {
		var ids [6]int
		for i, su := range ui.SiegeUnits {
			if t, ok := sc.utypes.ByCode(su.Type); ok {
				ids[i] = t.ID
			}
		}
		sc.ents.Units.ForEachLive(func(_ int32, u *entities.Unit) {
			for i, id := range ids {
				if id != 0 && unitTypeID(u) == id {
					h.sc.siegeSeen[i] = true
					break
				}
			}
		})
	}
	return h.sc.siegeSeen
}

// siegeSelect is the row click of 0x73A320: a row other than the current
// loads DES\<file> (+0x1C3), the stats and a new preview actor, and resets
// the spin accumulator.
func (h *hudRuntime) siegeSelect(sc *missionScript, row int) {
	n := &h.sc.nav
	m := n.siegeRows
	if m == nil || row < 0 || row >= len(ui.SiegeUnits) || !m.Avail[row] || m.Sel == row {
		return
	}
	su := ui.SiegeUnits[row]
	m.Sel = row
	m.Text = h.desFile(su.File)
	m.Stat = h.siegeStat(sc, su.Type)
	n.siegeView = h.siegePreviewOf(sc, row)
}

// siegeStat reads the unit.res fields 0x739540 draws.
func (h *hudRuntime) siegeStat(sc *missionScript, code string) ui.SiegeStat {
	if sc == nil || sc.utypes == nil {
		return ui.SiegeStat{}
	}
	ut, ok := sc.utypes.ByCode(code)
	if !ok {
		return ui.SiegeStat{}
	}
	st := ui.SiegeStat{
		Name:      unitRaw(ut, "Name"),
		Dexterity: unitRawInt(ut, "Dexterity"),
		Defense:   unitRawInt(ut, "Defense"),
		Crew:      unitRawInt(ut, "AttachPointCount"),
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(unitRaw(ut, "RunSpeed")), 32); err == nil {
		st.RunSpeed = float32(f)
	}
	if sc.items != nil {
		st.RangeWeapon = sc.items.IDByCode(strings.TrimSpace(unitRaw(ut, "SRangeWeaponId")))
	}
	return st
}

// siegePreviewOf builds the preview of row: the type's character, the
// F_IDLE clip of the library of the last action row whose POSITION is not
// JUMP and MOVEMENT is IDLE (0x4157C0 / 0x415820 ids 0 and 1; the loop of
// 0x73A320 walks the rows from the end), looped, from the menu clock
// (0x5ABE30(lib, "F_IDLE", now, 1, 1, 500.0)); a library without F_IDLE
// leaves the actor unanimated (0x5B4A60 finds no clip). The camera is
// siegeCam's.
func (h *hudRuntime) siegePreviewOf(sc *missionScript, row int) *siegePreview {
	mp := h.e.preview.mission
	if mp == nil || mp.unitAssets == nil || sc == nil || sc.utypes == nil {
		return nil
	}
	ua := mp.unitAssets(ui.SiegeUnits[row].Type)
	if ua.err != nil || ua.char == nil || ua.mesh == nil {
		return nil
	}
	p := &siegePreview{ua: ua, anim: animation.NewAnimator(ua.char.Rig)}
	if lib, clip, ok := idleClip(ua); ok {
		p.anim.Play(lib, clip, animation.PlayOptions{Loop: true, BlendMs: 500})
	}
	box := func(k string) float32 { return float32(unitRawInt(mustType(sc, row), k)) }
	c := siegeCam[row]
	p.pose = rendering.Pose{
		PivotX:   (box("Box3dInfX") + box("Box3dSupX")) / 2,
		PivotY:   (box("Box3dInfY") + box("Box3dSupY")) / 2,
		PivotZ:   20 + c.zAdd,
		HDirDeg:  0,
		VDirDeg:  mgl32.RadToDeg(0.17453292),
		Distance: c.dist,
	}
	return p
}

// idleClip is the menu preview's clip choice (0x73A320 and 0x729120): the
// F_IDLE of the library of the last action row whose POSITION is not JUMP
// and MOVEMENT is IDLE (0x4157C0 / 0x415820 ids 0 and 1, walked from the
// end); false when that library has no F_IDLE (0x5B4A60 finds no clip) or no
// row matches.
func idleClip(ua *unitAssets) (*animation.Library, animation.Clip, bool) {
	if ua == nil || ua.char == nil || ua.char.Actions == nil {
		return nil, animation.Clip{}, false
	}
	acts := ua.char.Actions.Actions
	for i := len(acts) - 1; i >= 0; i-- {
		r := acts[i].Row
		if r.Position == "JUMP" || r.Movement != "IDLE" {
			continue
		}
		if lib := acts[i].Library; lib != nil {
			if clip, ok := lib.Clip("F_IDLE"); ok {
				return lib, clip, true
			}
		}
		break
	}
	return nil, animation.Clip{}, false
}

// mustType is the unit type of a siege row (zero value when missing).
func mustType(sc *missionScript, row int) entities.UnitType {
	t, _ := sc.utypes.ByCode(ui.SiegeUnits[row].Type)
	return t
}

// siegeAdvance is the per-frame part of the menu update for page 9: the
// spin 0x73B040 and the preview clip on the real clock.
func (h *hudRuntime) siegeAdvance(realDtMs int64) {
	n := &h.sc.nav
	p := n.siegeView
	if h.pages.Current != ui.PageBrief || n.page != 9 || p == nil || n.siegeRows == nil || n.siegeRows.Sel < 0 {
		return
	}
	p.yaw, p.acc = ui.SiegeSpin(p.yaw, p.acc, int(realDtMs))
	p.anim.Advance(int(realDtMs))
}

// subView is the preview camera's frame: the actor at the origin
// turned by its yaw, lit by the ambient light only, in the viewport.
func (p *siegePreview) subView() rendering.SubView {
	model := mgl32.HomogRotate3DZ(p.yaw)
	p.palette = animation.Palette(p.anim.Pose(), p.palette)
	return rendering.SubView{
		X1: siegeViewX1, Y1: siegeViewY1, X2: siegeViewX2, Y2: siegeViewY2,
		Pose: p.pose, Near: rendering.SubViewNear, Far: rendering.SubViewFar,
		Light: rendering.ActiveLightState{
			AmbientColor: [3]float32{siegeAmbient, siegeAmbient, siegeAmbient},
			FogStart:     rendering.SubViewFar, FogEnd: rendering.SubViewFar,
		},
		Planes: p.ua.mesh.Planes("actor", model, p.palette),
	}
}
