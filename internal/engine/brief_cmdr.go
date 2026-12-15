package engine

import (
	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/rendering"
	"joanofarc/internal/ui"
)

// Objective menu page 4, the commanders (ui/brief_cmdr.go has the layout):
// open 0x728A90 -> 0x728390, input 0x7277A0, draw 0x725870 / 0x727740 [C].
//
// The preview of the selected commander: a row click that changes the
// selection +0x14F runs 0x729200, which rebuilds the actor +0x159 in scene
// +0x151 (0x729590) and points camera +0x155 at it; a scroll drops the
// selection and the actor. 0x4D48F0 renders the camera between the two 2-D
// passes of the menu: over the BG_F / BG_E / BG_M backdrop that 0x725870
// queued and under the IMG_F frame of 0x727740 (Batch2D.MarkUnderlay).

// Camera +0x155 of the ctor 0x724E00: viewport 0x613BF0(.., 0x23B, 0xCB,
// 0x376, 0x1C1), clip 0x613CA0(8.0, 520.0, 520.0); the scene's one light is
// the type 0 ambient (0x5C58A0(0)) of colour (0xCF, 0xCF, 0xCF), as the
// siege page's.
const (
	cmdrViewX1, cmdrViewY1 = 0x23B, 0xCB
	cmdrViewX2, cmdrViewY2 = 0x376, 0x1C1
	cmdrViewNear           = 8.0   // 0x41000000
	cmdrViewFar            = 520.0 // 0x44020000
)

// Camera pose of 0x729200 (dis 0x729263-0x7293E4). The pose starts as
// 0x616D50's default (heading, pitch and roll 0). 0x5BA160(1) runs on the
// model's bone tag table (actor[0] +0xC +0x44, dis 0x72931B-0x72932E) and
// returns the index of the first bone whose tag is 1, the bone-name registry
// id of "bip01 head" (table 0x9F7488), or -999. A non-zero index makes the
// pivot that bone's world position (actor node list +0x90, 0x5CF8F0) +
// (155, 0, -50) (_DAT_009DF180, _DAT_009CFC18), the pitch + 0.3 rad (the
// double at 0x9DECA0) and the distance 207.5 (0x434F8000); index 0 (cmp 0,
// je 0x7293A9) gives the pivot (65, -225, 228) at distance 300.
const (
	cmdrYaw        = 2.6179939 // 0x5AC6A0(0x40278D36) on the actor, rad
	cmdrBoneDX     = 155.0
	cmdrBoneDZ     = -50.0
	cmdrBonePitch  = 0.3 // rad
	cmdrBoneDist   = 207.5
	cmdrNoBoneX    = 65.0
	cmdrNoBoneY    = -225.0
	cmdrNoBoneZ    = 228.0
	cmdrNoBoneDist = 300.0
	cmdrCamBoneTag = 1 // 0x5BA160(1): bone tag 1
)

// cmdrPreview is actor +0x159 and its hand items +0x161 / +0x165.
type cmdrPreview struct {
	rec     int32
	ua      *unitAssets
	anim    *animation.Animator
	weapons []unitWeapon
	pose    rendering.Pose
	palette [][16]float32
}

// cmdrPreviewOf is 0x729200 / 0x729590 for the unit rec: the type's model
// variant +0x3C5 (type +0x84 / +0x90 [variant]), playing the F_IDLE of its
// standing idle row looped on the menu clock (0x5ABE30(.., "F_IDLE", .., 1,
// 1, 500.0), the siege page's row choice), turned by cmdrYaw; with an
// equipment object of weapon kind 1 (0x4974F0) the items of hand slots 0
// and 1 (ITEM\<ModelName>, 0x5AF3D0) on their attach bones. The camera is
// fitted on bone 1 at the clip's first pose.
func (h *hudRuntime) cmdrPreviewOf(sc *missionScript, rec int32) *cmdrPreview {
	if h.e == nil || h.e.preview == nil || sc == nil || sc.ents == nil || sc.utypes == nil {
		return nil
	}
	mp := h.e.preview.mission
	u, ok := sc.ents.Units.Get(rec)
	if mp == nil || mp.unitLevelAssets == nil || !ok {
		return nil
	}
	ut, ok := sc.utypes.ByID(unitTypeID(u))
	if !ok {
		return nil
	}
	ua := mp.unitLevelAssets(ut.Def.Code, int(rdI32(u.Raw[:], unitOffModelVariant)))
	if ua.err != nil || ua.char == nil || ua.mesh == nil {
		return nil
	}
	p := &cmdrPreview{rec: rec, ua: ua, anim: animation.NewAnimator(ua.char.Rig)}
	if lib, clip, ok := idleClip(ua); ok {
		p.anim.Play(lib, clip, animation.PlayOptions{Loop: true, BlendMs: 500})
	}
	if eq := u.Equipment; eq != nil && weaponKind(eq) == 1 && sc.items != nil && h.e.preview.stage != nil {
		cache := h.e.weaponsFor(h.e.preview.stage)
		for slot := eqSlot0; slot <= eqSlot1; slot++ {
			it, ok := sc.items.ByID(slotType(eq, slot))
			if !ok {
				continue
			}
			if bone, name, ok := attachedModel(it); ok {
				if wm := cache.load(name); wm != nil {
					p.weapons = append(p.weapons, unitWeapon{mesh: wm, bone: bone, slotB: slot == eqSlot1})
				}
			}
		}
	}
	p.pose = cmdrCamera(p.anim.Pose(), cmdrHeadBone(ua.char.Rig))
	return p
}

