package script

import "joanofarc/internal/ai"

// Host is the world the core built-ins act on. The engine implements it over
// entities/world/physics; tests use a fake. Unit ids are recnos (0 = none).
type Host interface {
	WorldAPI // scenario/world state (builtins_world.go)

	// Clock is the game-time counter in ms (0xA500BA), the pause_script and
	// end-condition time base.
	Clock() int64
	// UnitValid is the recno validity test (0x428B70).
	UnitValid(u int) bool

	// Queries and mode setters shared with the native AI (ai.World).
	SearchForUnit(u int, filter string, rng int) int
	SearchUnitByCode(code string) int
	SetUnitMode(u int, m ai.Mode)
	SetUnitAttackBehaviour(u int, behaviour string)
	UnitRange(u, kind int) int
	CurrTaskPara(u, n int) int

	// Tasks and orders. Ids come from the parse-time name tables
	// (format/script.TaskID / OrderID).
	GiveTask(u, task int, params [5]int, team bool)
	StopCurrTask(u int)
	GiveOrder(u, order int, params [7]int)
	OrderDone(u, order int) bool
	StopAllOrder(u int)

	// Spawn and placement.
	LoadUnit(code, nation string) int
	AddUnit(code, nation string) int
	SetUnitPos(u int, x, y, z float64)
	SetUnitDir(u int, deg float64)
	// UnitDir is the heading in RADIANS (unit+0x1A), not degrees.
	UnitDir(u int) float64

	// Blocking predicates (i3 §3). "Busy" methods report a UI/cutscene state
	// that keeps a WAIT blocked; until that UI exists the defaults are
	// "done".
	CutsceneCameraDone() bool // 0x12D (0x653A90)
	BuyOpen() bool            // 0x130
	TitleBusy() bool          // 0x149
	BriefOpen() bool          // 0x181
	LetterOpen() bool         // 0x18E
	CutState() int            // cutscene state byte (0x65AFB0)
	CutSkip() bool            // DAT_A5D3C0 skip flag
	CutAux() bool             // DAT_A5D3BF
	CutsceneActive() bool     // ctl+0x744
	CutsceneBusy() bool       // cutsceneObj+4
	// OrderSkip is give_order's cutscene shortcut body (0x661CA0): finalise
	// the current order (0x4BB660) or promote the queued one (0x4BAEE0) and
	// report whether it did either.
	OrderSkip(u, order int) bool
}

// SearchHost is an optional Host extension: the full search_for_unit argument
// list (unit, filter, range, fromLeader, place, angle1, angle2; i4 section 7).
// Hosts without it get the three-argument SearchForUnit.
type SearchHost interface {
	SearchForUnitEx(u int, filter string, rng, fromLeader, place, angle1, angle2 int) int
}

// GameHost is the optional set of live-game services behind six built-ins
// (doc 10 Q4.27). A host that does not implement it (or a method that reports
// "unknown") keeps the original's "no such object" answers.
type GameHost interface {
	// UnitCanAttackDown is 0x500D40(0x22): the unit's action list has the
	// down attack (with the player-controlled availability gate).
	UnitCanAttackDown(u int) bool
	// TrackEnds returns the first and last key position of a track
	// (0x49AB40 +0x4A list, stride 0x54, position at +8).
	TrackEnds(track int) (first, last [3]float32, ok bool)
	// MinimapIconEnabled is the marker display byte by name (0x71D1E0);
	// present is false when there is no minimap (0x44CF30/0x44CF10 == 0).
	MinimapIconEnabled(name string) (enabled, present bool)
	// SwitchControllable is 0x432300(arg).
	SwitchControllable(arg int)
	// DefaultWeapon runs after the hand fill of get_default_weapon (0x65B9B0,
	// RedrawWeapons): the host refreshes what it derives from the hands.
	DefaultWeapon(u int)
	// TeamCapacity is 0x448080 for a leader with the live equipment term
	// (enhancer 0x17); ok is false when the host cannot tell.
	TeamCapacity(leader, members int) (capacity int, ok bool)
}

// WeaponSetHost is the optional view of a unit's equipment object (+0x1C1)
// that the hand fill of 0x65B9B0 reads: the weapon-set kind (word 0; 0 also
// for a unit without equipment) and the item type ids of the weapon slots
// 0x4974F0(0) / 0x4974F0(1) and of the bow slot 0x497560 (0 = empty slot).
type WeaponSetHost interface {
	UnitWeaponSet(u int) (kind, slotA, slotB, bow int)
}

