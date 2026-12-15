package engine

import (
	"errors"
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"joanofarc/internal/entities"
	fscript "joanofarc/internal/format/script"
	"joanofarc/internal/format/text"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/rules"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
	"joanofarc/internal/world"
)

// M12 save/load (docs/ghidra/i11-save-state.md). The engine maps live state to
// the typed views of internal/savecompat (savecompat imports nothing from the
// game, docs/07) and back. A load restores what the original restores (units,
// items, places, facilities, nations, projectiles, the B/stage records, flag
// banks, the objectives, the message log, command points, territories) and then
// does what 0x41EA60 does to scripts: it runs the step's _des script again
// (its get_scenario_stage guard is false after a load) and rebuilds the main
// VM without running it, so init{} re-runs on the next tick over the restored
// world. VM state itself is never saved.

// ErrSaveMission is returned when a save belongs to another mission than the
// one that is running: switching missions needs the restart hook.
var ErrSaveMission = errors.New("the save belongs to another mission")

// saveShadow keeps what a loaded save held that the engine has no live model
// for yet, so saving again does not lose it (all of it is listed in missing()).
type saveShadow struct {
	Triggers []savecompat.Trigger // section 19: pending triggers of the loaded save
	// TriggersSet: Triggers came from a loaded save (even an empty list) and
	// replace the ones derived from the stage files.
	TriggersSet bool
	Light       savecompat.LightView // section 16
	// LightSet / HudSet: the section came from a loaded save and replaces the
	// fresh-start derivation (.day weather, objective replay).
	LightSet, HudSet bool
	Hud              savecompat.HudView // section 17
	Ending           uint32             // section 5
}

// saveSession is the headless binding between one running mission and the
// save code (no window needed).
type saveSession struct {
	mission int
	m       *missionScript
	log     *ui.MsgLog
	cmd     *rules.CommandPoints
	minute  func() float32 // time of day (minutes), nil = 720
	speed   func() float32 // game speed, nil = 1
	held    func() int16   // saved speed DAT_00A500D0 (sys+0x48), nil = 1
	// reseed re-streams the live nodes around a world point after a load and
	// returns the nodes inside the load box (nil headless: the stream box
	// around the hero stands in, streamedStages).
	reseed func(c [3]float32) ([]*world.Stage, bool)
	// loadSys applies a loaded section 2 to the engine (nil headless).
	loadSys func(savecompat.SysView)
	// lightRec reads the live weather blend record of the light controller
	// (ok false without one); setLightRec puts a loaded one back.
	lightRec    func() (rendering.WeatherRecord, bool)
	setLightRec func(rendering.WeatherRecord)
	// setMinute restores the time of day of a loaded section 1 (nil headless).
	setMinute func(float32)
	// playBase is the mission play time (B+0x1F1) of a loaded save; the play
	// time keeps accumulating on top of it after 0x41EA60 restarts the clock.
	// totalBase, valid when totalSet, replaces profile.PlayMs + mission time
	// with the loaded B+0x740.
	playBase, totalBase int64
	totalSet            bool
	// controller state of the play session (nil in headless use): the camera
	// pose in degrees, whether the RTS view is active, and the control scheme
	// number the original stores in the controller mode (K 0, J 1, FPS 3).
	camera func() (input.Pose, bool)
	rts    func() bool
	scheme int32
	// ride reads and setRide restores the controller's mounted bytes
	// (ctl+0xC4 MOUNTED, +0xC5 radians, +0xC9 degrees); nil headless.
	ride    func() savecompat.ControllerView
	setRide func(savecompat.ControllerView)
	// throwsOut / throwsIn connect section 12 to the live shots (shot_slots.go);
	// nil headless, where the entity array is saved as loaded.
	throwsOut func() *savecompat.ThrowItemArraySnapshot
	throwsIn  func(*entities.WorldEntities)

	profile   savecompat.ProfileView
	worldSrc  savecompat.WorldSource // test override of the section 3 recipe, nil = synthWorld
	shadow    saveShadow
	textTab   map[string]string
	stopUnits uint8 // B+0x71B stop-unit-process flag (script/UI set, only carried)

	// dropActors removes the visual actors of the play session before a load
	// replaces the unit table; nil in headless use.
	dropActors func()

	// fresh-start derivations (savefresh.go): loaded is set by Load, fresh
	// caches the stage-file entities, roll the session's weather roll.
	loaded bool
	fresh  *freshEntities
	roll   *savecompat.WeatherRoll
	// afterLoad refreshes the play session (hero recno, camera) after a load.
	afterLoad func()
	// preview renders the 512x256 24-bit save preview .BMP of the current
	// view (0x4731E0); nil headless or with no_save_preview_pict.sys.
	preview func() ([]byte, error)
}

// SavePreview renders the save preview picture; ok is false when the session
// writes none.
func (s *saveSession) SavePreview() (bmp []byte, ok bool, err error) {
	if s.preview == nil {
		return nil, false, nil
	}
	bmp, err = s.preview()
	return bmp, err == nil, err
}

// newSaveSession binds the live mission. A nil log or command points are
// replaced by private ones.
func newSaveSession(m *missionScript, log *ui.MsgLog, cmd *rules.CommandPoints) (*saveSession, error) {
	if m == nil || m.world == nil || m.world.Step == nil {
		return nil, errors.New("engine: saving needs a campaign mission")
	}
	if log == nil {
		log = &ui.MsgLog{}
	}
	if cmd == nil {
		cmd = &rules.CommandPoints{}
	}
	mission := m.world.Mission
	if mission == 0 {
		mission = m.world.Step.StepNo
	}
	prof := cloneProfile(m.Carry.profile()) // the campaign profile (carry_over.go)
	return &saveSession{mission: mission, m: m, log: log, cmd: cmd, profile: prof,
		shadow: saveShadow{Light: savecompat.LightView{Words: savecompat.DefaultLightWords}}}, nil
}

// heroesAvailable is B+5 (DAT_00A58F95): the campaign flag, else mission >= 2.
func (s *saveSession) heroesAvailable() bool {
	if c := s.m.Carry; c != nil {
		return c.avail
	}
	return s.mission >= 2
}

// saveText is the text the original stores: a "[0001N]" string of a script is
// resolved through the script's *EX.res table, and bytes of a Windows-1252
// script literal become text (strings that already are UTF-8 stay).
func (s *saveSession) saveText(str string) string {
	if strings.HasPrefix(str, "[") {
		if end := strings.IndexByte(str, ']'); end > 0 {
			if t, ok := s.texts()[str[1:end]]; ok {
				return t
			}
		}
	}
	if !utf8.ValidString(str) {
		return savecompat.DecodeCP1252([]byte(str))
	}
	return str
}

