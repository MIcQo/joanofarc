package engine

import (
	"encoding/binary"
	"strings"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/ui"
	"joanofarc/internal/ui/minimap"
	"joanofarc/internal/world"
)

// Minimap play state: the zoom toggle (0x70EB20), the fog of war rebuild
// (0x70EC50) and its RTS model gate (0x7190B0), the gold markers (0x71ABA0)
// and the territory pings (0x4E4BB0 writer, 0x71A3B0 draw). Docs: i30d G1/G4,
// i31 section 2, i32 4.1-4.2, i41 G2.

const (
	unitOffVision = 0x3C1 // i32 sight radius on the minimap
	visionR       = 2000  // GAMEPLAY.RES {MINIMAP} VISION_R (shipped value)
	// actMinimapZoom is DEFAULTK row 0x2C "Zoom Minimap", action id 0x2D.
	actMinimapZoom = input.ActZoomMinimap
)

// minimapState lives on the play session.
type minimapState struct {
	// zoom is minimap +0xF: 0 or 1. Action 0x2D flips it (i41 G2 calls it the
	// on / off flag; 0x714040 shows +0xF selects the zoom-0 / zoom-1 window
	// extents, so it is the zoom level, and the DEFAULTK row of id 0x2D is
	// "Zoom Minimap").
	zoom int

	fog      *minimap.Fog
	fogStamp int64 // +0x474: game clock of the last rebuild
	fogBuilt bool

	pings territoryPings
	units []fogUnit // fill's per-frame scratch
	// click is the minimap click test for a framebuffer cursor (the HUD's
	// minimapClickAt); nil without a HUD.
	click func(px, py float64) (x, y float32, hit, tile bool)
	// hasMap is minimap +0xE: the loader 0x715D50 found the stage's map (the
	// HUD's minimapLoaded); nil without a HUD, which has no minimap.
	hasMap func() bool
	// window is the 0x70FA70 window test of 0x717910 (the HUD's
	// minimapWindowHolds); nil without a HUD.
	window func(x, y float32) bool
	// clock is the game clock of the play session (sum of the simulation
	// tick lengths): the ping stamps and the fog rebuild cadence use it.
	clock int64
}

// zoomKey is 0x70EB20 for the keyboard / FPS schemes: the pressed edge of
// action 0x2D flips the zoom, plays MAP_BUTTON and refreshes the window
// (0x714040, recomputed by the next model); ignored while Alt is held. In
// RTS mode the call goes to the minimap click 0x717240 instead (no toggle).
// [C: 0x70EB20] the joypad scheme's manual level edge (+0x29) is the sampler's
// pressed edge here.
func (m *minimapState) zoomKey(f *input.Frame, rts bool, play func(code string)) bool {
	if f == nil || rts || !f.IsPressed(actMinimapZoom) || f.Alt {
		return false
	}
	m.zoom ^= 1
	if play != nil {
		play("MAP_BUTTON")
	}
	return true
}

// fogUnit is the reveal input of one unit.
type fogUnit struct {
	X, Y     float32 // minimap frame
	R        int     // +0x3C1
	Nation   int
	Dead     bool // 0x42D0E0
	Kind     int  // type +0x118: 2 and 7 never reveal
	Class    int  // type +2: 0 never reveals
	Hostile  bool // 0x5094D0 toward the hero (RTS model gate)
	Recno    int
	TypeCode string
	Tier     int  // +0x104 (4: the !ENEMY marker in 0x70FBE0)
	NoCrew   bool // class 8 and neither crew mask full (0x50D550(1) == 0 && (2) == 0)
	// Task is the task id +0x2A5 and TaskP1 the task word +0x2AA: a named
	// hero shows its _H icon when Task == 0 && TaskP1 != 0, else _M.
	Task, TaskP1 int
}

// revealers is the unit filter of 0x70EC50: live, type kind not 2 / 7, class
// not 0, and the hero's nation or a nation whose relation record toward the
// hero's nation has status byte +3 == 4 (allied [S]).
func revealers(units []fogUnit, heroNation int, allied func(nation int) bool) []ui.MinimapRevealer {
	var out []ui.MinimapRevealer
	for _, u := range units {
		if u.Dead || u.Kind == 2 || u.Kind == 7 || u.Class == 0 {
			continue
		}
		if u.Nation != heroNation && (allied == nil || !allied(u.Nation)) {
			continue
		}
		out = append(out, ui.MinimapRevealer{X: u.X, Y: u.Y, R: u.R})
	}
	return out
}