// FloorDropHost is the optional placement half of drop_item_on_floor
// (0x65BCE0): the host puts clone (the fresh item) on the floor (+0xA2) at
// the world pose of the model of item (the script's item argument, still in
// the hand), on the stage of unit u (0x4994B0 with u +0x335). It reports
// whether the clone now lies on the floor.
type FloorDropHost interface {
	PlaceDroppedItem(clone, item, u int) bool
}

// AttackGateHost is the optional live half of can_rush_attack (0x652B00)
// and can_energy_attack (0x652C10) past their hostile-to-hero shortcut: the
// action rows of the unit's animation object (+0x2F1), its skill table
// (+0x1AA) and, for the energy attack, the EP / HP costs.
type AttackGateHost interface {
	RushAttackGate(u int) bool
	EnergyAttackGate(u int) bool
}

// PlaceGarrison is one class-1 facility of a place's facility list
// (0x4C48B0, place +0x1EE, linked by +0x71 in link order): its leader type
// +0x7B and the counts +0x12C of its +0x122 queue entries.
type PlaceGarrison struct {
	Leader int
	Counts []int
}

// PlaceGarrisonHost is the optional facility list of a place that the place
// queries 0x4A65D0 / 0x4A8C20 / 0x4AB020 / 0x4B79A0 walk after the units.
type PlaceGarrisonHost interface {
	PlaceGarrisons(place int) []PlaceGarrison
}

// BaseHost implements Host with no-ops (queries return 0, units are valid when
// non-zero, OrderDone and every blocking predicate report "done"). Embed it and override what a test or the engine needs.
type BaseHost struct {
	Now   int64
	world *WorldState
}

func (h *BaseHost) Clock() int64                                  { return h.Now }
func (*BaseHost) UnitValid(u int) bool                            { return u != 0 }
func (*BaseHost) SearchForUnit(u int, filter string, rng int) int { return 0 }
func (*BaseHost) SearchUnitByCode(code string) int                { return 0 }
func (*BaseHost) SetUnitMode(u int, m ai.Mode)                    {}
func (*BaseHost) SetUnitAttackBehaviour(u int, b string)          {}
func (*BaseHost) UnitRange(u, kind int) int                       { return 0 }
func (*BaseHost) CurrTaskPara(u, n int) int                       { return 0 }
func (*BaseHost) GiveTask(u, task int, p [5]int, team bool)       {}
func (*BaseHost) StopCurrTask(u int)                              {}
func (*BaseHost) GiveOrder(u, order int, p [7]int)                {}
func (*BaseHost) OrderDone(u, order int) bool                     { return true }
func (*BaseHost) StopAllOrder(u int)                              {}
func (*BaseHost) LoadUnit(code, nation string) int                { return 0 }
func (*BaseHost) AddUnit(code, nation string) int                 { return 0 }
func (*BaseHost) SetUnitPos(u int, x, y, z float64)               {}
func (*BaseHost) SetUnitDir(u int, deg float64)                   {}
func (*BaseHost) UnitDir(u int) float64                           { return 0 }

func (h *BaseHost) CutsceneCameraDone() bool {
	return h.world == nil || h.Now >= h.world.Cut.CameraEnd || h.world.Cut.Skip || !h.world.Cut.Active
}
func (h *BaseHost) BuyOpen() bool { return h.World().BuyOpen(h.Now) }
func (h *BaseHost) TitleBusy() bool {
	return h.World().TitleUntil != 0 && h.World().TitleUntil >= h.Now
}                                             // 0 = no title shown (the zero value is not a deadline at Now == 0)
func (h *BaseHost) BriefOpen() bool           { return h.World().BriefOpen(h.Now) }
func (h *BaseHost) LetterOpen() bool          { return h.World().LetterOpen(h.Now) }
func (h *BaseHost) CutState() int             { return h.World().CutStateAt(h.Now) }
func (h *BaseHost) CutSkip() bool             { return h.World().Cut.Skip }
func (h *BaseHost) CutAux() bool              { return h.World().Cut.Aux }
func (h *BaseHost) CutsceneActive() bool      { h.World().resolve(h.Now); return h.World().Cut.Active }
func (h *BaseHost) CutsceneBusy() bool        { h.World().resolve(h.Now); return h.World().Cut.Busy }
func (*BaseHost) OrderSkip(u, order int) bool { return false }
