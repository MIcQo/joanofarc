package engine

import (
	"math"

	gscript "joanofarc/internal/gameplay/script"
)

// Hero interact searches (docs/ghidra/i36 sections 3.1 and 3.3, i34 section
// 3.5): the talk / hire / free-prisoner unit scans of 0x46C1F0 / 0x46FA80 /
// 0x471C80, the talk acceptance 0x505820 and the item / ladder / gate search
// 0x4D6320. The INTERACT key flow that calls them is interact_play.go.

// Search radii of the three unit scans and the acceptance distance [C].
const (
	interactTalkR     = 100 // 0x43BD40 -> 0x46C1F0(100)
	interactHireR     = 200 // 0x43BE40 -> 0x46FA80(200)
	interactPrisonerR = 100 // 0x43BEF0 -> 0x471C80(100)
	interactHireDZ    = 100 // fabs(dz) <= 100.0 (0x9D03C0)
	acceptTalkDist2   = 10000.0
	freedVisionR      = 2000 // sight +0x3C1 of a freed prisoner (VISION_R)
	interactTalkMask  = 0x200
	ladderReach       = 90 // 0x4D6320 ladder end distance
)

// interactUnit is one candidate of the hero's world-cell unit list.
type interactUnit struct {
	Recno    int
	Pos      [3]float32
	Hidden   bool   // 0x42D0E0
	Talk     int16  // +0x2E9 [S: talkable]
	Hire     int16  // +0x2EB [S: hireable]
	TypeMask uint32 // unit type record +0x11C
	Hostile  bool   // 0x5094D0 toward the hero
	Prisoner bool   // 0x432B90 != 0 [S: prisoner state]
}

// interactHero is the searching unit.
type interactHero struct {
	Recno      int
	Pos        [3]float32
	HeadingDeg float32
	Controlled int // DAT_00A5B9E8, also skipped
	Nation     int // hero +2 (the item search's nation pass)
}

// relAngleTo is 0x505960: the hero heading minus the bearing to p, wrapped to
// +-180 degrees (the tests below are symmetric, so the sign does not matter).
func (h interactHero) relAngleTo(p [3]float32) float64 {
	return gscript.RelAngleDeg(float64(h.HeadingDeg)*math.Pi/180,
		float64(h.Pos[0]), float64(h.Pos[1]), float64(p[0]), float64(p[1]))
}