// texts loads the dialogue tables of the step's scripts (<name>EX.res).
func (s *saveSession) texts() map[string]string {
	if s.textTab != nil || s.m.open == nil {
		return s.textTab
	}
	s.textTab = map[string]string{}
	step := s.m.world.Step
	for _, name := range []string{step.ScriptFileName, step.DescriptionFileName} {
		if name == "" {
			continue
		}
		b, err := s.m.open("script/scenario/" + name + "EX.res")
		if err != nil {
			continue
		}
		ents, err := text.ParseDialogue(b)
		if err != nil {
			continue
		}
		for _, e := range ents {
			s.textTab[e.ID] = e.Text
		}
	}
	return s.textTab
}

func (s *saveSession) stageViewOf(w *world.World, sc *gscript.Scenario, ws *gscript.WorldState) savecompat.StageView {
	st := w.Step
	v := savecompat.StageView{
		World: st.WorldFileName, Uni: st.UnitFileName, Script: st.ScriptFileName, Desc: st.DescriptionFileName,
		Obj: st.ObjectiveFileName, Map: st.ObjectiveMapFileName,
		Bits:  [4]uint32{sc.Flags, sc.Event[0], sc.Event[1], sc.Event[2]},
		Value: int32(sc.Stage), Title: s.saveText(ws.ScenarioName), Subtitle: s.saveText(ws.ScenarioDesc),
		TimeLimit: -1, Remaining: -1, Mode: int32(sc.Mode),
	}
	if ws.GameTimeLimit != [2]int{} {
		v.TimeLimit, v.Remaining = int32(ws.GameTimeLimit[0]), int32(ws.GameTimeLimit[1])
	}
	return v
}

// battleView maps the live script/world state to section 4 (B).
func (s *saveSession) battleView() savecompat.BattleView {
	ws, sc := s.m.State(), s.m.driver.VM.State()
	clock := s.m.Clock()
	target := int32(1)
	if r := ws.Misc.StepRequest; r > 0 {
		target = int32(r)
	}
	b := savecompat.BattleView{
		Mission: int32(s.mission), Stage: 1, TargetStage: target,
		HeroesAvailable: s.heroesAvailable(),
		FlagBackup:      sc.FlagBackup,
		Stages:          []savecompat.StageView{s.stageViewOf(s.m.world, sc, ws)},
		StartClock:      uint32(ws.Misc.RealStart),
		PlayMs:          uint32(s.playMs(clock)),
		CitizenKilled:   uint32(ws.CitizenKilled), FCitizenKilled: uint32(ws.Misc.FCitizenKilled), HouseBurnt: uint32(ws.Misc.HouseBurnt),
		GoldCrates: uint32(ws.GoldCratesGot), TotalFood: uint32(ws.TotalFood), FoodCrates: uint32(ws.FoodCratesGot), FoodPicked: uint32(ws.FoodPicked),
		FoodCanBePicked: ws.FoodCanBePicked, ObjMenuOpened: ws.ObjectiveMenuOpen,
		CitizenSaved: uint32(ws.CitizenSaved), ObjCountTime: uint32(ws.ObjectiveCountTime),
		RescueCount: uint32(ws.RescueCount), RescueLimit: uint32(ws.RescueLimit),
		Reputation: int32(ws.Reputation), GeneralCount: int16(ws.Misc.GeneralCount), Challenge: ws.Misc.Challenge,
		Result: uint8(ws.Result), Gold: int32(ws.Gold), DelayBeforeWin: uint32(ws.DelayBeforeWin), WinSince: uint32(ws.WinSince),
		StopUnits:   s.stopUnits,
		TotalPlayMs: uint32(s.totalPlayMs(clock)),
		ListA:       s.m.UniqueGot, ListB: s.m.ArmoryGot, // list A / B are the live unique and armory registries (unique_drop.go, facility_screens.go)
		// B+0x219 / +0x21D / +0x221: the live bribe counters [C i63 Q3.5]
		Bribed: uint32(s.m.Side().Get("bribed_count")), BribedCost: uint32(s.m.Side().Get("bribed_cost")),
		BribedKills: uint32(s.m.Side().Get("bribed_kills")),
	}
	for i := range b.CountTime {
		b.CountTime[i] = uint32(ws.CountTime[i])
	}
	for i, g := range ws.Misc.Generals {
		b.Generals[i] = int16(g)
	}
	for i := 0; i < ws.EndCount; i++ {
		c := ws.EndCond[i]
		b.EndConds = append(b.EndConds, savecompat.EndCondView{Type: uint8(c.Type), Desc: s.saveText(c.Desc), DescSet: c.DescSet,
			Link: s.saveText(c.TerritoryLink), LinkSet: c.TerritoryLink != "", Finish: int16(c.Finish), Para1: int16(c.Para1), Para2: int16(c.Para2), Enabled: int16(c.Enabled),
			Gold: int32(c.GoldAward), Exp: int32(c.ExpAward), Paid: c.Paid})
	}
	return b
}

