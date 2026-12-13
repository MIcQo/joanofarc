package engine

import (
	"math"

	"joanofarc/internal/ai"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
)

// Host extensions of the script built-ins that read unit data
// (gscript.WorldUnitInfo, gscript.SearchHost, i6, i8, i21 Q4.19). unitsHost
// answers them from the packed unit records, so a live mission script no
// longer falls back to "0 / skip".

var (
	_ gscript.WorldUnitInfo = (*unitsHost)(nil)
	_ gscript.SearchHost    = (*unitsHost)(nil)
)

// unitOffTarget is the AI target +0x2D7 (i16 recno, i44).
const unitOffTarget = 0x2D7

// SetUnitTarget is the TargetSetter hook of set_unit_target_unit_recno.
func (h *unitsHost) SetUnitTarget(u, t int) {
	if h.TargetHook != nil {
		h.TargetHook(u, t)
	}
}

// inDangerDefault is INDANGER (GAMEPLAY.RES 0.2, 0x4FD980) when no table is
// loaded.
const inDangerDefault = 0.2

func (h *unitsHost) WorldUnitPos(u int) (x, y, z float64, ok bool) {
	up, ok := h.ents.Units.Get(int32(u))
	if !ok {
		return 0, 0, 0, false
	}
	return float64(up.X), float64(up.Y), float64(up.Z), true
}

// WorldUnitDead is is_died (0x653C60): action +0x215 == 0x2A, the only test
// of the original (0x653C60, i50). The 0 hit points test is a port addition
// for a record whose action field the sim has not refreshed.
func (h *unitsHost) WorldUnitDead(u int) bool {
	up, ok := h.ents.Units.Get(int32(u))
	return ok && (up.ActionID == 0x2A || up.HP <= 0)
}

// WorldUnitDanger is the health test of 0x4FD980: hp / baseMaxHP < INDANGER
// [H: the helper's return value is unread, i6; the controlled hero never counts].
func (h *unitsHost) WorldUnitDanger(u int) bool {
	up, ok := h.ents.Units.Get(int32(u))
	if !ok || u == h.MainUnit() {
		return false
	}
	return ai.InDanger(int(up.HP), int(up.BaseMaxHP), inDangerDefault)
}

// SetUnitDead implements gscript.UnitKiller (set_unit_dead, 0x656410).
func (h *unitsHost) SetUnitDead(u int) bool { return h.DeadHook != nil && h.DeadHook(u) }

// WorldSetIdle is 0x508B90(0, 1); the play session hooks IdleHook.
func (h *unitsHost) WorldSetIdle(u int) {
	if h.IdleHook != nil {
		h.IdleHook(u)
	}
}

// SearchForUnitEx is search_for_unit (0x54B480) over the packed records.
// With an AI runtime (SearchHook set) the runtime answers, so the target the
// search writes is the one the AI reads (search_unit.go).
func (h *unitsHost) SearchForUnitEx(u int, filter string, rng, fromLeader, place, a1, a2 int) int {
	if h.SearchHook != nil {
		if r, ok := h.SearchHook(u, filter, rng, fromLeader, place, a1, a2); ok {
			return r
		}
	}
	return searchForUnit(unitsSearchPop{h}, u, searchArgs{filter, rng, fromLeader, place, a1, a2})
}

// SearchForUnit is the three-argument form.
func (h *unitsHost) SearchForUnit(u int, filter string, rng int) int {
	return h.SearchForUnitEx(u, filter, rng, 0, 0, 0, 0)
}

// unitsSearchPop adapts the unit records to searchPop. The target is the
// record's +0x2D7 (the field set_unit_target_unit_recno writes). In play the
// AI runtime answers the search with the 0x560D80 sight test (scriptLOS,
// i57 PORT r22); this headless adapter has no stage quads, so every
// candidate is visible [PORT].
type unitsSearchPop struct{ h *unitsHost }

func (p unitsSearchPop) unit(u int) *entities.Unit {
	up, _ := p.h.ents.Units.Get(int32(u))
	return up
}