// cmdrHeadBone is 0x5BA160(1) on the rig: the index of the first bone named
// like tag 1 (case-insensitive, the registry comparator 0x7C07B0), -1 when
// none. Every shipped unit\*.AM3 without a "bip01 head" bone is a siege
// engine or prop skeleton (Trebuchet, Cannon, Bombard, Batterram, ...);
// the original would read node -999 for them, the port takes the
// fixed pose [PORT].
func cmdrHeadBone(rig *animation.Rig) int {
	name, _ := animation.AttachBoneNameByID(cmdrCamBoneTag)
	if rig == nil || rig.Skeleton == nil {
		return -1
	}
	if i, ok := rig.Skeleton.BoneIndex(name); ok {
		return i
	}
	return -1
}

// cmdrCamera is the camera pose of 0x729200 for the actor's bone pose and
// the 0x5BA160(1) bone index head.
func cmdrCamera(pose []animation.Affine, head int) rendering.Pose {
	if head <= 0 || head >= len(pose) {
		return rendering.Pose{PivotX: cmdrNoBoneX, PivotY: cmdrNoBoneY, PivotZ: cmdrNoBoneZ, Distance: cmdrNoBoneDist}
	}
	b := pose[head].Apply([3]float32{})
	w := mgl32.HomogRotate3DZ(cmdrYaw).Mul4x1(mgl32.Vec4{b[0], b[1], b[2], 1})
	return rendering.Pose{PivotX: w[0] + cmdrBoneDX, PivotY: w[1], PivotZ: w[2] + cmdrBoneDZ,
		VDirDeg: mgl32.RadToDeg(cmdrBonePitch), Distance: cmdrBoneDist}
}

// cmdrSync follows the selection +0x14F after an input of 0x7277A0: none
// drops the actor, a new row rebuilds it (a click on the selected row keeps
// it).
func (h *hudRuntime) cmdrSync(sc *missionScript, prevSel int) {
	n := &h.sc.nav
	if n.cmdrs == nil || n.cmdrs.Sel < 0 {
		n.cmdrView = nil
		return
	}
	if n.cmdrs.Sel == prevSel && n.cmdrView != nil {
		return
	}
	n.cmdrView = nil
	if rec, ok := n.cmdrs.SelectedRecno(); ok {
		n.cmdrView = h.cmdrPreviewOf(sc, rec)
	}
}

// cmdrAdvance runs the preview clip on the real clock while page 4 shows.
func (h *hudRuntime) cmdrAdvance(realDtMs int64) {
	n := &h.sc.nav
	if h.pages.Current != ui.PageBrief || n.page != 4 || n.cmdrView == nil {
		return
	}
	n.cmdrView.anim.Advance(int(realDtMs))
}

// subView is camera +0x155's frame: the actor at the origin turned by
// cmdrYaw with its hand items, lit by the ambient light only.
func (p *cmdrPreview) subView() rendering.SubView {
	model := mgl32.HomogRotate3DZ(cmdrYaw)
	pose := p.anim.Pose()
	p.palette = animation.Palette(pose, p.palette)
	v := rendering.SubView{
		X1: cmdrViewX1, Y1: cmdrViewY1, X2: cmdrViewX2, Y2: cmdrViewY2,
		Pose: p.pose, Near: cmdrViewNear, Far: cmdrViewFar,
		Light: rendering.ActiveLightState{
			AmbientColor: [3]float32{siegeAmbient, siegeAmbient, siegeAmbient},
			FogStart:     cmdrViewFar, FogEnd: cmdrViewFar,
		},
		Planes: p.ua.mesh.Planes("actor", model, p.palette),
	}
	for _, w := range p.weapons {
		if m, ok := animation.Attachment(p.ua.char.Rig, pose, w.bone); ok {
			v.Planes = w.mesh.appendPlanes(v.Planes, "weapon", model.Mul4(mgl32.Mat4(m.Mat4())))
		}
	}
	return v
}

