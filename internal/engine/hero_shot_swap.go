package engine

import (
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/resources"
)

// Shot swap: the arrow in the hand while a unit shoots, from the per-frame
// action state machine 0x7C7AB0 (i48 6). The bow sits in slot B (+0x1BF);
// slot A (+0x1BD) takes an arrow item for the shot:
//   - case 0x30 SHTLOAD: when no arrow of the ammo type is in slot A, the old
//     slot A item is dropped (0x50A480(0,0,0,0)) and a new item of the ammo
//     type (0x497580 = the ammo slot) is made (0x49EA90) and attached to the
//     hand (0x50A480(item, ammo type +10)). The controlled hero does it when
//     the draw clip has ended (remaining <= 0), any other unit once at most
//     850 ms of SHTLOAD remain (_DAT_009D7488) and slot A is empty;
//   - cases 0x36 / 0x39 (SHTIDLE / SHTIDLEH): the arrow stays;
//   - cases 0x33 / 0x38 (SHTOUT / SHTOUTH): once the remaining clip time is
//     at most the release time (releaseLeftMs) the arrow is launched
//     (0x431480), slot A is cleared and the hand item deleted (0x49F370);
//   - crossbows: at the end of SHTLOAD a non-hero unit whose slot B type
//     is 0xC (crossbow) sets the hand item to level 3 (vtable +0x18 =
//     0x4F1760) and moves it to bone tag 3 (0x50A9E0(item, 1)), then plays
//     SHTLOAD2 (0x32); the bolt stays there through SHTIDLE and SHTOUT until
//     the release. The controlled hero returns before that check, so the
//     hero's crossbow bolt stays in the right hand at level 1.
//
// The item's level picks its model (0x4F1760 -> 0x4A3F20): level 0 is the
// base Model, level L the L-th ModelName line (WEAPON types, 0x4A0160 class
// 6, T+0x73+4L), an empty entry the base Model. SHTLOAD sets level 1 (ARROW:
// arrow01.smo), the crossbow load level 3 (CROSSBOW_ARROW:
// crossbow_arrow_loaded.smo). Bone tags are the fixed table 0x9F7488 (1
// "bip01 head", 2 "bip01 R Hand", 3 "bip01 L Hand", 4 "bip01 Pelvis", ...)
// matched to skeleton bones by name (0x5B9AF0 / 0x5BA160); tag 3 is the
// left hand that holds the crossbow. [H] The port's AI SHOOT order plays
// SHTOUT without SHTLOAD / SHTLOAD2 / SHTIDLE, so an AI arrow or bolt shows
// from the SHTOUT start until its release (a crossbow bolt already on the
// crossbow, as the original's state at SHTOUT).

// crossbowBoneTag3 is entry 3 of the bone tag table 0x9F7488, the bone
// 0x50A9E0(item, 1) attaches the loaded bolt to.
const crossbowBoneTag3 = "bip01 L Hand"

// Hand item levels set through vtable +0x18 in 0x7C7AB0.
const (
	shotLevelNock     = 1 // case 0x30: the arrow taken from the quiver
	shotLevelCrossbow = 3 // case 0x30 end, slot B type 0xC: the bolt on the crossbow
)

// itemLevelModel is 0x4A3F20 for a WEAPON type: level 0 or an empty level
// entry gives the base Model, level L the L-th ModelName.
func itemLevelModel(it resources.ItemDef, level int) string {
	if level >= 1 && level <= len(it.ModelNames) {
		if m := strings.TrimSpace(it.ModelNames[level-1]); m != "" && !strings.EqualFold(m, "none") {
			return m
		}
	}
	return strings.TrimSpace(it.Raw["model"])
}

// shotHandModel returns the model and bone of an ammo item in the hand: the
// nock (level 1 on the item's attach bone) or the crossbow load (level 3 on
// bone tag 3). ok is false for an item without an attach bone or model.
func shotHandModel(it resources.ItemDef, loaded bool) (model, bone string, ok bool) {
	bone = strings.TrimSpace(it.AttachBoneName)
	if bone == "" || strings.EqualFold(bone, "none") {
		return "", "", false
	}
	level := shotLevelNock
	if loaded {
		level, bone = shotLevelCrossbow, crossbowBoneTag3
	}
	model = itemLevelModel(it, level)
	if model == "" || strings.EqualFold(model, "none") {
		return "", "", false
	}
	return model, bone, true
}

// crossbowLoaded reports whether a non-hero crossbow unit holds its bolt on
// the crossbow (level 3, tag 3) during the shot action move: from the end of
// SHTLOAD (SHTLOAD2, SHTIDLE, SHTIDLEH, SHTOUT, SHTOUTH).
func crossbowLoaded(move string, crossbow bool) bool {
	return crossbow && move != "SHTLOAD"
}

// aiNockLeftMs is _DAT_009D7488 (850.0): the remaining SHTLOAD time at which
// a non-hero unit takes the arrow in hand.
const aiNockLeftMs = 850