// territoryShapes converts a territory's areas to reveal shapes (the
// +0x48[i] kinds: 0 rect, 1 circle, 2 quad), offset into the minimap frame.
// Rectangle corners are passed as given, not normalised [C: 0x719900].
func territoryShapes(d resources.TerritoryDef, dx, dy float32) []minimap.Shape {
	t := territoryFromDef(d, 0)
	var out []minimap.Shape
	for i := 0; i < int(t.ShapeCount) && i < 4; i++ {
		s := minimap.Shape{Kind: int(t.ShapeType[i])}
		for k := 0; k < 8; k++ {
			s.P[k] = int(t.Coord[k][i])
		}
		switch s.Kind {
		case shapeRect:
			s.P[0], s.P[1], s.P[2], s.P[3] = s.P[0]-int(dx), s.P[1]-int(dy), s.P[2]-int(dx), s.P[3]-int(dy)
		case shapeCircle:
			s.P[0], s.P[1], s.P[2] = int(t.Coord[0][i])-int(dx), int(t.Coord[1][i])-int(dy), int(t.Coord[8][i])
		case shapeQuad:
			for k := 0; k < 4; k++ {
				s.P[2*k] -= int(dx)
				s.P[2*k+1] -= int(dy)
			}
		}
		out = append(out, s)
	}
	return out
}

// slotShapes are the script vision areas (set_minimap_*_vision_area_enable)
// for ids 1..10 in id order; other ids are ignored [C: 0x7196E0, 0x70EC50 l.203-226, dis 0x71996D; the setters index
// +0x2F7+id without a range check]. Coordinates are truncated to int [C: 0x7196E0, 0x70EC50 l.203-226, dis 0x71996D].
func slotShapes(v map[int]gscript.VisionArea, dx, dy float32) []minimap.Shape {
	var out []minimap.Shape
	for id := 1; id <= minimap.RevealSlots; id++ {
		a, ok := v[id]
		if !ok {
			continue
		}
		var s minimap.Shape
		c := func(i int) int {
			if i < len(a.Coords) {
				return int(a.Coords[i])
			}
			return 0
		}
		switch a.Kind {
		case "rect":
			s = minimap.Shape{Kind: 0, P: [8]int{c(0) - int(dx), c(1) - int(dy), c(2) - int(dx), c(3) - int(dy)}}
		case "circle":
			s = minimap.Shape{Kind: 1, P: [8]int{c(0) - int(dx), c(1) - int(dy), c(2)}}
		case "quad":
			s.Kind = 2
			for k := 0; k < 4; k++ {
				s.P[2*k], s.P[2*k+1] = c(2*k)-int(dx), c(2*k+1)-int(dy)
			}
		default:
			continue
		}
		out = append(out, s)
	}
	return out
}

// rtsModelHidden is 0x7190B0: in RTS mode a hostile unit's model (weapons
// and effects too) is hidden when it is outside the minimap window or on a
// hidden mask cell; friendly units and every unit outside RTS mode stay
// visible. cheat is DAT_00A6A5BC.
func rtsModelHidden(fog *minimap.Fog, rts, hostile, cheat bool, x, y float32) bool {
	if !rts || !hostile || cheat || fog == nil {
		return false
	}
	return !fog.VisibleWorld(x, y)
}