func dist3(a, b [3]float32) float64 {
	dx, dy, dz := float64(a[0]-b[0]), float64(a[1]-b[1]), float64(a[2]-b[2])
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// nearestInFront is the shared scan of 0x46C1F0 / 0x46FA80 / 0x471C80: walk
// the cell list in order, skip the hero, the controlled hero and hidden
// units, keep the nearest unit with d <= best (best starts at the integer
// radius, so the radius is inclusive and a later equal distance replaces an
// earlier one), pred true and the relative angle within [-90, 90]. Returns
// the recno or 0. cands is the hero's world-cell list (0x46C1F0: +0x339,
// next +0x33D, one cell); callers without a cell grid pass the units in
// recno order [H: the cell order].
func nearestInFront(h interactHero, cands []interactUnit, radius int, pred func(*interactUnit) bool) int {
	best, found := float64(radius), 0
	for i := range cands {
		c := &cands[i]
		if c.Recno == h.Recno || c.Recno == h.Controlled || c.Hidden {
			continue
		}
		d := dist3(c.Pos, h.Pos)
		if d > best || !pred(c) {
			continue
		}
		if a := h.relAngleTo(c.Pos); a < -90 || a > 90 {
			continue
		}
		best, found = d, c.Recno
	}
	return found
}

// talkTarget is 0x46C1F0(100): talk flag set and type mask bit 0x200.
func talkTarget(h interactHero, cands []interactUnit) int {
	return nearestInFront(h, cands, interactTalkR, func(c *interactUnit) bool {
		return c.Talk != 0 && c.TypeMask&interactTalkMask != 0
	})
}

// hireTarget is 0x46FA80(200): 0x5094D0 true, hire flag == 1 and |dz| <= 100
// (no type-mask test). [S] the hidden arguments of 0x5094D0 here; the field is
// passed as Hostile like the prisoner scan.
func hireTarget(h interactHero, cands []interactUnit) int {
	return nearestInFront(h, cands, interactHireR, func(c *interactUnit) bool {
		return c.Hostile && c.Hire == 1 && math.Abs(float64(c.Pos[2]-h.Pos[2])) <= interactHireDZ
	})
}

// prisonerTarget is 0x471C80(100): not hostile to the hero, prisoner state
// set, talk flag clear. On success the caller 0x43BEF0 restores the stored
// weapons (0x5199B0), cancels the order (0x528300), sets sight +0x3C1 to
// freedVisionR and increments the freed counter DAT_00A591C8.
func prisonerTarget(h interactHero, cands []interactUnit) int {
	return nearestInFront(h, cands, interactPrisonerR, func(c *interactUnit) bool {
		return !c.Hostile && c.Prisoner && c.Talk == 0
	})
}

// acceptTalk is 0x505820, run on the receiver for event 0x200 sub-kind 1:
// the source flag +0x2ED set, the source is the controlled hero, the squared
// 3-D distance <= 10000 and the relative angle within [-90, 90]. On accept the
// dispatcher 0x75D540 stores the receiver in source +0x2E3. [S] which unit's
// heading the angle uses (hidden ECX); the source (hero) facing the receiver
// is assumed.
func acceptTalk(src interactHero, srcFlag2ED bool, dst [3]float32) bool {
	if !srcFlag2ED || src.Recno != src.Controlled {
		return false
	}
	d := dist3(src.Pos, dst)
	if d*d > acceptTalkDist2 {
		return false
	}
	a := src.relAngleTo(dst)
	return a >= -90 && a <= 90
}

// interactItem is one candidate item of 0x4D6320.
type interactItem struct {
	Recno    int // item +4, the returned id
	Pos      [3]float32
	Kind7E   int     // item +0x7E (0x200 = interactable)
	Class    int     // +0x4E: 1 gate, 0xB ladder
	Nation   int     // +8
	HP       int     // +0xC6 (gate)
	TypeKind int     // item type +0x1C (gate type 5 excluded)
	State    int     // +0xD1 (gate state)
	Type66   int     // item type +0x66 (non-zero: state must be < 1)
	Busy     bool    // ladder: 0x42D690() != 0
	TopZ     float32 // item type +0x26, the ladder height
	// Axis is (1,0,0) rotated by the ladder angles (L); Yaw is the item
	// heading used by 0x41AF80 for the gate side test (degrees).
	Axis   [3]float32
	YawDeg float32
}

// interactItemTarget is 0x4D6320(radius): items from the highest index down,
// best = radius; items is the item array in recno order. heroFwd is
// RotZ(hero+0x1A) applied to the forward axis. Ladders (class 0xB) return at
// once from either end and never enter the nearest-item pass. Returns the
// item recno or 0.
func interactItemTarget(h interactHero, heroFwd [3]float32, items []interactItem, radius int) int {
	best, found := float64(radius), 0
	for i := len(items) - 1; i >= 0; i-- {
		it := &items[i]
		if it.Kind7E != 0x200 && it.Class != 0xB {
			continue
		}
		if it.Nation != 0 && it.Nation != h.Nation {
			switch it.Class {
			case 1:
				// A foreign gate passes only from behind (0x41AF80 yaw from
				// the gate heading to the hero outside +-90), still standing,
				// and not of type kind 5.
				a := gscript.RelAngleDeg(float64(it.YawDeg)*math.Pi/180,
					float64(it.Pos[0]), float64(it.Pos[1]), float64(h.Pos[0]), float64(h.Pos[1]))
				if !(a <= -90 || a >= 90) || it.HP <= 0 || it.TypeKind == 5 {
					continue
				}
			case 0xB:
			default:
				continue
			}
		}
		switch it.Class {
		case 1:
			if it.State >= 2 || (it.Type66 != 0 && it.State >= 1) {
				continue
			}
		case 0xB:
			if it.Busy {
				continue
			}
			// Bottom end: near, hero on the axis side, facing into it.
			rel := sub3(h.Pos, it.Pos)
			if dist3(it.Pos, h.Pos) <= ladderReach && dot3(it.Axis, rel) >= 0 && dot3(it.Axis, heroFwd) <= 0 {
				return it.Recno
			}
			top := it.Pos
			top[2] += it.TopZ
			rel = sub3(h.Pos, top)
			if dist3(top, h.Pos) <= ladderReach && dot3(it.Axis, rel) <= 0 && dot3(it.Axis, heroFwd) > 0 {
				return it.Recno
			}
			continue
		}
		d := dist3(it.Pos, h.Pos)
		// [S] dz is the z difference behind a hidden ftol argument.
		dz := int(it.Pos[2] - h.Pos[2])
		if dz < 0 {
			dz = -dz
		}
		if d <= best && dz <= radius/3 {
			best, found = d, it.Recno
		}
	}
	return found
}

func sub3(a, b [3]float32) [3]float32 { return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func dot3(a, b [3]float32) float64 {
	return float64(a[0])*float64(b[0]) + float64(a[1])*float64(b[1]) + float64(a[2])*float64(b[2])
}
