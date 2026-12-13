package ai

import "math"

// Formation geometry of the leader's team object (i16 Q3.2, 0x4FA0F0). Pure
// functions; the engine owns the state (anchor, slots) and feeds positions.

// Formation constants.
const (
	// FormationSpacing is local_40: slot spacing in both directions.
	FormationSpacing = 100
	// LDFmDT is LD_FM_DT squared (160000 = 400^2): the leader must move this
	// far from the anchor before the formation re-anchors.
	LDFmDT = 160000
	// FormationMax is the team size cap (join refuses at 0x14).
	FormationMax = 20
	// byteAngleScale is 256 / 2pi (0x9D8640 = 40.7437).
	byteAngleScale = 40.7437
)

// ByteAngle is 0x576240: trunc(rad * 40.7437) kept as a byte (negative angles
// wrap through the int conversion).
func ByteAngle(rad float64) uint8 { return uint8(int32(math.Trunc(rad * byteAngleScale))) }

// LutCos / LutSin are the 256-step table cos/sin (0x576AC0 / 0x5768D0) [H: the
// table is the exact cos/sin of i*2pi/256 in float32].
func LutCos(a uint8) float32 { return float32(math.Cos(float64(a) * 2 * math.Pi / 256)) }
func LutSin(a uint8) float32 { return float32(math.Sin(float64(a) * 2 * math.Pi / 256)) }

// FormationCols is the column count of the grid (0x4FA0F0 local_3c).
func FormationCols(n int) int {
	switch {
	case n < 2:
		return 1
	case n < 5:
		return 2
	case n < 10:
		return 3
	case n < 17:
		return 4
	}
	return 5
}

// formationBucket is 0,100..400 by team size (<2, <5, <10, <17, <26): the
// radius term of the "point behind" and follow-radius helpers.
func formationBucket(n int) int {
	switch {
	case n < 2:
		return 0
	case n < 5:
		return 100
	case n < 10:
		return 200
	case n < 17:
		return 300
	}
	return 400
}

// BehindBack is 0x44A950 / 0x451DC0: the signed distance of the point behind
// the anchor, -100 - bucket/2.
func BehindBack(n int) float32 { return float32(-100 - formationBucket(n)/2) }

// BehindPoint is the point behind an anchor with heading h (radians).
func BehindPoint(x, y float32, h float64, n int) (float32, float32) {
	a := ByteAngle(h)
	b := BehindBack(n)
	return LutCos(a)*b + x, LutSin(a)*b + y
}

// FormationSlot is one slot of the grid: the world offset from the anchor and
// the raw (forward, lateral) pair kept on the member for stickiness.
type FormationSlot struct {
	OffX, OffY float32
	Fwd, Lat   float32
}

// FormationSlots lays n slots on the grid behind an anchor with heading
// (radians): row = i/cols behind the anchor, column = i%cols across. Returns
// the slots and the grid depth (cols-1)*100.
func FormationSlots(n int, heading float64) ([]FormationSlot, float32) {
	cols := FormationCols(n)
	depth := float32((cols - 1) * FormationSpacing)
	a := ByteAngle(heading)
	c, s := LutCos(a), LutSin(a)
	out := make([]FormationSlot, n)
	for i := range out {
		fwd := float32(-FormationSpacing - (i/cols)*FormationSpacing)
		lat := depth/2 - float32((i%cols)*FormationSpacing)
		out[i] = FormationSlot{
			OffX: c*fwd - s*lat, OffY: s*fwd + c*lat,
			Fwd: fwd, Lat: lat,
		}
	}
	return out, depth
}

// SlotBucket classifies a unit class into the slot buckets of 0x4FA0F0:
// 0 = infantry (classes 1, 4), 1 = classes 2, 3, 2 = classes 5, 6, 8; -1 = no
// slot (classes 0, 7 and the rest).
func SlotBucket(class int) int {
	switch class {
	case 1, 4:
		return 0
	case 2, 3:
		return 1
	case 5, 6, 8:
		return 2
	}
	return -1
}

// SlotMember is one team member offered to the matcher.
type SlotMember struct {
	Rec   int
	Class int
	Alive bool
	X, Y  float32
	// Fwd, Lat are the raw offsets of the slot the member already holds
	// (+0x422 / +0x426); HasSlot says they are meaningful.
	Fwd, Lat float32
	HasSlot  bool
}

// SlotAssignment is the member chosen for slot k.
type SlotAssignment struct {
	Slot int
	Rec  int
}