// fill completes the minimap model of a frame: zoom, revealers, territory
// and slot shapes, gold markers, pings, and the fog mask rebuilt when the
// game clock advanced past the last rebuild (no accumulation).
func (m *minimapState) fill(ps *playSession, mm *ui.MinimapModel, a ui.Assets) {
	clock := m.clock
	mm.Zoom = m.zoom
	mm.Clock = clock
	sc := ps.scriptHost()
	if sc == nil || ps.mp == nil || ps.mp.ents == nil || a == nil {
		return
	}
	var ox, oy float32
	if ps.mp.stage != nil {
		ox, oy = ps.mp.stage.Origin[0], ps.mp.stage.Origin[1]
	}
	heroNation := int(ps.heroNation())
	mm.HeroNation = heroNation
	allied := func(n int) bool { return relationStatus(sc, n, heroNation) == 4 }

	m.units = ps.fogUnits(m.units[:0], sc, ox, oy) // scratch: revealers copies what it keeps
	mm.FogUnits = revealers(m.units, heroNation, allied)
	mm.Units = mm.Units[:0]
	for _, fu := range m.units {
		if k, ok := unitMarkerKind(fu, ps.recno, heroNation, ps.fogHostile(fu.Recno, int16(fu.Nation)), allied); ok {
			mm.Units = append(mm.Units, ui.MinimapUnit{X: fu.X, Y: fu.Y, Kind: k, Icon: unitMarkerIcon(fu, k)})
		}
	}
	var shapes []minimap.Shape
	if ps.mp.world != nil {
		side := sc.Side()
		for i, d := range territoryOrderOf(ps.mp.world.Territories) {
			owner := int(world.NationForKingdom(d.Kingdom))
			if v, ok := side.N[territoryKey(i+1)]; ok {
				owner = v
			}
			if owner > 0 && (owner == heroNation || allied(owner)) {
				shapes = append(shapes, territoryShapes(d, ox, oy)...) // .ter is world frame
			}
		}
	}
	shapes = append(shapes, slotShapes(sc.State().Vision, ox, oy)...)
	mm.FogShapes = shapes
	mm.Gold = ps.goldMarkers(sc, ox, oy)
	m.pings.syncFlag46(sc.Side())
	mm.Pings = m.pings.active(clock)

	if ps.mp.modelHidden == nil {
		ps.mp.modelHidden = ps.rtsFogHidden
	}
	if !m.fogBuilt || clock > m.fogStamp {
		m.fog = ui.MinimapFogInto(a, mm, m.fog) // the mask is rebuilt in place
		m.fogStamp, m.fogBuilt = clock, true
	}
	mm.Fog = m.fog
}

// relationStatus is byte +3 of nation a's relation record toward b
// (0x4B42E0: nationRec + 0x55 + (b-1)*0xF4).
func relationStatus(sc *missionScript, a, b int) int {
	if a < 1 || b < 1 || b > entities.NationSubRecordCount {
		return 0
	}
	n, ok := sc.ents.Nations.Get(int32(a))
	if !ok {
		return 0
	}
	return int(n.Raw[0x55+(b-1)*0xF4+3])
}

// fogUnits appends to out the live unit records in recno order, in the minimap frame
// (entity world position minus the stage origin, the frame of ps.pos).
func (ps *playSession) fogUnits(out []fogUnit, sc *missionScript, ox, oy float32) []fogUnit {
	heroNation := ps.heroNation()
	for rec := int32(1); int(rec) <= sc.ents.Units.Slots(); rec++ {
		u, ok := sc.ents.Units.Get(rec)
		if !ok {
			continue
		}
		info := sc.UnitTypeInfo(unitTypeID(u))
		r := int(int32(uint32(u.Raw[unitOffVision]) | uint32(u.Raw[unitOffVision+1])<<8 |
			uint32(u.Raw[unitOffVision+2])<<16 | uint32(u.Raw[unitOffVision+3])<<24))
		fu := fogUnit{
			X: u.X - ox, Y: u.Y - oy, R: r, Nation: int(u.NationID),
			Dead: rules.IsDead(u.HP, u.StateFlag), Kind: info.Kind, Class: info.Class,
			Hostile: ps.nationsHostile(u.NationID, heroNation), Recno: int(rec),
			Tier:   int(int32(binary.LittleEndian.Uint32(u.Raw[entities.UnitOffTier:]))),
			Task:   int(int32(binary.LittleEndian.Uint32(u.Raw[entities.UnitOffTask:]))),
			TaskP1: int(int32(binary.LittleEndian.Uint32(u.Raw[entities.UnitOffTaskP1:]))),
		}
		if sc.unitsHost != nil && sc.unitsHost.utypes != nil {
			if ut, ok := sc.unitsHost.utypes.ByID(unitTypeID(u)); ok {
				fu.TypeCode = ut.Code
				if info.Class == 8 {
					fu.NoCrew = !ps.crewRowsFull(int(rec), ut.Def.AttachPoints, 1) && !ps.crewRowsFull(int(rec), ut.Def.AttachPoints, 2)
				}
			}
		}
		out = append(out, fu)
	}
	return out
}

