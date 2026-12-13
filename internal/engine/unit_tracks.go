package engine

import (
	"encoding/binary"

	"joanofarc/internal/world"
)

// Unit tracks (.trk) wiring [C: i53 "Unit tracks"]: the stage loader 0x4F2F80
// reads map/<dir>/<stage>.trk into the stage's track set with the stage
// origin; set_unit_track / MOVE_ON_TRACK store the track id at unit +0x3C9;
// 0x505DD0 routes CART (class 9) and battering-ram (kind 0xB) units over that
// track's graph (0x4EB810 -> 0x4D3790), every other unit paths normally.

// unitOffTrackID is unit +0x3C9, the current track id.
const unitOffTrackID = 0x3C9

// loadStageTracks reads the stage .trk (missing file: no tracks).
func (ps *playSession) loadStageTracks(fsys interface{ ReadFile(string) ([]byte, error) }) {
	if ps.mp == nil || ps.mp.world == nil || ps.mp.stage == nil {
		return
	}
	b, err := fsys.ReadFile("map/" + ps.mp.world.MapDir + "/" + ps.mp.stage.Node.Name + ".trk")
	if err != nil {
		return
	}
	o := ps.mp.stage.Origin
	ps.tracks = world.ParseTrk(b, o[0], o[1])
}

// unitTrackID reads unit +0x3C9.
func (ps *playSession) unitTrackID(rec int) int {
	if ps.mp == nil || ps.mp.ents == nil {
		return 0
	}
	u, ok := ps.mp.ents.Units.Get(int32(rec))
	if !ok {
		return 0
	}
	return int(int32(binary.LittleEndian.Uint32(u.Raw[unitOffTrackID:])))
}

// setUnitTrackID writes unit +0x3C9 (MOVE_ON_TRACK, 0x4BFD70).
func (ps *playSession) setUnitTrackID(rec, id int) {
	if ps.mp == nil || ps.mp.ents == nil {
		return
	}
	if u, ok := ps.mp.ents.Units.Get(int32(rec)); ok {
		putU32(u.Raw[:], unitOffTrackID, uint32(int32(id)))
	}
}

// wireTracks connects the track set to the AI (MOVE_ON_TRACK goals), the
// script host (unit_track_to_id) and the mover (cart/ram routing).
func (rt *aiRuntime) wireTracks() {
	ps := rt.ps
	if ps == nil || ps.tracks == nil {
		return
	}
	set := ps.tracks
	rt.tracks = func(id int) [][3]float32 {
		t := set.Get(id)
		if t == nil {
			return nil
		}
		out := make([][3]float32, len(t.Nodes))
		for i, n := range t.Nodes {
			out[i] = n.Pos
		}
		return out
	}
	if sc := ps.mp.script; sc != nil && sc.unitsHost != nil {
		sc.unitsHost.TrackIDOf = set.ID
	}
	ps.mp.trackRoute = func(a *missionActor, goal [3]float32) ([][3]float32, bool) {
		if !trackRouted(a) {
			return nil, false
		}
		t := set.Get(ps.unitTrackID(int(a.recno)))
		if t == nil {
			// 0x4EB810 fails without a track; the port keeps such a unit
			// on the nav mesh so a cart given a plain MOVE still moves [PORT].
			return nil, false
		}
		var o [2]float32
		if ps.mp.stage != nil {
			o = [2]float32{ps.mp.stage.Origin[0], ps.mp.stage.Origin[1]}
		}
		w := func(p [3]float32) [3]float32 { return [3]float32{p[0] + o[0], p[1] + o[1], p[2]} }
		budget := 500 // 0x4BFD70 budget; no shipped graph has over 58 nodes, so 1000 never differs
		r := t.Route(w(a.pos), w(goal), budget)
		if r == nil {
			return nil, true
		}
		for i := range r {
			r[i] = rt.local(r[i])
		}
		return r, true
	}
}

// trackRouted is the 0x505DD0 test: type class 9 (CART) or kind +0x118 0xB
// (BATTERING_RAM).
func trackRouted(a *missionActor) bool {
	if a == nil {
		return false
	}
	return unitClassID(a.unit.Raw["unitclass"]) == 9 || specialKind(a.unit.Raw["special"]) == 0xB
}