// applyBattle restores the script-visible part of B into the live state.
func (s *saveSession) applyBattle(b savecompat.BattleView) {
	ws, sc := s.m.State(), s.m.driver.VM.State()
	if len(b.Stages) > 0 && b.Stage >= 1 && int(b.Stage) <= len(b.Stages) {
		st := b.Stages[b.Stage-1]
		*sc = gscript.Scenario{Stage: int(st.Value), Mode: int(st.Mode), Flags: st.Bits[0], Event: [3]uint32{st.Bits[1], st.Bits[2], st.Bits[3]},
			FlagBackup: b.FlagBackup}
		// The subtitle text is lost by the writer bug (only its length is saved),
		// so the live description is kept.
		ws.ScenarioName = st.Title
		ws.GameTimeLimit = [2]int{}
		if st.TimeLimit >= 0 || st.Remaining >= 0 {
			ws.GameTimeLimit = [2]int{int(st.TimeLimit), int(st.Remaining)}
		}
	}
	for i := range ws.EndCond {
		ws.EndCond[i] = gscript.EndCondition{}
	}
	ws.EndCount = len(b.EndConds)
	for i, c := range b.EndConds {
		ws.EndCond[i] = gscript.EndCondition{Type: int(c.Type), Finish: int(c.Finish), Para1: int(c.Para1), Para2: int(c.Para2),
			Enabled: int(c.Enabled), GoldAward: int(c.Gold), ExpAward: int(c.Exp), Paid: c.Paid, DescSet: c.DescSet,
			Desc: c.Desc, TerritoryLink: c.Link}
	}
	ws.Misc.StepRequest = int(b.TargetStage)
	s.m.Side().Set("bribed_count", int(int32(b.Bribed)))
	s.m.Side().Set("bribed_cost", int(int32(b.BribedCost)))
	s.m.Side().Set("bribed_kills", int(int32(b.BribedKills)))
	for i := range ws.CountTime {
		ws.CountTime[i] = int(b.CountTime[i])
	}
	ws.CitizenKilled, ws.Misc.FCitizenKilled, ws.Misc.HouseBurnt = int(b.CitizenKilled), int(b.FCitizenKilled), int(b.HouseBurnt)
	ws.GoldCratesGot, ws.TotalFood, ws.FoodCratesGot, ws.FoodPicked = int(b.GoldCrates), int(b.TotalFood), int(b.FoodCrates), int(b.FoodPicked)
	ws.FoodCanBePicked, ws.ObjectiveMenuOpen = b.FoodCanBePicked, b.ObjMenuOpened
	ws.CitizenSaved, ws.ObjectiveCountTime = int(b.CitizenSaved), int(b.ObjCountTime)
	ws.RescueCount, ws.RescueLimit, ws.Reputation = int(b.RescueCount), int(b.RescueLimit), int(b.Reputation)
	for i, g := range b.Generals {
		ws.Misc.Generals[i] = int(g)
	}
	ws.Misc.GeneralCount, ws.Misc.Challenge = int(b.GeneralCount), b.Challenge
	ws.Result, ws.Gold = int(b.Result), int(b.Gold)
	ws.DelayBeforeWin, ws.WinSince = int(b.DelayBeforeWin), int64(b.WinSince)
	s.m.UniqueGot, s.m.ArmoryGot = append([]uint16(nil), b.ListA...), append([]uint16(nil), b.ListB...)
	if c := s.m.Carry; c != nil {
		c.avail = b.HeroesAvailable // B+5 is DAT_00A58F95 (0x41EA60)
	}
	s.stopUnits = b.StopUnits
	// 0x41EA60: the mission real-time clock restarts at the load.
	ws.Misc.RealStart = s.m.Clock()
}

// ---- places, projectiles ----

func exportPlaces(a *entities.SlotArray[entities.Place], units *entities.SlotArray[entities.Unit]) *savecompat.PlaceArraySnapshot {
	slots, free := a.Snapshot()
	out := &savecompat.PlaceArraySnapshot{Slots: make([]savecompat.PlaceSlot, len(slots)), FreeList: toCompatFreeList(free)}
	for i, e := range slots {
		if !e.Live {
			continue
		}
		raw := e.Value.Raw
		link := e.Value.Extra
		// +0x1DE is a pointer to the linked object. The port flags it on every
		// seeded place without a link target; a link to nothing is not saved.
		if link == 0 || !units.IsLive(int32(link)) {
			putU32(raw[:], 0x1DE, 0)
			link = 0
		}
		p := savecompat.NewPlaceFromRaw(raw)
		p.ZeroStale()
		out.Slots[i] = savecompat.PlaceSlot{Live: true, Place: p, LinkID: int16(link)}
	}
	return out
}

func importPlaces(s *savecompat.PlaceArraySnapshot) *entities.SlotArray[entities.Place] {
	slots := make([]entities.SlotEntry[entities.Place], len(s.Slots))
	for i, sl := range s.Slots {
		if sl.Live {
			slots[i] = entities.SlotEntry[entities.Place]{Live: true, Value: entities.Place{Raw: sl.Place.Raw, Extra: uint16(sl.LinkID)}}
		}
	}
	return entities.RestoreSlotArray(slots, toEntityFreeList(s.FreeList))
}

func exportThrows(a *entities.SlotArray[entities.Projectile]) *savecompat.ThrowItemArraySnapshot {
	slots, free := a.Snapshot()
	out := &savecompat.ThrowItemArraySnapshot{Slots: make([]savecompat.ThrowSlot, len(slots)), FreeList: toCompatFreeList(free)}
	for i, e := range slots {
		if e.Live {
			out.Slots[i] = savecompat.ThrowSlot{Live: true, Item: savecompat.ThrowItem{Raw: e.Value.Raw}}
			out.Slots[i].Item.ZeroStale()
		}
	}
	return out
}

// throwArray is the section 12 source: the live shots when a play session is
// attached, else the entity array.
func (s *saveSession) throwArray(ents *entities.WorldEntities) *savecompat.ThrowItemArraySnapshot {
	if s.throwsOut != nil {
		if t := s.throwsOut(); t != nil {
			return t
		}
	}
	return exportThrows(ents.Projectiles)
}

func importThrows(s *savecompat.ThrowItemArraySnapshot) *entities.SlotArray[entities.Projectile] {
	slots := make([]entities.SlotEntry[entities.Projectile], len(s.Slots))
	for i, sl := range s.Slots {
		if sl.Live {
			slots[i] = entities.SlotEntry[entities.Projectile]{Live: true, Value: entities.Projectile{Raw: sl.Item.Raw}}
		}
	}
	return entities.RestoreSlotArray(slots, toEntityFreeList(s.FreeList))
}

// ---- territories ----

var (
	territoryScale = map[string]uint8{"settlement": 0, "small_camp": 1, "large_camp": 2, "castle": 3, "paris": 4}
	territoryType  = map[string]uint8{"camp": 0, "town": 1, "city": 2, "castle": 3, "church": 4, "forest": 5}
)

const (
	shapeRect, shapeCircle, shapeQuad = 0, 1, 2
)