// goldMarkers are the items of type S7_GOLDBAR or named s7_goldbag (0x71ABA0).
// The item record's position is +0x56 (iPos of the script tables; 0x499930
// copies +0x56/+0x5A/+0x5E and 0x503680 measures items from it).
func (ps *playSession) goldMarkers(sc *missionScript, ox, oy float32) []ui.MinimapPoint {
	var out []ui.MinimapPoint
	for rec := 1; rec <= sc.Slots(gscript.TabItem); rec++ {
		b := sc.Rec(gscript.TabItem, rec)
		if b == nil {
			continue
		}
		code := sc.ItemTypeInfo(int(int16(uint16(b[0x0A]) | uint16(b[0x0B])<<8))).Code
		name := cString(b[0x0C : 0x0C+0x40])
		if !strings.EqualFold(code, "S7_GOLDBAR") && !strings.EqualFold(name, "s7_goldbag") {
			continue
		}
		out = append(out, ui.MinimapPoint{X: rdF32(b, 0x56) - ox, Y: rdF32(b, 0x5A) - oy})
	}
	return out
}

// unitTypeID is the unit-type id at +0x3B.
func unitTypeID(u *entities.Unit) int {
	return int(int16(uint16(u.Raw[entities.UnitOffType]) | uint16(u.Raw[entities.UnitOffType+1])<<8))
}

func cString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// fogHostile is 0x5094D0(hero, unit): nation 0 and dead units (other than
// the main character) are not hostile; otherwise the nation relation.
func (ps *playSession) fogHostile(rec int, nation int16) bool {
	if nation == 0 || !ps.nationsHostile(nation, ps.heroNation()) {
		return false
	}
	if ps.cb != nil && int32(rec) != ps.recno {
		if cu := ps.cb.get(rec); cu != nil && !ps.cb.alive(cu) {
			return false
		}
	}
	return true
}

// rtsFogHidden is the per-unit model gate of 0x7190B0 on the live session.
// Hostility is 0x5094D0: false for a dead unit (other than the main
// character) and for nation 0, else the nation relation. [PORT] the two effect
// objects +0x32D / +0x331 are not hidden (no effect objects per unit in the
// port).
func (ps *playSession) rtsFogHidden(rec int) bool {
	if ps.rts == nil || !ps.rts.Active || ps.mm.fog == nil || int32(rec) == ps.recno {
		return false
	}
	sc := ps.scriptHost()
	if sc == nil {
		return false
	}
	u, ok := sc.ents.Units.Get(int32(rec))
	if !ok {
		return false
	}
	var ox, oy float32
	if ps.mp.stage != nil {
		ox, oy = ps.mp.stage.Origin[0], ps.mp.stage.Origin[1]
	}
	hostile := ps.fogHostile(rec, u.NationID)
	return rtsModelHidden(ps.mm.fog, true, hostile, false, u.X-ox, u.Y-oy)
}

// minimapHeroTypes are the type codes (compared case-insensitively, 0x7C07B0)
// the own-nation chain of 0x70FBE0 draws as named hero icons (!joan, !metz,
// !alen, !lahi, !bast, !flav, !char, !rich; rendering.MinimapPrefix).
var minimapHeroTypes = map[string]bool{"JOAN_OF_ARC": true, "JEAN_DE_METZ": true, "ALENCON": true, "LAHIRE": true,
	"ORLEAN": true, "FLAVY": true, "CHARLIE7": true, "ARTHUR_DE_RICHEMONT": true}

// unitMarkerKind is the marker choice of 0x70FBE0 for a non-hero unit (it runs
// in every mode; only 0x7190B0 is RTS-only, disassembly 0x70E604-0x70E614).
// Dead units and the controlled hero are skipped. Hostile (0x5094D0): class 8
// engines with no crew row full are white, tier 4 draws !ENEMY, else red.
// Non-hostile units of another nation whose relation status is 4 are green.
// Own-nation units: the named heroes draw their icon; others: tier < 3:
// class 0 white, class 8 white without crew else !siege, other classes blue;
// tier >= 3 !capt. Colours are the constants written by 0x70DF10 / 0x70DF70 /
// 0x70DEB0 / 0x70E090 / 0x70DFD0 [C], alpha 0xCC; the icons are MAPICON
// sprites (unitMarkerIcon). [H] the early returns on +0x167 / 0x561320 are not
// modelled.
func unitMarkerKind(u fogUnit, heroRec int32, heroNation int, hostile bool, allied func(int) bool) (ui.MinimapUnitKind, bool) {
	if u.Dead || int32(u.Recno) == heroRec {
		return 0, false
	}
	if hostile {
		switch {
		case u.Class == 8 && u.NoCrew:
			return ui.MinimapUnitWhite, true
		case u.Tier == 4:
			return ui.MinimapUnitEnemy, true
		}
		return ui.MinimapUnitRed, true
	}
	if u.Nation == heroNation {
		switch {
		case minimapHeroTypes[strings.ToUpper(u.TypeCode)]:
			return ui.MinimapUnitHero, true
		case u.Tier >= 3:
			return ui.MinimapUnitModel, true
		case u.Class == 0:
			return ui.MinimapUnitWhite, true
		case u.Class == 8:
			if u.NoCrew {
				return ui.MinimapUnitWhite, true
			}
			return ui.MinimapUnitModel, true
		}
		return ui.MinimapUnitBlue, true
	}
	if allied != nil && allied(u.Nation) {
		return ui.MinimapUnitGreen, true
	}
	return 0, false
}