func (p unitsSearchPop) Units() []int {
	var out []int
	for n := 1; n <= p.h.ents.Units.Slots(); n++ {
		if p.h.ents.Units.IsLive(int32(n)) {
			out = append(out, n)
		}
	}
	return out
}
func (p unitsSearchPop) Valid(u int) bool { return p.h.ents.Units.IsLive(int32(u)) }
func (p unitsSearchPop) Dead(u int) bool  { return p.h.WorldUnitDead(u) }
func (p unitsSearchPop) Hidden(u int) bool {
	up := p.unit(u)
	return up != nil && int32(rdI32(up.Raw[:], entities.UnitOffHPRegenEnable)) == -1
}
func (p unitsSearchPop) Pos(u int) (x, y, z float32) {
	if up := p.unit(u); up != nil {
		return up.X, up.Y, up.Z
	}
	return
}
func (p unitsSearchPop) Class(u int) int {
	if up := p.unit(u); up != nil {
		return p.h.UnitTypeInfo(rdI16(up.Raw[:], entities.UnitOffType)).Class
	}
	return 0
}
func (p unitsSearchPop) Ranking(u int) int {
	if up := p.unit(u); up != nil {
		return rdI32(up.Raw[:], entities.UnitOffTier)
	}
	return 0
}
func (p unitsSearchPop) HP(u int) int {
	if up := p.unit(u); up != nil {
		return int(up.HP)
	}
	return 0
}

// Behaviour is unit +0x16B (1 nearest when unset).
func (p unitsSearchPop) Behaviour(u int) int {
	if up := p.unit(u); up != nil && up.Raw[0x16B] != 0 {
		return int(up.Raw[0x16B])
	}
	return 1
}
func (p unitsSearchPop) Target(u int) int {
	if up := p.unit(u); up != nil {
		return rdI16(up.Raw[:], unitOffTarget)
	}
	return 0
}
func (p unitsSearchPop) SetTarget(u, t int) {
	if up := p.unit(u); up != nil {
		putU16(up.Raw[:], unitOffTarget, uint16(t))
	}
}
func (p unitsSearchPop) PlaceValid(place int) bool {
	_, ok := p.h.ents.Places.Get(int32(place))
	return ok
}
func (p unitsSearchPop) Leader(u int) int {
	if up := p.unit(u); up != nil {
		return rdI16(up.Raw[:], entities.UnitOffLeader)
	}
	return 0
}
func (p unitsSearchPop) Hostile(a, b int) bool {
	ua, ub := p.unit(a), p.unit(b)
	return ua != nil && ub != nil && p.h.Hostile(int(ua.NationID), int(ub.NationID))
}
func (p unitsSearchPop) Friend(a, b int) bool {
	ua, ub := p.unit(a), p.unit(b)
	return ua != nil && ub != nil && ua.NationID == ub.NationID
}
func (p unitsSearchPop) Main(u int) bool { return u == p.h.MainUnit() }
func (p unitsSearchPop) IsObject(u int) bool {
	up := p.unit(u)
	return up != nil && rdI16(up.Raw[:], 0x86) != 0
}

// InPlace tests the place's box (+0x3A: min x,y,z, max x,y,z).
func (p unitsSearchPop) InPlace(place, u int) bool {
	pl, ok := p.h.ents.Places.Get(int32(place))
	up := p.unit(u)
	if !ok || up == nil {
		return false
	}
	b := pl.Raw[:]
	x, y := up.X, up.Y
	return x >= rdF32(b, 0x3A) && y >= rdF32(b, 0x3E) && x <= rdF32(b, 0x46) && y <= rdF32(b, 0x4A)
}
func (p unitsSearchPop) LineOfSight(a, b int) bool { return true }
func (p unitsSearchPop) Angle1(u, c int) float64 {
	ua, uc := p.unit(u), p.unit(c)
	if ua == nil || uc == nil {
		return 0
	}
	return gscript.RelAngleDeg(float64(ua.Heading)*math.Pi/180, float64(ua.X), float64(ua.Y), float64(uc.X), float64(uc.Y))
}

// Angle2 is the elevation 0x505B50 [H: same horizontal test].
func (p unitsSearchPop) Angle2(u, c int) float64 { return p.Angle1(u, c) }
func (p unitsSearchPop) Rand(n int) int {
	if p.h.SearchRand != nil {
		return p.h.SearchRand(n)
	}
	return 0
}