// territoryFromDef maps a .ter CreateTerritory block to the 0xE0 record
// (0x4F9330, retail checked on S1L1w and S3L1w): bbox = centre then
// coordinate, shapes by area type, radius in coordinate slot 8.
func territoryFromDef(d resources.TerritoryDef, owner int32) savecompat.Territory {
	t := savecompat.Territory{
		SettlementType: territoryScale[strings.ToLower(d.Scale)], Terrain: territoryType[strings.ToLower(d.Type)],
		BBox:  [4]int32{int32(d.Center[0]), int32(d.Center[1]), int32(d.Coordinate[0]), int32(d.Coordinate[1])},
		Owner: owner,
	}
	copy(t.Name[:], savecompat.EncodeCP1252(d.Name))
	copy(t.ScrName[:], d.ScrName)
	if v, ok := d.Flags["DisableBeingAttacked"]; ok && v != "" && v != "0" {
		t.DisableBeingAttacked = 1
	}
	for i, a := range d.Areas {
		if i >= 4 {
			break
		}
		t.ShapeCount++
		switch a.Type {
		case "circle":
			t.ShapeType[i] = shapeCircle
			t.Coord[0][i], t.Coord[1][i], t.Coord[8][i] = int32(a.Center[0]), int32(a.Center[1]), int32(a.Radius)
		case "rectangle":
			t.ShapeType[i] = shapeRect
			if len(a.Points) >= 2 {
				t.Coord[0][i], t.Coord[1][i] = int32(a.Points[0][0]), int32(a.Points[0][1])
				t.Coord[2][i], t.Coord[3][i] = int32(a.Points[1][0]), int32(a.Points[1][1])
			}
		default: // polygon / quadrilateral [C: 0x4F9330 l.171-300]: x0 y0 x1 y1 ... in slots 0..7
			t.ShapeType[i] = shapeQuad
			for k := 0; k < 4 && k < len(a.Points); k++ {
				t.Coord[2*k][i], t.Coord[2*k+1][i] = int32(a.Points[k][0]), int32(a.Points[k][1])
			}
		}
	}
	return t
}

func territoryKey(recno int) string { return "terr:" + strconv.Itoa(recno) + ":nation" }

// territories is section 18: the world's .ter territories with the owner the
// script set (set_territory_nation, kept in the side state).
func (s *saveSession) territories() []savecompat.Territory {
	defs := s.territoryOrder()
	var out []savecompat.Territory
	side := s.m.Side()
	for i, d := range defs {
		owner := int32(world.NationForKingdom(d.Kingdom))
		if v, ok := side.N[territoryKey(i+1)]; ok {
			owner = int32(v)
		}
		out = append(out, territoryFromDef(d, owner))
	}
	return out
}

// TerritoryRecno is 0x4E4B20 for set_territory_nation: the highest recno
// whose record name (+4, the .ter name in Windows-1252) equals name under the
// C-locale _stricmp (0x7C07B0); 0 if none [C dq 0x4E4B20, 0x65F850].
func (m *missionScript) TerritoryRecno(name string) int {
	if m == nil || m.world == nil {
		return 0
	}
	defs := territoryOrderOf(m.world.Territories)
	for i := len(defs) - 1; i >= 0; i-- {
		if stricmp1252(savecompat.EncodeCP1252(defs[i].Name), []byte(name)) {
			return i + 1
		}
	}
	return 0
}

// territoryOrder is the recno order of the territories. The loader (0x547590
// -> 0x4F9330 per CreateTerritory) appends them in file order and then sorts
// the array (0x4E5960 -> 0x5850B0 -> qsort) with 0x4E59D0, which compares the
// names at record +4 with the case-insensitive 0x7C07B0, and renumbers the
// slots 1..n [C]. S3L1 (file Orleans, Bourges, Blois) is saved Blois, Bourges,
// Orleans.
func (s *saveSession) territoryOrder() []resources.TerritoryDef {
	return territoryOrderOf(s.m.world.Territories)
}

func territoryOrderOf(all []resources.TerritoryDef) []resources.TerritoryDef {
	defs := append([]resources.TerritoryDef(nil), all...)
	key := func(d resources.TerritoryDef) string {
		return strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r + 'a' - 'A'
			}
			return r
		}, string(savecompat.EncodeCP1252(d.Name)))
	}
	sort.SliceStable(defs, func(i, j int) bool { return key(defs[i]) < key(defs[j]) })
	return defs
}

// streamBox is the half extent of the box around the hero whose nodes are
// stream-loaded at a mission start (0x41C810: 0x547630 over +-8000).
const streamBox = 8000

// triggers is section 19, the trigger list in post order. After a load it
// starts with the saved list plus the re-stream of the load (Load); otherwise
// with what 0x450EA0 created for the nodes streamed in at the start (the
// mission build passes the stream-in flag 0 and creates none). Then come, in
// post order, the nodes the live stream loaded since (each load posts the
// node's .stg triggers again, a node unload deletes none [C i63 Q3.6]) and
// the pending script-posted GATE triggers (add_gate_trigger). 0x450EA0 posts,
// in node and file order at the node's world offset: TRIGGER_PLAY_SOUND
// (0x800) and TRIGGER_PLAY_AMB_SOUND (0x1000) with the sound id from the
// code, and TRIGGER_PLAY_ANIMATION (0x100) whose id is the modify slot of the
// target item (section 11). The stage records are never consumed: they post
// with start clock 1 and expiry +0x2A = 0, which the expiry test 0x43A530
// never reports (dq 0x43A530, 0x450EA0 l.79-146). Without a live stream
// (headless) the start nodes are the stream box around the hero.
func (s *saveSession) triggers() []savecompat.Trigger {
	slotOf := func(name string) int { return s.freshEntities().slotByName[strings.ToLower(name)] }
	var out []savecompat.Trigger
	switch {
	case s.shadow.TriggersSet:
		out = append(out, s.shadow.Triggers...)
		slotOf = s.loadedItemSlot
	case s.m.streamPosts == nil:
		out = s.streamTriggers(s.streamedStages(), slotOf)
	}
	posts := s.m.streamPosts
	clock := s.m.Clock()
	for i, ev := range s.m.State().Triggers {
		for len(posts) > 0 && posts[0].at <= i {
			out = append(out, s.streamTriggers([]*world.Stage{posts[0].stage}, slotOf)...)
			posts = posts[1:]
		}
		if g, ok := gateTrigger(ev, s.m.State().Main[1], clock); ok {
			out = append(out, g)
		}
	}
	for _, p := range posts {
		out = append(out, s.streamTriggers([]*world.Stage{p.stage}, slotOf)...)
	}
	return out
}

// restreamTriggers are the triggers a load appends to the loaded section 19
// list. 0x41EA60 reads section 19 (0x477E80 -> 0x4735C0 -> 0x485F50, which
// clears the list first) and later streams the nodes around the loaded hero
// in again (0x547630 over +-8000; the reader zeroed node +0x43, so every node
// in the box goes 0 -> 2 -> 0x4329E0 -> 0x4F2F80 -> 0x44E5F0(stg, 1) ->
// 0x450EA0), which posts their .stg triggers once more with no duplicate
// check; a node unload never deletes triggers [C i63 Q3.6; load chain read
// from 0x41EA60 l.95/437, S for the list being untouched in between: the
// 0xA5CCD0 call of 0x470D40 is the empty 0x4EEDF0]. The 0x100 target item is
// found by name among the loaded items (0x49F420: descending, name +0xC) and
// its id is the item's modify slot rec[+2]. Gate triggers are not re-posted:
// the loaded list already holds them.
func (s *saveSession) restreamTriggers() []savecompat.Trigger {
	if s.reseed != nil {
		if u, ok := s.m.ents.Units.Get(int32(s.m.State().Main[1])); ok {
			s.m.streamQuiet = true
			stages, live := s.reseed([3]float32{u.X, u.Y, u.Z})
			s.m.streamQuiet = false
			if live {
				return s.streamTriggers(stages, s.loadedItemSlot)
			}
		}
	}
	return s.streamTriggers(s.streamedStages(), s.loadedItemSlot)
}

