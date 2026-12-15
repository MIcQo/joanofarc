package engine

import (
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"joanofarc/internal/entities"
	fscript "joanofarc/internal/format/script"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

// missionScript owns the entity population for script-driven play. Terrain
// places are available at startup and the script creates all units.
type missionScript struct {
	*unitsHost
	// realPlayMs is the real time since the mission start or the last load:
	// the play-time counters DAT_A596D0 / DAT_A59181 (B+0x740 / B+0x1F1).
	realPlayMs int64
	floor      map[int32]floorItem // items the port put on the floor (ground_pickup.go)
	// dropPoses are the floor poses drop_item_on_floor gave its clones
	// (drop_floor.go); an entry holds while the item lies at that position.
	dropPoses map[int32]dropPose
	driver    gscript.Driver
	path      string
	changes   map[int32]bool // true if the slot was created or deleted
	log       *slog.Logger
	playHero  int32
	failure   error

	// What a load needs to rebuild the VM like 0x41EA60 does: the opener, the
	// seed and the config hooks, and the world whose step names the _des script.
	open  fscript.Opener
	seed  uint32
	cfgs  []func(*gscript.Config)
	world *world.World
	fac   *facilityRuntime // live facilities (facility_play.go)
	// wx is the weather schedule and wxRoll its mission-start roll
	// (weather_sched.go).
	wx     *weatherSched
	wxRoll *savecompat.WeatherRoll
	// posGate is the body side of a position set (missionPreview.setPosGate);
	// false refuses it. nil accepts every set.
	posGate func(recno int32, x, y, z float32) bool
	// bodyFloor is the floor +0x218 of the stored body polygon (+0x20E) of
	// the mission actor recno (missionPreview.bodyFloorOf); false without a
	// polygon or a drawn actor.
	bodyFloor func(recno int32) (float32, bool)
	// streamPosts are the node loads of the live stream (0x4329E0 ->
	// 0x4F2F80 -> 0x44E5F0(stg, 1) -> 0x450EA0) since the mission start or
	// the last load, in order; each posts the node's .stg triggers into the
	// section 19 list (savegame.go triggers). nil while no stream runs.
	streamPosts []streamPost
	// streamQuiet suppresses noteStreamIn while a load re-streams (the load
	// posts those nodes' triggers itself, savegame.go Load).
	streamQuiet bool
}

// streamPost is one node load of the stream: the node and the number of
// script trigger posts (WorldState.Triggers) made before it, which orders it
// among the add_gate_trigger records of section 19.
type streamPost struct {
	stage *world.Stage
	at    int
}

// noteStreamIn records a node load for section 19.
func (m *missionScript) noteStreamIn(st *world.Stage) {
	if m == nil || st == nil {
		return
	}
	m.streamPosts = append(m.streamPosts, streamPost{stage: st, at: len(m.State().Triggers)})
}

// newMissionScript loads the script at path over the host. cfgs adjust the VM
// configuration (the playthrough harness installs its Trace/Unimpl hooks).
func newMissionScript(path string, open fscript.Opener, w *world.World, host *unitsHost, seed uint32, log *slog.Logger, paused func() bool, cfgs ...func(*gscript.Config)) (*missionScript, error) {
	sc, err := gscript.Load(path, open)
	if err != nil {
		return nil, err
	}
	m := &missionScript{unitsHost: host, path: path, changes: make(map[int32]bool), log: log,
		open: open, seed: seed, cfgs: cfgs, world: w}
	cfg := gscript.Config{Host: m, Seed: seed, Log: log}
	for _, f := range cfgs {
		f(&cfg)
	}
	// 0x41CC80 parses the step's description script (the one that defines the
	// end conditions), runs it once and frees it, before the main script's
	// first pass. It is the step's own script only, never a user-authored one.
	if step := w.Step; step != nil && step.DescriptionFileName != "" &&
		strings.EqualFold(resources.ScriptBaseName(path), resources.ScriptBaseName(step.ScriptFileName)) {
		des, err := gscript.Load(gscript.ScenarioPath(step.DescriptionFileName), open)
		if err != nil {
			return nil, err
		}
		dvm := gscript.New(des, cfg)
		dvm.Tick()
		if dvm.Err != nil {
			return nil, fmt.Errorf("description script %q: %w", step.DescriptionFileName, dvm.Err)
		}
		cfg.State = dvm.State()
	}
	m.driver = gscript.Driver{VM: gscript.New(sc, cfg), Paused: paused}
	// The .UNI pass (0x558890) runs inside the loader before the first script
	// pass, so recnos 1..N are the map units and init{} continues at N+1.
	// A script authored on its own (-mission-script over a mission it does not
	// belong to) supplies its own population, so only the places are seeded.
	if step := w.Step; step != nil && strings.EqualFold(strings.SplitN(resources.ScriptBaseName(path), "_", 2)[0], resources.ScriptBaseName(step.ScriptFileName)) {
		// 0x41C810 copies the profile's gold (P+0x38, 100 in a new game) into
		// B+0x734, list A (P+0x28, 0x4728F0) into B+0x71C and list B (P+0x30,
		// 0x472C40) into B+0x728 before the main script runs (carry_over.go).
		prof := host.Carry.profile()
		m.State().Gold = int(prof.Gold)
		host.UniqueGot = append([]uint16(nil), prof.ListA...)
		host.ArmoryGot = append([]uint16(nil), prof.ListB...)
		host.SeedMission(w)
	} else {
		host.seedPlaces(w)
	}
	m.seedFacilities(w)      // facility_play.go: before init{} so search_facility_by_name resolves
	if host.structs == nil { // before init{}: its search_item_by_name finds the stage gates (destructible.go)
		host.structs = buildStructures(host.fsys, w)
	}
	if err := m.tick(0); err != nil {
		return nil, err
	}
	return m, nil
}

// stepRealPlay is the top of 0x4E5FC0 (l.12-14), run every frame before the
// speed gate, so also while paused or closing: while the mission result is
// open (DAT_00A59298 == 0) both play-time counters add the real frame time
// DAT_00A500B6 [C i56 Q5].
func (m *missionScript) stepRealPlay(realDtMs int64) {
	if m == nil || m.State().Result != gscript.ResultRunning {
		return
	}
	m.realPlayMs += realDtMs
}

func (m *missionScript) tick(dtMs int) error {
	if m.driver.Paused != nil && m.driver.Paused() {
		return nil
	}
	m.Advance(dtMs)
	// 0x471620 stops the script once the mission is lost (DAT_00A59298 == 2).
	if m.State().Result != gscript.ResultLost {
		m.driver.VM.Tick()
		if err := m.driver.VM.Err; err != nil {
			return fmt.Errorf("mission script %q, tick %d: %w", m.path, m.driver.VM.Ticks, err)
		}
	}
	result := m.State().Result
	m.State().UpdateEndConditions(m.Clock(), m.payObjectiveXP)
	if r := m.State().Result; r != result && m.log != nil {
		m.log.Info("mission result", "script", m.path, "result", r, "clock", m.Clock())
	}
	return nil
}

// payObjectiveXP is the XP leg of an objective payout (0x471620 l.50-72):
// every unit record, counted down with no alive test, whose ranking +0x104
// is above 3 and whose type is a party hero (0x42FF90) gets 0x5229A0(xp).
// The party table 0x9F861C is static read-only data (JOAN_OF_ARC,
// JEAN_DE_METZ, LAHIRE, ALENCON; stride 0x104, no writer) [C i56 row 3]:
// heroTypeCodes is that table.
func (m *missionScript) payObjectiveXP(xp int) {
	units := m.ents.Units
	for i := units.Slots(); i >= 1; i-- {
		u, ok := units.Get(int32(i))
		if !ok || rdI32(u.Raw[:], entities.UnitOffTier) <= 3 || heroTypeIndex(unitCode(m, u)) < 0 {
			continue
		}
		m.AddExperience(i, xp)
	}
}

func (m *missionScript) captionText() string {
	state := m.State()
	if state.Cut.Skip || len(state.Dialogs) == 0 {
		return ""
	}
	return state.Dialogs[len(state.Dialogs)-1].Text // shown until the script deletes it
}

func (m *missionScript) selectHero(code string) (*entities.Unit, error) {
	m.main = m.State().Main[1]
	if u, ok := m.ents.Units.Get(int32(m.main)); !ok || !strings.EqualFold(unitCode(m, u), code) {
		m.main = m.SearchUnitByCode(code)
	}
	u, ok := m.ents.Units.Get(int32(m.main))
	if !ok {
		return nil, fmt.Errorf("mission script %q must spawn %q on its first pass", m.path, code)
	}
	m.playHero = int32(m.main)
	m.State().Main[1] = m.main
	return u, nil
}

func unitCode(m *missionScript, u *entities.Unit) string {
	id := int(u.Raw[entities.UnitOffType]) | int(u.Raw[entities.UnitOffType+1])<<8
	t, _ := m.utypes.ByID(id)
	return t.Code
}

func (m *missionScript) AddUnit(code, nation string) int {
	recno := m.unitsHost.AddUnit(code, nation)
	if recno == 0 {
		return 0
	}
	m.changes[int32(recno)] = true
	return recno
}

func (m *missionScript) DeleteUnit(recno int) {
	m.unitsHost.DeleteUnit(recno)
	m.changes[int32(recno)] = true
}

// SetUnitPos is set_unit_pos 0x6554F0 -> 0x4FEDF0 -> 0x6AEE40: on an awake
// body the position is stored only when the body relocates (posGate); a
// refused set leaves the unit where it was [C i69 Q1].
func (m *missionScript) SetUnitPos(recno int, x, y, z float64) {
	if m.posGate != nil && !m.posGate(int32(recno), float32(x), float32(y), float32(z)) {
		return
	}
	m.unitsHost.SetUnitPos(recno, x, y, z)
	m.markMoved(int32(recno))
}

func (m *missionScript) SetUnitDir(recno int, deg float64) {
	m.unitsHost.SetUnitDir(recno, deg)
	m.markMoved(int32(recno))
}

func (m *missionScript) markMoved(recno int32) {
	if _, changed := m.changes[recno]; !changed {
		m.changes[recno] = false
	}
}

func (ps *playSession) runMissionScript(m *missionScript, dtMs int) error {
	stage := ps.mp.stage
	for _, a := range ps.mp.actors {
		if u, ok := m.ents.Units.Get(a.recno); ok {
			u.X, u.Y = stage.Origin[0]+a.pos[0], stage.Origin[1]+a.pos[1]
			u.Z, u.Heading = a.pos[2], a.heading
			u.SyncToRaw()
		}
	}
	if err := m.tick(dtMs); err != nil {
		return err
	}
	for _, recno := range slices.Sorted(maps.Keys(m.changes)) {
		u, live := m.ents.Units.Get(recno)
		if recno == ps.recno {
			if !live || m.changes[recno] {
				return fmt.Errorf("mission script %q removed the controlled actor", m.path)
			}
			x, y := stage.ToLocal(u.X, u.Y)
			ps.pos, ps.heading = [3]float32{x, y, u.Z}, u.Heading
			ps.body = physics.Body{Z: u.Z / physics.UnitsPerMetre}
			ps.placeHero()
			continue
		}
		a := ps.mp.actorByRecno(recno)
		if !live || m.changes[recno] {
			delete(ps.parked, recno) // a deleted or rebuilt unit has no hidden state
		}
		visible := live && ps.shownAt(recno, u)
		if a != nil && (m.changes[recno] || !visible) {
			ps.removeMissionActor(a)
			a = nil
		}
		if !visible {
			continue
		}
		if a != nil {
			x, y := stage.ToLocal(u.X, u.Y)
			a.pos, a.heading = [3]float32{x, y, u.Z}, u.Heading
			a.mover = nil
			a.place()
		} else if len(ps.mp.actors) < maxMissionActors {
			if a := ps.unpark(recno); a != nil { // shown again by the move: same state, new place
				x, y := stage.ToLocal(u.X, u.Y)
				a.pos, a.heading = [3]float32{x, y, u.Z}, u.Heading
				a.mover = nil
				a.place()
			} else if a := ps.mp.newActor(recno, unitCode(m, u)); a != nil {
				ps.mp.actors = append(ps.mp.actors, a)
				ps.cb.addUnit(int(recno), a, a.unit, false, a.nation)
				if ps.ai != nil {
					ps.ai.addActor(a)
				}
			}
		}
	}
	if len(m.changes) > 0 {
		sortInts(ps.cb.order)
		if ps.ai != nil {
			sortInts(ps.ai.order)
		}
		clear(m.changes)
	}
	return nil
}

func (ps *playSession) removeMissionActor(a *missionActor) {
	recno := int(a.recno)
	if ps.rts != nil {
		ps.rts.Forget(a.recno)
	}
	ps.mp.actors = slices.DeleteFunc(ps.mp.actors, func(x *missionActor) bool { return x == a })
	ps.fx().clipEffects(a, nil, false) // its looping-clip emitters go with the actor
	a.drawn = false
	delete(ps.cb.units, recno)
	ps.cb.order = slices.DeleteFunc(ps.cb.order, func(rec int) bool { return rec == recno })
	// The unit's shots in flight stay: no unit delete touches throw_item_array
	// (its only deleters are 0x4913C0, 0x44CDD0 node unload and 0x4E9F10 clear
	// all); a record whose attacker +0x2A is gone is finished on its first
	// contact without an event (0x514C40 l.40-45, 0x4E6FB0) and skipped by
	// 0x467C30 (0x428B70).
	if ps.ai != nil {
		delete(ps.ai.ents, recno)
		ps.ai.order = slices.DeleteFunc(ps.ai.order, func(rec int) bool { return rec == recno })
	}
}

// dropAllActors removes every populated-unit actor before a load replaces the
// unit table; the next script tick re-creates the ones the save holds.
func (ps *playSession) dropAllActors() {
	for _, a := range slices.Clone(ps.mp.actors) {
		ps.removeMissionActor(a)
	}
	clear(ps.parked) // the hidden units' state goes with the table
}

// afterLoad re-binds the play session to the loaded main character.
func (ps *playSession) afterLoad() {
	sc := ps.mp.script
	if sc == nil {
		return
	}
	ps.bowLeaveFor() // 0x41EA60 -> 0x42B6E0: the range mode ends at a load
	// 0x41EA60 -> 0x4A5970 -> 0x689D00(0): every weather emitter stops.
	ps.weatherFXEdge(0, false)
	ps.weatherFXEdge(1, false)
	ps.adoptLoadedHero(sc.playHero)
	ps.rts.Heroes[input.ActHero1] = ps.recno
	if ps.audio != nil && ps.audio.Sys != nil {
		ps.audio.Sys.SetMainChar(int(ps.recno)) // footsteps and MAIN_CHAR rows follow the loaded hero
	}
	if u, ok := sc.ents.Units.Get(ps.recno); ok {
		x, y := ps.mp.stage.ToLocal(u.X, u.Y)
		ps.pos, ps.heading = [3]float32{x, y, u.Z}, u.Heading
		ps.body = physics.Body{Z: u.Z / physics.UnitsPerMetre}
		ps.placeHero()
	}
}

// voiceBankNames returns the script base names of the root script and every
// included SCRIPT(...) file (0x63F580 -> 0x639560 loads Resource/<stem>.RES
// for each loaded script, e.g. S1L1_tactic, S2L1_tactic, S2L1_finish).
func (m *missionScript) voiceBankNames() []string {
	if m == nil || m.driver.VM == nil {
		return nil
	}
	paths := m.driver.VM.ScriptPaths()
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		if base := resources.ScriptBaseName(p); base != "" {
			names = append(names, base)
		}
	}
	return names
}
