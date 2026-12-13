package engine

import (
	"joanofarc/internal/rendering"
)

// Unit ghosts: the translucent actor mode 0x5AE590 on units (i30c Gap 3,
// i39 2.6, i49 1). Its nine call sites are the camera collision (0x424010,
// 0x4258F0: CanTransparent props, camera_collide.go), the RTS camera frustum
// pass 0x452D20 (CanTransparent props in camera mode 4), the item preview
// actor 0x681070, the UI model preview 0x6BA4B0, and the two unit sites
// below; nothing in the image draws a unit translucent behind geometry, near
// the camera, for stealth or for selection, and the corpse fade is the
// separate dead-unit alpha (combat_kill.go).
//
//   - 0x48B460, action 0x4E (H_DROP, the rider knocked off): the mount
//     (rider +0x1E2, when it exists) is unhooked from the rider (0x482930(0):
//     mount +0x1E6 = 0, +0x102 = 1), its body collision is switched off
//     (actor +0xB8 = 0), its actor goes translucent (0x5AE590(1): every
//     material in the transparent pass with the soft alpha reference,
//     attachments alpha 0x60) with the body colour alpha 0xAA (0x5E95B0),
//     and mount +0x1ED = game clock + 3000, +0x1EC = 1.
//   - 0x5174E0, the per-unit tick, for body shape 2 (HORSE) with +0x1EC set
//     and +0x1ED < game clock: collision back on, then 0x693170 (ground under
//     the actor and no other body overlapping it, clearGround): blocked keeps
//     the ghost (alpha 0xAA again, collision off), free ends it (0x5AE590(0),
//     +0x1EC = +0x1ED = 0).
//
// 0x5AE590(0) restores RS and pass key only: the soft alpha reference stays
// on the actor's materials for the rest of its life, as here.
//
// The mount's rider link +0x1E6 is cleared and +0x102 set (0x482930(0),
// 0x48B460 l.73-83), so the ghosted horse is free for the mount search; the
// rider keeps its +0x1E2 (hDrop). The ghosted horse does not block clearGround
// (collision kind 0). [PORT] Unit bodies do not otherwise block each other
// in the port; the original overlaps them by collision kind (0x6A31D0: 1
// sphere, 2 box, 3 cylinder, i51 r42) at the 0x693170 probes, the pair tests
// of which are not read (i57 PORT r20).

const (
	ghostMs        = 3000 // 0x48B460: +0x1ED = clock + 3000
	ghostBodyAlpha = 0xAA // 0x48B460 / 0x5174E0 body colour alpha
	horseShape     = 2    // type +0x118 tested by 0x5174E0
)

// ghostMount is the 0x4E branch of 0x48B460 for rider v.
func (cb *combatSim) ghostMount(v *cunit) {
	r := cb.record(v)
	if r == nil {
		return
	}
	m := cb.units[int(rdI16(r.Raw[:], unitOffMount))]
	if m == nil || m == v {
		return
	}
	m.ghost, m.ghosted = true, true
	m.ghostAt = cb.clock + ghostMs
	if mr := cb.record(m); mr != nil && rdI16(mr.Raw[:], unitOffRider) != 0 { // 0x482930(0)
		putU16(mr.Raw[:], unitOffRider, 0)
		putU16(mr.Raw[:], unitOffAIFlag, 1)
	}
}

// stepGhost is the 0x5174E0 check for u: the ghost of a body shape 2 unit
// ends once its timer has run out and its place is free.
func (cb *combatSim) stepGhost(u *cunit) {
	if !u.ghost || specialKind(u.special) != horseShape || u.ghostAt >= cb.clock {
		return
	}
	if cb.ghostClear(u) {
		u.ghost, u.ghostAt = false, 0
	}
}

// ghostClear is clearGround for a ghosted mount, leaving out the units whose
// mount (+0x1E2) is u. [PORT] The original unhooks the rider (0x482930(0), H_DROP
// 0x48B460) [C i51], so
// only other bodies can block; the port keeps the link, and a rider still on
// the horse's spot would otherwise keep it translucent for ever.
func (cb *combatSim) ghostClear(u *cunit) bool {
	p := cb.pos(u)
	for _, o := range cb.units {
		if o == u || o.ghost || !cb.alive(o) { // clearGround: kind-0 (ghosted) bodies never block; a dead body has kind 0 (0x7C6240 l.509) [S i55]
			continue
		}
		if r := cb.record(o); r != nil && int(rdI16(r.Raw[:], unitOffMount)) == u.rec {
			continue
		}
		q := cb.pos(o)
		dx, dy := p[0]-q[0], p[1]-q[1]
		if r := u.radius + o.radius; dx*dx+dy*dy < r*r {
			return false
		}
	}
	return true
}

// ghostState reports the draw state of unit rec: on while translucent,
// ghosted once it has ever been (the sticky soft alpha reference).
func (cb *combatSim) ghostState(rec int) (on, ghosted bool) {
	if u := cb.units[rec]; u != nil {
		return u.ghost, u.ghosted
	}
	return false, false
}

// applyGhost rewrites the planes of one unit (body planes first, weapon
// planes from weapons on) for the translucent mode: body alpha 0xAA,
// attachments 0x60, transparent pass, soft alpha reference. Off but ghosted
// before, only the soft alpha reference stays.
func applyGhost(planes []rendering.RenderPlane, weapons int, on bool) {
	soft := rendering.AlphaRef(rendering.FlagSoftAlpha)
	for i := range planes {
		p := &planes[i]
		p.AlphaRef = soft
		if !on {
			continue
		}
		a := float32(ghostBodyAlpha) / 255
		if i >= weapons {
			a = float32(rendering.TranslucentAlpha) / 255
		}
		d := p.Diffuse
		if d == ([4]float32{}) {
			d = [4]float32{1, 1, 1, 1}
		}
		d[3] *= a
		p.Diffuse, p.Transparent = d, true
	}
}