// loadedItemSlot is 0x49F420 over the live item array (descending recno,
// case-insensitive name at object +0xC = Raw +0x08): the item's modify slot
// (object +6 = Raw +2), 0 if none.
func (s *saveSession) loadedItemSlot(name string) int {
	items := s.m.ents.Items
	for r := int32(items.Slots()); r >= 1; r-- {
		it, ok := items.Get(r)
		if !ok {
			continue
		}
		if strings.EqualFold(cString(it.Raw[0x08:0x48]), name) {
			return rdI16(it.Raw[:], 2)
		}
	}
	return 0
}

// streamTriggers is 0x450EA0 for every node of stages, in node and .stg file
// order; slotOf resolves the target item of a TRIGGER_PLAY_ANIMATION to its
// modify slot (0: skipped).
func (s *saveSession) streamTriggers(stages []*world.Stage, slotOf func(name string) int) []savecompat.Trigger {
	fsys, w := s.m.fsys, s.m.world
	if fsys == nil || w == nil {
		return nil
	}
	std, err := resources.LoadSTDSet(fsys)
	if err != nil {
		return nil
	}
	var out []savecompat.Trigger
	for _, st := range stages {
		trigs, err := resources.LoadStageTriggers(fsys, path.Join("map", w.MapDir, st.Node.Name+".stg"))
		if err != nil {
			continue
		}
		// 0x450EA0 adds the node's integer offset to x and y only.
		x := func(t resources.StageTrigger) float32 { return t.Pos[0] + float32(int32(st.Origin[0])) }
		y := func(t resources.StageTrigger) float32 { return t.Pos[1] + float32(int32(st.Origin[1])) }
		for _, t := range trigs {
			switch {
			case strings.EqualFold(t.Type, "TRIGGER_PLAY_SOUND"), strings.EqualFold(t.Type, "TRIGGER_PLAY_AMB_SOUND"):
				typ := uint32(savecompat.TriggerSound)
				if strings.EqualFold(t.Type, "TRIGGER_PLAY_AMB_SOUND") {
					typ = savecompat.TriggerAmbSound
				}
				row, ok := std.SoundByCode(strings.TrimSpace(t.Code))
				if !ok {
					continue
				}
				out = append(out, savecompat.NewSoundTrigger(typ, int16(row.ID), x(t), y(t), t.Pos[2], t.Radius))
			case strings.EqualFold(t.Type, "TRIGGER_PLAY_ANIMATION"):
				// Skipped when the item is missing or has no modify slot.
				slot := slotOf(strings.TrimSpace(t.Target))
				if slot == 0 {
					continue
				}
				out = append(out, savecompat.NewAnimTrigger(int16(slot), x(t), y(t), t.Pos[2], t.Radius))
			}
		}
	}
	return out
}

// ---- snapshot ----

// synthInput builds the typed save input from the live state.
func (s *saveSession) synthInput(now time.Time, desc string, auto bool) (savecompat.SynthInput, error) {
	ents := s.m.ents
	snaps := ExportEntitySnapshots(ents)
	ws := s.m.State()
	clock := s.m.Clock()
	if f := s.freshEntities(); f != nil {
		if snaps.Items == nil || s.useFreshItems(ents.Items.LiveCount()) {
			snaps.Items = f.items
		}
		if snaps.Facilities == nil || s.useFreshFacilities(ents.Facilities.LiveCount()) {
			snaps.Facilities = f.facilities
		}
	}
	// Section 10: the live gate and wall state goes into the class tails.
	snaps.Items = exportStructureTails(snaps.Items, s.m.structs)
	// Section 13: the siege engines' crew arrays +0x378 / +0x37C (save_crew.go).
	exportCrew(snaps.Units, s.m.utypes, s.m.Side().Attach)
	kLookup := crewKLookup(s.m.utypes)
	// i64 F5: the live RECRUIT state goes into section 9 on both the fresh and
	// the loaded (exported) facility paths.
	s.m.mirrorRecruitFacilities(snaps.Facilities)
	minute := float32(720)
	if sd := ws.StartDate; sd != [6]int{} {
		minute = float32(sd[3]) // headless: the clock stays at set_game_start_date's minute
	}
	if ws.DayClock {
		minute = ws.DayMinute // the live clock (daytime.go)
	}
	if s.minute != nil {
		minute = s.minute()
	}
	sd := ws.StartDate
	if sd == [6]int{} {
		sd = [6]int{1429, 4, 29}
	}
	// The time of day rolls into the date past 1440 minutes.
	date := time.Date(sd[0], time.Month(sd[1]), sd[2], 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(minute)/1440)
	minute -= float32(int(minute) / 1440 * 1440)
	var flag byte
	if auto {
		flag = 1
	}
	bv := s.battleView()
	in := savecompat.SynthInput{
		Now: now, Local: time.Local, Description: desc, AutoFlag: flag, UnitKLookup: kLookup,
		Calendar: savecompat.NewCalendarView(date.Year(), int(date.Month()), date.Day(), minute, int32(s.playMs(clock)/1000), int32(now.Unix())),
		Sys:      s.sysView(clock),
		Ending:   s.shadow.Ending,
		World:    s.worldSource(),
		Battle:   bv,
		Nations:  snaps.Nations, Facilities: snaps.Facilities, Items: snaps.Items, Units: snaps.Units,
		Places: exportPlaces(ents.Places, ents.Units), Throws: s.throwArray(ents),
		Profile:    s.profile,
		Controller: s.controllerView(),
		Light:      s.lightView(minute, int64(max(0, clock-ws.Misc.RealStart))), Hud: s.objectives(clock),
		Territories: s.territories(), Triggers: s.triggers(),
	}
	in.Messages.CurrentMission = uint32(s.mission)
	for _, e := range s.log.Entries() {
		in.Messages.Entries = append(in.Messages.Entries, savecompat.MsgView{Mission: int16(e.Mission), Kind: e.Kind, Stamp: e.Stamp, Text: e.Text, Portrait: e.Portrait})
	}
	return in, nil
}

