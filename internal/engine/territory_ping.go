package engine

import (
	"encoding/binary"
	"strconv"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/rules"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
	"joanofarc/internal/ui/minimap"
	"joanofarc/internal/world"
)

// Territory intrusion ping, the second half of 0x4E4BB0 (world update
// 0x4E5FC0), docs/ghidra/i31 section 2 and i32 4.2. One territory is checked
// per world tick (round robin): an intruder is a live unit with +0x22 < 4, of
// another nation than the owner, type kind not 2 / 7, type class not 0 / 8 /
// 9, not a prisoner (0x432B90), not dead / hidden, and - for a non-neutral
// unit - not of a nation whose relation record toward the owner has status 4,
// standing inside one of the territory shapes. The rising edge stamps
// +0xDC = game clock; the minimap shows the ping for 60 s (0x71A3B0).
// The one-per-tick cadence makes detection latency depend on the tick length,
// as in the original (n territories take n ticks to visit).

// pingTerr is the per-tick view of one territory (recno = index + 1).
type pingTerr struct {
	Rec        savecompat.Territory // owner +0x38, +0x45, shapes
	X, Y       float32              // +0x28 / +0x2C (bbox centre), minimap frame
	Settlement int                  // +0x25
}

// pingUnit is the intruder view of one unit.
type pingUnit struct {
	X, Y     float32
	Nation   int
	Field22  int32 // +0x22 (< 4 passes) [S: meaning]
	Kind     int   // type +0x118
	Class    int   // type +2
	Prisoner bool  // 0x432B90 [H: the port has no prisoner state; always false]
	Dead     bool  // 0x42D0E0
}

type pingState struct {
	Intruded bool  // +0x46
	Stamp    int64 // +0xDC
}

// territoryPings holds the round-robin cursor (+0x1D) and the per-territory
// flags.
type territoryPings struct {
	cursor int
	st     []pingState
	terr   []pingTerr
}

func territoryFlag46Key(recno int) string { return "terr:" + strconv.Itoa(recno) + ":flag46" }

// syncFlag46 applies the +0x46 = 0 reset written by set_territory_nation
// (0x65F850) into side state ("terr:<recno>:flag46") so a territory whose
// nation changed stops pinging and clears battle-music intrusion immediately.
func (p *territoryPings) syncFlag46(side *gscript.SideState) {
	if side == nil {
		return
	}
	for i := range p.st {
		if v, ok := side.N[territoryFlag46Key(i+1)]; ok && v == 0 {
			p.st[i].Intruded = false
		}
	}
}

// step is one call of the intrusion half of 0x4E4BB0. relStatus(a, b) is
// byte +3 of nation a's relation record toward b. It returns the 1-based
// territory recno visited (0 when none was eligible).
func (p *territoryPings) step(ts []pingTerr, units []pingUnit, relStatus func(a, b int) int, clock int64) int {
	n := len(ts)
	p.terr = ts
	if len(p.st) != n {
		p.st = make([]pingState, n)
	}
	if n == 0 {
		return 0
	}
	if p.cursor > n {
		p.cursor = n
	} else if p.cursor == 0 {
		p.cursor = 1
	}
	// Find the first eligible territory from the cursor on (wrapping); none:
	// nothing changes, the cursor stays.
	k := p.cursor
	for {
		t := &ts[k-1].Rec
		if t.Owner != -1 && t.DisableBeingAttacked == 0 {
			break
		}
		k++
		if k > n {
			k = 1
		}
		if k == p.cursor {
			return 0
		}
	}
	t := &ts[k-1].Rec
	intruded := false
	if t.ShapeCount != 0 {
		for _, u := range units {
			if !pingIntruder(u, int(t.Owner), relStatus) {
				continue
			}
			if territoryRecContains(t, u.X, u.Y) {
				intruded = true
			}
		}
	}
	s := &p.st[k-1]
	if intruded && !s.Intruded {
		s.Stamp = clock
	}
	s.Intruded = intruded
	// The cursor advances from its old value, not from the visited one.
	p.cursor++
	if p.cursor > n {
		p.cursor = 1
	}
	return k
}

func pingIntruder(u pingUnit, owner int, relStatus func(a, b int) int) bool {
	if u.Field22 >= 4 || u.Nation == owner || u.Kind == 2 || u.Kind == 7 {
		return false
	}
	if u.Class == 0 || u.Class == 8 || u.Class == 9 || u.Prisoner || u.Dead {
		return false
	}
	if u.Nation != 0 && relStatus != nil && relStatus(u.Nation, owner) == 4 {
		return false
	}
	return true
}

