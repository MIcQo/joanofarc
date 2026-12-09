package script

import "joanofarc/internal/ai"

// Host is the world the core built-ins act on. The engine implements it over
// entities/world/physics; tests use a fake. Unit ids are recnos (0 = none).
type Host interface {
	// Clock is the game-time counter in ms (0xA500BA), the pause_script and
	// end-condition time base.
	Clock() int64
	// Rand returns 0..n-1 on the simulation RNG.
	Rand(n int) int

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
	UnitDir(u int) float64
}

// BaseHost implements Host with no-ops (queries return 0, Rand returns 0,
// OrderDone is true). Embed it and override what a test or the engine needs.
type BaseHost struct{ Now int64 }

func (h *BaseHost) Clock() int64                                  { return h.Now }
func (*BaseHost) Rand(n int) int                                  { return 0 }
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