// commanderTierMin is the rank gate of 0x728A90 (cmp +0x104, 4; jl): GENERAL
// and KING.
const commanderTierMin = 4

// scenarioGeneralsRebuild is the list part of 0x728A90: 0x4CDDC0 empties the
// scenario general list (+0x235, count +0x275) and every valid unit from the
// highest recno down with rank +0x104 >= 4 is appended by 0x4CDD40 (at most
// 31). It replaces whatever add_scenario_general put there.
func scenarioGeneralsRebuild(sc *missionScript) {
	m := &sc.State().Misc
	for i := 0; i < m.GeneralCount && i < len(m.Generals); i++ {
		m.Generals[i] = 0
	}
	m.GeneralCount = 0
	var recs []int32
	sc.ents.Units.ForEachLive(func(rec int32, u *entities.Unit) {
		if rdI32(u.Raw[:], entities.UnitOffTier) >= commanderTierMin {
			recs = append(recs, rec)
		}
	})
	for i := len(recs) - 1; i >= 0; i-- {
		if id := int(int16(recs[i])); id > 0 && m.GeneralCount < len(m.Generals) {
			m.Generals[m.GeneralCount] = id
			m.GeneralCount++
		}
	}
}

// commanders is the open 0x728A90 and the unit data 0x728390 / 0x725870
// read: the general list is rebuilt, then every entry that is valid, has
// +0x30 == 0 and belongs to FRENCH, ENGLISH or MERCEN becomes a row source,
// in list order, with its name +0x3D and the members of its team +0x33
// (count +2, recnos from +3) that are valid and not the commander itself.
// The menu pauses the mission, so the snapshot stays what the original reads
// each frame.
func (h *hudRuntime) commanders(sc *missionScript) []ui.Commander {
	if sc == nil || sc.unitsHost == nil || sc.ents == nil {
		return nil
	}
	scenarioGeneralsRebuild(sc)
	sides := map[int]ui.CmdrSide{ // 0x4B91A0 / 0x4B67E0 on the three names
		sc.NationID("FRENCH"):  ui.CmdrFrench,
		sc.NationID("ENGLISH"): ui.CmdrEnglish,
		sc.NationID("MERCEN"):  ui.CmdrMercen,
	}
	var heroNation int16
	hero := false
	if h.ps != nil {
		if hu, ok := sc.ents.Units.Get(h.ps.recno); ok {
			heroNation, hero = hu.NationID, true
		}
	}
	m := &sc.State().Misc
	var out []ui.Commander
	for i := 0; i < m.GeneralCount && i < len(m.Generals); i++ {
		rec := m.Generals[i]
		u, ok := sc.ents.Units.Get(int32(rec))
		if !ok || u.Raw[unitOffStripGate] != 0 {
			continue
		}
		side, ok := sides[int(u.NationID)]
		if !ok {
			continue
		}
		c := ui.Commander{
			Recno: int32(rec),
			Name:  cString(u.Raw[unitOffLongName : unitOffLongName+0x40]),
			Side:  side,
			// 0x5094D0(commander, main character): the main character
			// exists, has a nation and 0x4B6860 holds.
			Hostile: hero && heroNation != 0 && sc.Hostile(int(u.NationID), int(heroNation)),
		}
		if u.Sub33 != nil {
			c.HasTeam = true
			c.TeamCount = int(int8(u.Sub33[teamOffCount]))
			for _, mr := range teamList(u.Sub33[:]) {
				mu, ok := sc.ents.Units.Get(int32(mr))
				if !ok || mr == rec {
					continue
				}
				t := ui.CmdrTroop{HP: int(mu.HP), MaxHP: int(mu.BaseMaxHP), Level: entities.UnitLevel(mu)}
				if sc.utypes != nil {
					if ut, ok := sc.utypes.ByID(unitTypeID(mu)); ok {
						t.Type = ut.Def.Code
					}
				}
				c.Troops = append(c.Troops, t)
			}
		}
		out = append(out, c)
	}
	return out
}