// MatchSlots is the greedy matching of 0x4FA0F0 / 0x45DE50: the first nA slots
// go to bucket 0 members, the next nB to bucket 1, the last nC to bucket 2
// (counts are over all members, dead or alive). For every slot, among the
// unvisited living members of that bucket the nearest candidate position to
// the slot's world position wins (ties go to the later member); a member that
// already holds this slot (same raw offsets) is preferred while its distance is
// below the best plus 10. Candidate = the member position, shifted by delta
// when it lies within LDFmDT of oldAnchor.
func MatchSlots(members []SlotMember, slots []FormationSlot, anchor, oldAnchor, delta [2]float32) []SlotAssignment {
	var counts [3]int
	for _, m := range members {
		if b := SlotBucket(m.Class); b >= 0 {
			counts[b]++
		}
	}
	visited := make([]bool, len(members))
	var out []SlotAssignment
	k := 0
	for b := 0; b < 3; b++ {
		for n := 0; n < counts[b] && k < len(slots); n, k = n+1, k+1 {
			sl := slots[k]
			wx, wy := anchor[0]+sl.OffX, anchor[1]+sl.OffY
			best, bestD := -1, float32(0)
			for i, m := range members {
				if visited[i] || !m.Alive || SlotBucket(m.Class) != b {
					continue
				}
				cx, cy := m.X, m.Y
				dx, dy := cx-oldAnchor[0], cy-oldAnchor[1]
				if dx*dx+dy*dy < LDFmDT {
					cx, cy = cx+delta[0], cy+delta[1]
				}
				d := float32(math.Hypot(float64(cx-wx), float64(cy-wy)))
				if best < 0 || d <= bestD {
					best, bestD = i, d
				}
			}
			if best < 0 {
				continue
			}
			// Stickiness: keep the member that already holds this slot.
			for i, m := range members {
				if visited[i] || !m.Alive || SlotBucket(m.Class) != b || !m.HasSlot || m.Fwd != sl.Fwd || m.Lat != sl.Lat {
					continue
				}
				cx, cy := m.X, m.Y
				dx, dy := cx-oldAnchor[0], cy-oldAnchor[1]
				if dx*dx+dy*dy < LDFmDT {
					cx, cy = cx+delta[0], cy+delta[1]
				}
				if d := float32(math.Hypot(float64(cx-wx), float64(cy-wy))); d < bestD+10 {
					best = i
				}
				break
			}
			visited[best] = true
			out = append(out, SlotAssignment{Slot: k, Rec: members[best].Rec})
		}
	}
	return out
}

// PathStatus is the return code of the path request 0x505DD0 (this = unit,
// target, speed, shareFlag, guide) [C i23 section 1]: a path-planning status,
// not bow logic.
type PathStatus uint8

const (
	// PathPending (0): nothing issued (ground probe failed, an old path is
	// kept, or share mode already on the target).
	PathPending PathStatus = 0
	// PathReady (1): a path now exists (or the unit is busy and only turned
	// toward the target).
	PathReady PathStatus = 1
	// PathNoRoute (2): the nav planner produced no path or there is no nav
	// object.
	PathNoRoute PathStatus = 2
	// PathFollowing (3): share mode on the guide's route (guide standing, or
	// the route was reached with no nodes left).
	PathFollowing PathStatus = 3
)

// PlanStatus maps the planner outcome to the status: Ready for >= 1 node,
// NoRoute for none (`2 - (n != 0)`).
func PlanStatus(nodes int) PathStatus {
	if nodes > 0 {
		return PathReady
	}
	return PathNoRoute
}

// KeepShare is the FOLLOW_FORMATION (0x4BE770) / FOLLOW_UNIT (0x4BED40) rule:
// the path-share flag +0x32 survives only a status of 3 or 0; anything else
// clears it [C i65 1].
func (s PathStatus) KeepShare() bool { return s == PathFollowing || s == PathPending }

// KeepShareStrict is the rule of orders 7/8 (0x4BFA10), 9 (0x4BFD70), 12
// (0x4BD420), 13 (0x4BDBC0) and 14 (0x4BDF90): the flag survives only a
// status of 3, and only while issuerOK (the issuer +0x36 is valid, alive
// (0x42D0E0), and has no queue or its current order, queue +0x1D, is 15)
// [C i65 1].
func (s PathStatus) KeepShareStrict(issuerOK bool) bool { return s == PathFollowing && issuerOK }

// ShareGuideRange2 is the share-mode distance gate of 0x505DD0: beyond
// 102400.0 (320^2, 0x9D7510) from the guide the request is a normal one.
const ShareGuideRange2 = 102400