// unitMarkerIcon is the MAPICON sprite 0x70FBE0 draws for marker kind k of u
// ("" for the quads): !ENEMY, !capt (tier >= 3), !siege (a crewed class 8
// engine below tier 3) and the named-hero icon prefix + _H when the task
// +0x2A5 is 0 and the task word +0x2AA is not, else _M [C: 0x70FBE0, strings
// 0x9DEDD0 / 0x9DECFC / 0x9DECF4 / 0x9DEDC4 ...]. The same names are the
// marker models of the map page 0x730BE0.
func unitMarkerIcon(u fogUnit, k ui.MinimapUnitKind) string {
	switch k {
	case ui.MinimapUnitEnemy:
		return "!ENEMY"
	case ui.MinimapUnitModel:
		if u.Tier >= 3 {
			return "!capt"
		}
		return "!siege"
	case ui.MinimapUnitHero:
		return rendering.MinimapModelName(rendering.MinimapPrefix(u.TypeCode), u.Task, u.TaskP1)
	}
	return ""
}

// minimapClickAt is the click geometry of 0x717650 / 0x717700 for the
// framebuffer cursor: the canvas point against the minimap of this frame
// (stage table, world size, bound hero, zoom +0xF, rotation +0x2B).
func (h *hudRuntime) minimapClickAt(ps *playSession, px, py float64) (x, y float32, hit, tile bool) {
	if h == nil || h.assets == nil || h.e == nil || h.e.Window == nil || ps == nil || ps.mp == nil || ps.mp.stage == nil {
		return 0, 0, false, false
	}
	fw, fh := h.e.Window.FramebufferSize()
	cx, cy, ok := ui.Default.WindowToCanvas(float32(px), float32(py), fw, fh, h.e.Rules.WidescreenUI)
	if !ok {
		return 0, 0, false, false
	}
	return h.minimapClickCanvas(ps, int(cx), int(cy))
}

// minimapClickCanvas is minimapClickAt for a canvas cursor.
func (h *hudRuntime) minimapClickCanvas(ps *playSession, cx, cy int) (x, y float32, hit, tile bool) {
	return ui.MinimapClick(h.assets, ui.Default, h.minimapGeom(ps), cx, cy)
}

// minimapGeom is the window geometry of this frame's minimap (stage table,
// world size, bound hero, zoom +0xF, rotation +0x2B).
func (h *hudRuntime) minimapGeom(ps *playSession) *ui.MinimapModel {
	wx, wy := h.worldW, h.worldH
	if wx == 0 || wy == 0 { // as hudRuntime.model
		wx, wy = ps.mp.stage.Size[0], ps.mp.stage.Size[1]
	}
	mm := &ui.MinimapModel{Stage: h.stage, WorldW: wx, WorldH: wy, HeroX: ps.pos[0], HeroY: ps.pos[1], Zoom: ps.mm.zoom}
	if sc := ps.scriptHost(); sc != nil {
		mm.Rotation = ((sc.State().MinimapRotation % 4) + 4) % 4
	}
	return mm
}

// minimapWindowHolds is the window test of 0x717910 (0x70FA70 against the
// zoom-0 extents) for the world point (x, y).
func (h *hudRuntime) minimapWindowHolds(ps *playSession, x, y float32) bool {
	if h == nil || h.assets == nil || ps == nil || ps.mp == nil || ps.mp.stage == nil {
		return false
	}
	holds, ok := ui.MinimapWindowHolds(h.assets, h.minimapGeom(ps), x, y)
	return ok && holds
}

