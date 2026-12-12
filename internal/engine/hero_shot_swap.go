package engine

import (
	"strings"

	"joanofarc/internal/animation"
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
//     (0x431480), slot A is cleared and the hand item deleted (0x49F370).
//
// The port draws that hand arrow: the ammo item's attach bone and model.
// [H] the model is the item's last ModelName (ARROW: arrow01_hold.smo); the
// selection by the item's vtable +0x18(1) was not read. [H] Crossbows
// (SHTLOAD2, 0x50A9E0) show no hand bolt. [H] The port's AI SHOOT order
// plays SHTOUT without SHTLOAD / SHTIDLE, so an AI arrow shows from the
// SHTOUT start until its release.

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
	case "SHTIDLE", "SHTIDLEH":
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

// handArrow returns the hand model and bone of cu's ammo item, nil when the
// unit has no ammo item or no model loader.
func (ps *playSession) handArrow(cu *cunit) (*weaponModel, string) {
	if ps.ai == nil || ps.ai.handModel == nil {
		return nil, ""
	}
	it, ok := ps.cb.slotItem(ps.cb.equipment(cu), eqAmmo)
	if !ok || it.count <= 0 {
		return nil, ""
	}
	bone, name, ok := attachedModel(it.def)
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
			h.hand, h.handBone = ps.handArrow(cu)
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
		if m, bone := ps.handArrow(cu); m != nil {
			a.hand = &unitWeapon{mesh: m, bone: bone}
		}
	}
}

// shotMoves are the shot actions of the swap, in lookup order.
var shotMoves = [...]string{"SHTLOAD", "SHTIDLE", "SHTIDLEH", "SHTOUT", "SHTOUTH"}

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