// sysView is section 2: the game speed sys+0x44, the saved speed sys+0x48
// (DAT_00A500D0), the running flag sys+0x4A (DAT_00A500D2) and the game clock.
// A pausing interface (the save menu among them) stores __ftol(speed) in
// +0x48, clears +0x4A and sets the speed to 0 (0x42F930) [C g8 Q4.8, i38 2.6],
// so a save made from the menu holds 0 / 1 / 0 (retail joan0000.SAV) and the
// first-frame auto-save 1 / 1 / 1 (both retail auto-saves). The pause is the
// engine's (the script driver's Paused hook, e.Paused in a play session).
// +0x48 is the engine's held speed (Engine.heldSpeed: __ftol of the speed
// in force when the last pause began, 1 before any pause).
func (s *saveSession) sysView(clock int64) savecompat.SysView {
	v := savecompat.SysView{Speed: 1, SavedSpeed: 1, Running: 1, ClockMs: uint32(clock)}
	if s.speed != nil {
		v.Speed = s.speed()
	}
	if s.held != nil {
		v.SavedSpeed = s.held()
	}
	if p := s.m.driver.Paused; p != nil && p() {
		v.Speed, v.Running = 0, 0
	}
	return v
}

// loadSysSpeed applies a loaded section 2: 0x476990 reads the speed +0x44
// and the saved speed +0x48 (DAT_00A500D0) back and forces the running flag
// +0x4A to 1, then 0x41EA60 ends with SetSpeed(1.0) (0x42F930) [C dq 0x476990,
// 0x41EA60 l.478]. The held speed is the saved one until the next pause opens
// from a running game. A pause the port still holds (the load page) resumes at
// 1.0, the speed the load left in force.
func (e *Engine) loadSysSpeed(v savecompat.SysView) {
	e.heldSpeed = v.SavedSpeed
	e.savedSpeed = 1
	if e.Clock.TimeScale != 0 {
		e.Clock.TimeScale = 1
	}
}

// playMs is the mission play time (B+0x1F1): the loaded value plus the real
// time counted since (missionScript.stepRealPlay: real dt every frame, also
// while paused [C i56 Q5]). The clock argument is unused since the counter
// left the game clock.
func (s *saveSession) playMs(_ int64) int64 {
	return s.playBase + s.m.realPlayMs
}

// totalPlayMs is B+0x740: after a load the saved total keeps counting.
func (s *saveSession) totalPlayMs(clock int64) int64 {
	if s.totalSet {
		return s.totalBase + s.m.realPlayMs
	}
	return int64(s.profile.PlayMs) + s.playMs(clock)
}

// lightView is section 16: the light stage in force at the time of day (0x4A5020:
// the last stage of the world .day whose start time is not after the clock, the
// first one before that) with its lights from the .lgt and its scattering from
// the .sca, common tables first, then the special ones. The eight dwords and
// the weather records are the loaded save's, or after a new start those of
// freshLight (.day rain/snow parameters plus the roll, zero weather records for
// a first-frame save).
func (s *saveSession) lightView(minute float32, playMs int64) savecompat.LightView {
	v := s.shadow.Light
	if !s.shadow.LightSet {
		v = s.freshLight(v, playMs)
	} else {
		if w := s.m.wx; w != nil {
			v.Words = w.words() // the live schedule since the load
		}
		if s.lightRec != nil {
			if _, ok := s.lightRec(); ok {
				v.Weather[1] = s.weatherRec() // the live blend since the load
			}
		}
	}
	fsys, w := s.m.fsys, s.m.world
	if fsys == nil || w == nil || w.Day == nil || len(w.Day.Stages) == 0 {
		return v
	}
	name := w.Day.Stages[0].Name
	for _, st := range w.Day.Stages {
		if st.StartTime <= minute {
			name = st.Name
		}
	}
	for _, set := range []string{"common", "special"} {
		lgt, err1 := resources.LoadLGT(fsys, "map/"+set+".lgt")
		sca, err2 := resources.LoadSCA(fsys, "map/"+set+".sca")
		if err1 != nil || err2 != nil {
			continue
		}
		lights, ok1 := lgt.ByStage[name]
		sc, ok2 := sca.ByStage[name]
		if ok1 && ok2 {
			v.Stage = savecompat.LightStageRec(name, lgt.LightNum, lights, sc)
			break
		}
	}
	return v
}

// controllerView is section 15 from the live controller: the main character,
// the command points, the mode (the control scheme, 4 while the RTS view is
// open with the scheme as the previous mode), the mounted bytes +0xC4 /
// +0xC5 / +0xC9, +0xED = 700.0 from the reset and the camera slot of the play
// session.
func (s *saveSession) controllerView() savecompat.ControllerView {
	ws := s.m.State()
	v := savecompat.ControllerView{MainChar: int32(ws.Main[1]), CommandPoints: int32(s.cmd.Cur),
		Mode: s.scheme, RTSDistance: savecompat.ControllerResetRTSDistance}
	if v.Mode == 0 && s.camera == nil {
		v.Mode = 3 // headless: the shipped CONFIG scheme (FPS)
	}
	if s.rts != nil && s.rts() {
		v.PrevMode, v.Mode = v.Mode, controllerModeRTS
	}
	if s.ride != nil {
		r := s.ride()
		v.Mounted, v.RideDesired, v.RideHeading = r.Mounted, r.RideDesired, r.RideHeading
	}
	if s.camera != nil {
		if p, ok := s.camera(); ok {
			const rad = math.Pi / 180
			v.Camera = [10]float32{0, p.X, p.Y, p.Z, p.HDir * rad, p.VDir * rad, p.Roll * rad, p.Dist, 1, 1}
		}
	}
	return v
}

// worldSource is the section 3 hook: the i12 recipe over the .wor and node
// .stg files, unless a test installed its own.
func (s *saveSession) worldSource() savecompat.WorldSource {
	if s.worldSrc != nil {
		return s.worldSrc
	}
	return s.synthWorld
}