// rtsMinimap is the minimap part of the RTS input [C: dq 0x440B30 l.213-232,
// 517-735, dq 0x44AC60 l.127, dq / dis 0x717240, dq 0x70EB20]. With the
// cursor in the minimap rectangle 0x717650:
//   - the left click selects nothing (local_1b4) and the classifier 0x44AC60
//     returns 0, so pick is emptied;
//   - a right click (0x5945D0 button 1) orders the selection to the point of
//     0x717700 when it lies on a tile: 0x44CFB0(x, y, 0, ctrl), which skips
//     its 0x693580 refusal test over the minimap. No 0x44AC60 runs, so no
//     facility kind either;
//   - a left click (0x5945D0 button 0) runs the camera jump 0x717240.
//
// f's Click and RightClick are cleared so input.RTS.Update sees neither.
func (ps *playSession) rtsMinimap(f *input.Frame, pick *input.Pick) {
	if ps.mm.click == nil {
		return
	}
	x, y, hit, tile := ps.mm.click(f.CursorX, f.CursorY)
	if !hit {
		return
	}
	left, right := f.Click, f.RightClick
	f.Click, f.RightClick = false, false
	*pick = input.Pick{}
	if right && tile {
		world := ps.rts.World // the minimap order never classifies (no 0x44AC60)
		ps.rts.World = nil
		o, ok := ps.rts.Order(input.Pick{Ground: [3]float32{x, y, 0}, OnMap: true}, f.Ctrl)
		ps.rts.World = world
		if ok && ps.IssueOrder(o) {
			ps.Orders[o.Task]++
		}
	}
	if left {
		ps.minimapJump(x, y)
	}
}

// minimapLoaded is minimap +0xE, set by the loader 0x715D50 for a stage that
// has a map (setter 0x6E0DC0; i69 Q8): the stage's zoom-0 tile grid and a
// world size exist, the test minimapWindow uses for the same byte.
func (h *hudRuntime) minimapLoaded(ps *playSession) bool {
	if h == nil || h.assets == nil || ps == nil || ps.mp == nil || ps.mp.stage == nil {
		return false
	}
	wx, wy := h.worldW, h.worldH
	if wx == 0 || wy == 0 { // as hudRuntime.model
		wx, wy = ps.mp.stage.Size[0], ps.mp.stage.Size[1]
	}
	_, _, ok := ui.MinimapZoom0Extents(h.assets, h.stage, wx, wy)
	return ok
}

// camTrackPlaying is 0x428AA0 on the camera track player DAT_00A5BA00: the
// camera's own track (RTS entry / exit, a .cm track) or the cut scene's
// track player, which the port keeps apart (cutCam, dropped at its end).
func (ps *playSession) camTrackPlaying() bool {
	return ps.cutCam != nil || ps.cam != nil && ps.cam.TrackPlaying()
}

// minimapJump is the tail of 0x717240 (dq l.37-47): only with the minimap's
// map loaded (+0xE != 0), at zoom 0 (0x717220 == 0), in RTS
// mode with no camera track playing (0x428AA0 == 0), and when the point box
// (x, y, 0) overlaps a world node box (0x429090 -> 0x54AD90 / 0x60D6B0,
// inclusive; the port's one stage is 0..Size, as shareOwnMesh). The current
// slot's pose takes the point as its pivot x, y (z, angles and distance
// kept); while the distance is above the follow distance DAT_00A0BBF0 the
// probe 0x453930 is asked, an accepted pose is installed at once (0x423EC0
// with from == to) and a refused one loses 200 (_DAT_009CFCA0). A pose no
// distance validates is dropped.
func (ps *playSession) minimapJump(x, y float32) bool {
	if ps.mm.hasMap == nil || !ps.mm.hasMap() || ps.mm.zoom != 0 || ps.cam == nil || ps.cam.Mode != input.CameraRTS ||
		ps.camTrackPlaying() || ps.mp == nil || ps.mp.stage == nil {
		return false
	}
	if st := ps.mp.stage; x < 0 || y < 0 || x > st.Size[0] || y > st.Size[1] {
		return false
	}
	p := ps.cam.Pose
	p.X, p.Y = x, y
	for p.Dist > ps.cam.Follow.Dist {
		if ps.cam.Valid == nil || ps.cam.Valid(p) {
			ps.cam.Pose = p
			return true
		}
		p.Dist -= input.RTSEntryStepDist
	}
	return false
}