// releaseLeftMs is local_9c of 0x7C7AB0 case 0x33/0x38: 0x28A (650) ms by
// default, 0 for BodyShape 10, 0x683 (1667) for BodyShape 4, 5 and 9, 0x514
// (1300) for a non-hero unit whose slot B is a crossbow (type 0xC).
func releaseLeftMs(bodyShape int, hero, crossbow bool) int {
	switch {
	case bodyShape == 10:
		return 0
	case bodyShape == 4 || bodyShape == 5 || bodyShape == 9:
		return 0x683
	case !hero && crossbow:
		return 0x514
	}
	return 0x28A
}

// aiArrowInHand reports whether a non-hero unit holds the shot arrow during
// the action move with leftMs of its clip remaining.
func aiArrowInHand(move string, leftMs, releaseMs int) bool {
	switch move {
	case "SHTLOAD":
		return leftMs <= aiNockLeftMs
	case "SHTLOAD2", "SHTIDLE", "SHTIDLEH":
		return true
	case "SHTOUT", "SHTOUTH":
		return leftMs > releaseMs
	}
	return false
}

// heroArrowInHand is the hero half: the arrow is taken when the draw ends
// (bowReady) and leaves with the launch of the release (bowShoot).
func heroArrowInHand(b *heroBow) bool {
	return b.phase == bowReady || b.phase == bowShoot && !b.launched
}

// handArrow returns the hand model and bone of cu's ammo item (loaded: on
// the crossbow), nil when the unit has no ammo item or no model loader.
func (ps *playSession) handArrow(cu *cunit, loaded bool) (*weaponModel, string) {
	if ps.ai == nil || ps.ai.handModel == nil {
		return nil, ""
	}
	it, ok := ps.cb.slotItem(ps.cb.equipment(cu), eqAmmo)
	if !ok || it.count <= 0 {
		return nil, ""
	}
	name, bone, ok := shotHandModel(it.def, loaded)
	if !ok {
		return nil, ""
	}
	return ps.ai.handModel(name), bone
}

// updateHandArrows sets the drawn hand arrow of the hero and of every AI
// actor for this frame (shot swap above). It reads clip state only and draws
// no random numbers.
func (ps *playSession) updateHandArrows() {
	if ps.cb == nil {
		return
	}
	if h := ps.hero; h != nil {
		h.hand, h.handBone = nil, ""
		if cu := ps.cb.get(int(ps.recno)); cu != nil && heroArrowInHand(&ps.bow) {
			h.hand, h.handBone = ps.handArrow(cu, false) // the hero never loads the crossbow
		}
	}
	if ps.mp == nil || ps.ai == nil {
		return
	}
	for _, a := range ps.mp.actors {
		a.hand = nil
		cu := ps.cb.get(int(a.recno))
		if cu == nil || !ps.cb.alive(cu) || a.anim == nil {
			continue
		}
		move, left, ok := ps.ai.shotClips.shotClipState(a)
		if !ok {
			continue
		}
		xbow := false
		if bow, ok := ps.cb.slotItem(ps.cb.equipment(cu), eqBow); ok {
			xbow = strings.Contains(strings.ToUpper(bow.def.ItemType), "CROSSBOW") // item type 0xC
		}
		if !aiArrowInHand(move, left, releaseLeftMs(specialKind(cu.special), false, xbow)) {
			continue
		}
		if m, bone := ps.handArrow(cu, crossbowLoaded(move, xbow)); m != nil {
			a.hand = &unitWeapon{mesh: m, bone: bone}
		}
	}
	if d := ps.devHand; d != nil { // JOA_HAND (particles_dev.go)
		if a := ps.mp.actorByRecno(d.rec); a != nil {
			a.hand = &d.w
		}
	}
}

// shotMoves are the shot actions of the swap, in lookup order.
var shotMoves = [...]string{"SHTLOAD", "SHTLOAD2", "SHTIDLE", "SHTIDLEH", "SHTOUT", "SHTOUTH"}

// shotClipIndex maps a clip name of an action set to its shot action. It is
// built once per action set (at mission load for the placed actors, see
// newAIRuntime), so the per-tick lookup is one map read instead of five
// action-set scans.
type shotClipIndex map[*animation.ActionSet]map[string]string

// of returns the clip-name index of a's action set, building it on first use
// (an actor added after load); nil without an action set.
func (x shotClipIndex) of(a *missionActor) map[string]string {
	if a.char == nil || a.char.Actions == nil {
		return nil
	}
	if m, ok := x[a.char.Actions]; ok {
		return m
	}
	m := map[string]string{}
	for _, mv := range shotMoves {
		if v := clipFor(a, animation.ActionKey{Movement: mv}); v != nil {
			if _, dup := m[v.Clip.Name]; !dup {
				m[v.Clip.Name] = mv
			}
		}
	}
	x[a.char.Actions] = m
	return m
}

// shotClipState names the shot action an actor is playing and the clip time
// left in ms (false for any other clip).
func (x shotClipIndex) shotClipState(a *missionActor) (string, int, bool) {
	_, c, playing := a.anim.Clip()
	if !playing {
		return "", 0, false
	}
	m, ok := x.of(a)[c.Name]
	if !ok {
		return "", 0, false
	}
	return m, int(c.DurationMs() - a.anim.LocalMs()), true
}