// synthWorld derives section 3 from MAP\<dir>\<world>.wor and the header of
// every node's .stg (docs/ghidra/i12-save-world.md §4). Only a missing file
// makes it fail, with savecompat.ErrWorldSynthUnavailable.
func (s *saveSession) synthWorld(name string) (*savecompat.WorldArraySnapshot, error) {
	fsys := s.m.fsys
	if fsys == nil {
		return nil, fmt.Errorf("%w: no game files", savecompat.ErrWorldSynthUnavailable)
	}
	def, err := resources.LoadWorld(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", savecompat.ErrWorldSynthUnavailable, err)
	}
	dir := path.Dir(resources.MapPath(name, ""))
	sp := savecompat.WorldSpec{Name: name, GridX: def.GridX, GridY: def.GridY}
	for _, n := range def.Nodes {
		stg, err := resources.LoadSTG(fsys, path.Join(dir, n.Name))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", savecompat.ErrWorldSynthUnavailable, err)
		}
		sp.Nodes = append(sp.Nodes, savecompat.WorldNodeSpec{Name: n.Name, X: n.X, Y: n.Y,
			Width: float32(n.Width), Length: float32(n.Length), GridX: stg.GridX, GridY: stg.GridY,
			Sectors: len(stg.Sectors) + stg.Waters})
	}
	return savecompat.SynthesizeWorldSection(sp)
}

// SaveBytes writes the current state as .SAV bytes; it fails with
// savecompat.ErrWorldSynthUnavailable only when the world's files are missing.
func (s *saveSession) SaveBytes(now time.Time, desc string, auto bool) ([]byte, error) {
	in, err := s.synthInput(now, desc, auto)
	if err != nil {
		return nil, err
	}
	// The writer's gap report: stage records a fresh section 9 / 10 could
	// not synthesize (classes or facilities without a decoded layout).
	if f := s.fresh; f != nil && len(f.Skipped) > 0 && s.m.log != nil {
		s.m.log.Debug("save: stage records not synthesized", "count", len(f.Skipped), "skipped", f.Skipped)
	}
	return savecompat.SynthesizeSAV(in)
}

// ---- load ----

// loadReport is what a load observed, for tests and the log.
type loadReport struct {
	EndCountBefore, EndCountAfter int
	Units, Items                  int
}

// Load restores a parsed save into the running mission.
func (s *saveSession) Load(sf *savecompat.SAVFile) (loadReport, error) {
	var rep loadReport
	bt := sf.Sections[3].Battle
	if bt == nil || sf.Sections[12].Units == nil || sf.Sections[9].Items == nil {
		return rep, errors.New("engine: the save lacks sections 4, 10 or 13")
	}
	bv := savecompat.ViewFromBattle(bt)
	if int(bv.Mission) != s.mission {
		return rep, fmt.Errorf("%w (save: mission %d, running: mission %d)", ErrSaveMission, bv.Mission, s.mission)
	}
	if bv.Stage >= 1 && int(bv.Stage) <= len(bv.Stages) {
		if st := bv.Stages[bv.Stage-1]; !strings.EqualFold(st.Script, s.m.world.Step.ScriptFileName) {
			return rep, fmt.Errorf("%w: script %q, running %q", ErrSaveMission, st.Script, s.m.world.Step.ScriptFileName)
		}
	}
	m := s.m
	s.loaded = true
	// clear + read: the entity arrays replace the live ones in place so every
	// holder of the pointer (host, AI, combat) sees the loaded world.
	old := map[int32]bool{}
	m.ents.Units.ForEachLive(func(r int32, _ *entities.Unit) { old[r] = true })
	if s.dropActors != nil {
		s.dropActors()
	}
	// Section 10 reader 0x4820D0: gate and wall tails with their fix-ups.
	restoreStructureTails(sf.Sections[9].Items, s.m.structs)
	// The load deletes and re-reads every unit and item, so the models and
	// physics bodies are rebuilt asleep (0x41EA60) and the structures' show
	// path re-applies the walk-mesh blockers (0x48C670, 0x4289B0, 0x4386B0):
	// structure.Set.Reshow, with one room relabel per mesh.
	if m.structs != nil {
		batchNavStates(m.world, m.structs.Reshow)
	}
	loaded := ImportEntitySnapshots(EntitySnapshots{Nations: sf.Sections[6].Nations, Facilities: sf.Sections[8].Facilities,
		Items: sf.Sections[9].Items, Units: sf.Sections[12].Units})
	if p := sf.Sections[7].Places; p != nil {
		loaded.Places = importPlaces(p)
	}
	// 0x47DE30 re-allocates the crew arrays of every siege engine from the
	// save (save_crew.go); the running game's arrays go with its units.
	m.Side().Attach = importCrew(sf.Sections[12].Units, m.utypes)
	if t := sf.Sections[11].Throws; t != nil {
		loaded.Projectiles = importThrows(t)
	}
	loaded.Difficulty = m.ents.Difficulty
	*m.ents = *loaded
	m.floorAfterLoad()
	if s.throwsIn != nil {
		s.throwsIn(m.ents) // section 12 records become the live shots (shot_slots.go)
	}
	m.synced = nil
	rep.Units, rep.Items = m.ents.Units.LiveCount(), m.ents.Items.LiveCount()
	clear(m.changes)
	hero := int32(0)
	if c := sf.Sections[14].FixedRecs; len(c) > 0 {
		hero = savecompat.ViewFromController(c).MainChar
	}
	m.ents.Units.ForEachLive(func(r int32, _ *entities.Unit) { old[r] = true })
	for r := range old {
		m.changes[r] = r != hero // the controlled actor is only "moved", never recreated
	}

	// Section 2 (reader 0x476990): speed +0x44, saved speed +0x48, running
	// +0x4A (forced 1) and the clock +0x32 are read back; 0x41EA60 then calls
	// SetSpeed(1.0) (0x42F930), so the game runs at 1 with the saved +0x48 held
	// for the next pause to overwrite. [PORT] the clock +0x32 is not restored:
	// the engine clock is monotonic.
	if r := sf.Sections[1].FixedRecs; len(r) == 4 && len(r[0]) >= 4 && len(r[1]) >= 2 && len(r[2]) >= 1 && len(r[3]) >= 4 {
		if s.loadSys != nil {
			s.loadSys(savecompat.ViewFromSys(r))
		}
	}
	// Section 1: the calendar (date and time of day) is restored.
	if cal := sf.Sections[0].FixedRecs; len(cal) == 1 && len(cal[0]) >= 0x50 {
		c := savecompat.ViewFromCalendar(cal[0])
		if c.Year != 0 {
			ws := m.State()
			ws.StartDate[0], ws.StartDate[1], ws.StartDate[2] = int(c.Year), int(c.Month), int(c.Day)
			ws.StartDate[3] = int(c.Minutes)
			ws.DayMinute, ws.DayClock = c.Minutes, true
			if s.setMinute != nil {
				s.setMinute(c.Minutes)
			}
		}
	}
	s.playBase, s.totalBase, s.totalSet = int64(bv.PlayMs), int64(bv.TotalPlayMs), true
	m.realPlayMs = 0 // counted again from the load

	// 0x41EA60 clears the controller and the cut-scene object before reading:
	// nothing transient of the live game may stall the restarted script.
	ws := m.State()
	resetTransient(ws)
	// scenario state, objectives, counters; the main hero comes from section 15.
	s.applyBattle(bv)
	ws.Main[1] = int(hero)
	m.main, m.playHero = int(hero), hero
	if c := sf.Sections[14].FixedRecs; len(c) > 0 {
		cv := savecompat.ViewFromController(c)
		s.cmd.Cur = int(cv.CommandPoints)
		// 0x41EA60: the reset 0x42DE70 -> 0x43C500 clears ctl+0xC4 before the
		// read, then section 15 (0x485930) copies the saved controller back,
		// MOUNTED and the ride headings included; the unit section restores
		// the hero's +0x1E2 on its own.
		if s.setRide != nil {
			s.setRide(cv)
		}
	}

	// message log, profile, territory owners, shadows.
	if msgs := sf.Sections[19].Messages; msgs != nil {
		var recs []ui.LogEntry
		for _, e := range savecompat.ViewFromMessageLog(msgs).Entries {
			recs = append(recs, ui.LogEntry{Mission: int(e.Mission), Kind: e.Kind, Stamp: e.Stamp, Text: e.Text, Portrait: e.Portrait})
		}
		s.log.Restore(recs)
	}
	if pr := sf.Sections[13].Profiles; pr != nil {
		if v, ok := savecompat.ViewFromProfile(pr); ok {
			s.profile = v
			if c := s.m.Carry; c != nil {
				c.prof = cloneProfile(v) // the loaded profile is the campaign's from now on
			}
		}
	}
	if t := sf.Sections[17].Territory; t != nil {
		defs := s.territoryOrder()
		for i, rec := range t.Recs {
			if i < len(defs) {
				// always set: a stale override of the running game must not
				// survive a load whose owner equals the world default.
				m.Side().Set(territoryKey(i+1), int(rec.Owner))
			}
		}
	}
	if s.m.streamPosts != nil {
		// 0x485F50 clears the trigger list before reading section 19: the
		// node loads of the running game no longer count.
		s.m.streamPosts = []streamPost{}
	}
	if t := sf.Sections[18].Triggers; t != nil {
		s.shadow.Triggers, s.shadow.TriggersSet = append([]savecompat.Trigger(nil), t.Recs...), true
		// 0x41EA60 -> 0x547630: the re-stream around the loaded hero appends
		// the streamed nodes' .stg triggers again. With a live stream the
		// nodes are re-streamed here too, so its next frame finds them loaded
		// and posts nothing more.
		s.shadow.Triggers = append(s.shadow.Triggers, s.restreamTriggers()...)
	}
	if l := sf.Sections[15].FixedRecs; len(l) == 11 {
		s.shadow.LightSet = true
		s.shadow.Light = savecompat.LightView{Stage: l[8], Weather: [2][]byte{l[9], l[10]}}
		for i := 0; i < 8; i++ {
			s.shadow.Light.Words[i] = binaryLE32(l[i])
		}
		// 0x41EA60: the start minutes are kept, the remaining minutes and the
		// flags cleared, so a mid-rain save rains again from the first tick
		// with a fresh duration (weather_sched.go) [C i63 Q2.11].
		if w := s.m.weather(); w != nil {
			w.fromWords(s.shadow.Light.Words)
		}
		// 0x41EA60 copies the saved weather record (light +0x32C) back.
		if s.setLightRec != nil {
			s.setLightRec(rendering.WeatherRecord(savecompat.WeatherBlendOf(l[10])))
		}
	}
	if h := sf.Sections[16].FixedRecs; len(h) == 9 {
		copy(s.shadow.Hud.Recs[:], h)
		s.shadow.HudSet = true
	}
	if e := sf.Sections[4].FixedRecs; len(e) == 1 {
		s.shadow.Ending = binaryLE32(e[0])
	}

	// 0x41EA60: the step's _des script runs once over the restored scenario
	// state (its stage guard is false now) and the main VM is rebuilt without
	// running it; init{} runs on the next tick.
	rep.EndCountBefore = ws.EndCount
	if err := m.rerunDescription(m.driver.VM.State()); err != nil {
		return rep, err
	}
	rep.EndCountAfter = ws.EndCount
	m.driver.VM.Reload()
	m.failure = nil
	if s.afterLoad != nil {
		s.afterLoad()
	}
	return rep, nil
}