// territoryRecContains is the shape test of 0x4E4BB0 on the record: rect
// inclusive between the stored corners (x1 <= x <= x2, y1 <= y <= y2, no
// normalisation), circle strictly inside, quad when all four edge cross
// products are negative.
func territoryRecContains(t *savecompat.Territory, x, y float32) bool {
	c := func(k, i int) float32 { return float32(t.Coord[k][i]) }
	for i := 0; i < int(t.ShapeCount) && i < 4; i++ {
		switch t.ShapeType[i] {
		case shapeRect:
			if c(0, i) <= x && x <= c(2, i) && c(1, i) <= y && y <= c(3, i) {
				return true
			}
		case shapeCircle:
			dx, dy := x-c(0, i), y-c(1, i)
			r := t.Coord[8][i]
			if dy*dy+dx*dx < float32(r*r) {
				return true
			}
		case shapeQuad:
			in := true
			for e := 0; e < 4 && in; e++ {
				f := (e + 1) % 4
				ax, ay, bx, by := c(2*e, i), c(2*e+1, i), c(2*f, i), c(2*f+1, i)
				if (x-ax)*(by-ay)-(y-ay)*(bx-ax) >= 0 {
					in = false
				}
			}
			if in {
				return true
			}
		}
	}
	return false
}

// active lists the pings 0x70E500 draws: owner != -1, +0x46 set and the
// stamp less than 60001 ms old.
func (p *territoryPings) active(clock int64) []ui.MinimapPing {
	var out []ui.MinimapPing
	for i, s := range p.st {
		if i >= len(p.terr) || !s.Intruded || clock-s.Stamp >= minimap.PingLifeMs {
			continue
		}
		t := p.terr[i]
		if t.Rec.Owner == -1 {
			continue
		}
		out = append(out, ui.MinimapPing{X: t.X, Y: t.Y, Owner: int(t.Rec.Owner), Settlement: t.Settlement, Stamp: s.Stamp})
	}
	return out
}

// stepTerritoryPings runs one ping check per simulation tick on the live
// session: territories in recno order with the script's owner, units from
// the entity records.
func (ps *playSession) stepTerritoryPings(clock int64) {
	sc := ps.scriptHost()
	if sc == nil || ps.mp == nil || ps.mp.world == nil || len(ps.mp.world.Territories) == 0 {
		return
	}
	// The shape test runs in the world frame (.ter coordinates against unit
	// +0xE); only the drawn centre is shifted into the minimap frame.
	var ox, oy float32
	if ps.mp.stage != nil {
		ox, oy = ps.mp.stage.Origin[0], ps.mp.stage.Origin[1]
	}
	defs := territoryOrderOf(ps.mp.world.Territories)
	side := sc.Side()
	ts := make([]pingTerr, len(defs))
	for i, d := range defs {
		owner := int32(world.NationForKingdom(d.Kingdom))
		if v, ok := side.N[territoryKey(i+1)]; ok {
			owner = int32(v)
		}
		r := territoryFromDef(d, owner)
		ts[i] = pingTerr{Rec: r, X: float32(r.BBox[0]) - ox, Y: float32(r.BBox[1]) - oy, Settlement: int(r.SettlementType)}
	}
	var units []pingUnit
	for rec := int32(1); int(rec) <= sc.ents.Units.Slots(); rec++ {
		u, ok := sc.ents.Units.Get(rec)
		if !ok {
			continue
		}
		info := sc.UnitTypeInfo(unitTypeID(u))
		units = append(units, pingUnit{X: u.X, Y: u.Y, Nation: int(u.NationID),
			Field22: int32(binary.LittleEndian.Uint32(u.Raw[0x22:])), Kind: info.Kind, Class: info.Class,
			Dead: rules.IsDead(u.HP, u.StateFlag)})
	}
	ps.mm.pings.syncFlag46(side)
	if visited := ps.mm.pings.step(ts, units, func(a, b int) int { return relationStatus(sc, a, b) }, clock); visited > 0 {
		v := 0
		if ps.mm.pings.st[visited-1].Intruded {
			v = 1
		}
		side.Set(territoryFlag46Key(visited), v)
	}
}