// resetTransient clears the cut-scene, the modal interfaces and the queued
// UI/camera requests; none of them has a saved form.
func resetTransient(ws *gscript.WorldState) {
	ws.Cut = gscript.CutScene{}
	ws.Buy, ws.Brief, ws.Letter = gscript.Modal{}, gscript.Modal{}, gscript.Modal{}
	ws.BuyShop, ws.BuySeller, ws.LetterItem = 0, 0, 0
	ws.TitleUntil = 0
	ws.Dialogs, ws.Attention, ws.Camera, ws.Events = nil, nil, nil, nil
	ws.Triggers, ws.HUDText, ws.Saves = nil, nil, nil
	// 0x41EA60 -> 0x70E1D0 re-initialises the minimap object 0xA4F381: the
	// 30 way point flags +0x46 and the ten vision-area slot flags +0x2F8 are
	// cleared and no section stores them [C dq 0x70E1D0 l.30-44, 0x41EA60
	// dis 0x41F777].
	ws.WayPoints, ws.Vision = map[int]gscript.WayPoint{}, map[int]gscript.VisionArea{}
}

func binaryLE32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// rerunDescription runs the _des script of the step once, like the loader.
func (m *missionScript) rerunDescription(state *gscript.Scenario) error {
	step := m.world.Step
	if step == nil || step.DescriptionFileName == "" || m.open == nil {
		return nil
	}
	des, err := gscript.Load(gscript.ScenarioPath(step.DescriptionFileName), fscript.Opener(m.open))
	if err != nil {
		return err
	}
	cfg := gscript.Config{Host: m, Seed: m.seed, Log: m.log, State: state}
	for _, f := range m.cfgs {
		f(&cfg)
	}
	dvm := gscript.New(des, cfg)
	dvm.Tick()
	if dvm.Err != nil {
		return fmt.Errorf("description script %q: %w", step.DescriptionFileName, dvm.Err)
	}
	return nil
}
