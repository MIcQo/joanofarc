package script

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	fscript "joanofarc/internal/format/script"
)

// Scenario/world built-ins (M8b part B): stage objectives (end conditions),
// timers, economy, dialogs, cut scenes, UI requests and minimap requests.
// Handlers live in the dispatcher 0x649920 (ids = table ids); every handler
// below cites its wrapper address. Systems the engine does not have yet (dialog
// UI, audio, camera, economy screens) are recorded as script-visible state in
// WorldState; future subsystems consume it through the accessors, and WAIT
// predicates read the same state with the deterministic completion rules
// documented on the constants below.

// Deterministic completion rules (the original waits on UI/animation state
// that the port does not have; these ms values are the port's own, [H]).
const (
	// CutMoveMs is how long a moving cut-scene camera state (1 and 3) lasts
	// before it settles in state 2; CutFadeMs is the end (fade-out) phase.
	CutMoveMs = 1000
	CutFadeMs = 500
	// CameraPathMs is the duration of a start_cut_scene_camera path (the
	// original plays a named path asset of unknown length).
	CameraPathMs = 3000
	// ModalMs is how long the buy / brief / letter interfaces stay open when no
	// player closes them (the original waits for input).
	ModalMs = 3000
	// DialogMinMs and DialogMsPerChar give a dialog's display time. The
	// original runs for the voice-over length (0x63B830 compares an elapsed
	// counter against a sound-length callback); text length is the stand-in.
	DialogMinMs     = 2000
	DialogMsPerChar = 60
	// AttentionMs is the on-screen time of attention_call_message texts.
	AttentionMs = 5000
	// MaxEndConditions is the capacity of the end-condition table (0x471E20).
	MaxEndConditions = 40
)

// EndCondition is one 0x1A byte record at 0xA5929B + (idx-1)*0x1A (0x65A390,
// 0x65A4A0, 0x65A6A0, 0x65A720, 0x65A810) plus the two strings of end_con.cpp
// (0x467300, 0x467390).
type EndCondition struct {
	Type          int    // +0x00 byte (set_end_condition_type)
	Finish        int    // +0x09 short: 0 NORMAL, 1 WIN, 2 LOSE
	Para1         int    // +0x0B short
	Para2         int    // +0x0D short (set_end_condition_para2)
	Enabled       int    // +0x0F short
	GoldAward     int    // +0x11 int
	ExpAward      int    // +0x15 int (set_end_condition_experience_award)
	Paid          bool   // +0x19: reward paid (0x471620)
	DescSet       bool   // +0x01 int: description pointer non-null ("active", 0x467300)
	Desc          string // set_end_condition_des / _2
	TerritoryLink string // set_end_condition_territory_link
}

// Dialog is one entry of the dialog manager (0x63CDC0).
type Dialog struct {
	ID      int
	Unit    int
	Text    string
	Voice   string
	Start   int64
	End     int64 // display ends here unless skipped or closed
	Choices []string
	Choice  int // 1-based selected choice, 0 = none yet
	HasRect bool
	Rect    [4]int
}

// CameraCmd is one camera/cut-scene command for the camera subsystem.
type CameraCmd struct {
	Clock int64
	Name  string
	Args  []string
}

// UIEvent is a UI/sound request for the future UI subsystem.
type UIEvent struct {
	Clock int64
	Kind  string
	Text  string
	Args  []int
}

// AttentionMsg is an attention_call_message on screen until Until.
type AttentionMsg struct {
	ID    int
	Text  string
	Until int64
}

// CutScene is the cut-scene record behind the existing core predicates.
type CutScene struct {
	Active    bool  // ctl+0x744 (0x4725F0)
	Busy      bool  // cutsceneObj+4
	State     int   // cutsceneObj+0xF (0 none, 1/3 moving, 2 settled, 4/8 ending, 7 black)
	Until     int64 // when a moving/ending state settles
	Skip      bool  // DAT_A5D3C0
	Aux       bool  // DAT_A5D3BF
	CameraEnd int64 // start_cut_scene_camera path end
}

// UnitFlags is per-unit state written by scripts (unit record +0x2E5..+0x2EB,
// +0x2F, 0x215 state).
type UnitFlags struct {
	CanInteract int
	Stage       int
	CanBribe    int
	NoControl   bool
	Prisoner    int
	Idle        int // number of set_idle requests
}

// GateState is gate/wall flags (0x6525F0, 0x652520, 0x650F40).
type GateState struct {
	Invincible int
	NeedKey    int
	Open       int // +0xD1 (gate_open); nothing in the scripts writes it
}

// Facility is a barrack/workshop record as scripts see it.
type Facility struct {
	Captured     bool
	RecruitLevel int
	Parking      int
	Spawned      int
	Members      [][5]int // facility_barrack_add_member (id, a, b, c ... as passed)
	Recruit      [3]int   // barrack_set_recruit_list (spawn, a, b) / workshop (id)
}

// WayPoint is a minimap way point request.
type WayPoint struct {
	X, Y, Z float64
	A, B    int
	Unit    int
	Follow  bool
}

// VisionArea is a minimap vision area request.
type VisionArea struct {
	Kind   string
	Coords []float64
}

// WorldState is the script-visible world state of the scenario built-ins.
// Fields are plain data so a test can digest it; timers are in ms.
type WorldState struct {
	EndCond  [MaxEndConditions]EndCondition
	EndCount int // 0x471E20: new records go at EndCount, ids are 1-based

	CountTime [3]int // 0xA59171/75/79, ms, advanced by AdvanceTimers

	Gold, Reputation, TotalFood               int
	GoldCratesGot, FoodCratesGot, FoodPicked  int
	FoodCanBePicked                           bool
	CitizenSaved, CitizenKilled               int
	RescueCount, RescueLimit                  int
	KillLimit, KillLimit2, ObjectiveCountTime int
	GameTimeLimit                             [2]int
	Result                                    int   // battle+0x308 (0xA59298): 0 running, 1 won, 2 lost
	WinSince                                  int64 // battle+0x73C: clock when all goals first held (0 = not)
	MissionOver                               bool  // 0x6E7900 ran (mission-win sequence started)
	GoldPaid, XPPaid                          int   // totals of the end-condition rewards paid
	StartDate                                 [6]int
	Fog                                       int
	DelayBeforeWin                            int
	EndCutSceneType                           int
	CharMoveDetectBlock                       bool
	ScenarioName, ScenarioDesc                string
	MusicSideEnv                              bool
	Main                                      [3]int // set_main_character (1 = player hero, 2 = second)
	Ending                                    int    // show_ending, -1 none
	GameOverMsg                               string
	InGame                                    bool
	LetterReadOnce                            bool
	ObjectiveMenuOpen                         bool
	ObjectivesShown                           int
	PartInterface                             int
	KillIface                                 [2]int // start_kill_interface(_2): 0 closed, else arg+1
	GoldRealConverted                         bool

	MinimapRotation int
	MinimapGold     int
	Icons           map[string]int
	WayPoints       map[int]WayPoint
	Vision          map[int]VisionArea

	Units      map[int]UnitFlags
	Gates      map[int]GateState
	Walls      map[int]int
	Facilities map[int]Facility
	Names      map[string]int // facility name -> recno, filled by the engine
	Recruit    map[string]int // recruit list code -> id, allocated on first request
	Formation  map[int][4]float64
	Triggers   []UIEvent // add_gate_trigger
	HUDText    []UIEvent
	Saves      []UIEvent

	Dialogs    []Dialog
	NextDialog int
	Attention  []AttentionMsg
	NextMsg    int
	Camera     []CameraCmd
	Events     []UIEvent
	KeyNames   map[string]string // get_key_string overrides (action name -> key label)
	Texts      map[string]string // localised text by raw string (text-id prelude), nil = raw

	Cut  CutScene
	Misc MiscState // part C built-ins (builtins_m8b.go)
	// WallHP is set_wall_hp: the int at +0xC6 of the wall object, by item recno.
	WallHP map[int]int

	// Modal UI open until these battle-clock times (0 = never opened).
	BuyUntil, TitleUntil, BriefUntil, LetterUntil int64
}

// NewWorldState returns an empty world state (in-game, no ending, no dialogs).
func NewWorldState() *WorldState {
	return &WorldState{
		Ending: -1, InGame: true,
		Icons: map[string]int{}, WayPoints: map[int]WayPoint{}, Vision: map[int]VisionArea{},
		Units: map[int]UnitFlags{}, Gates: map[int]GateState{}, Walls: map[int]int{},
		Facilities: map[int]Facility{}, Names: map[string]int{}, Recruit: map[string]int{},
		Formation: map[int][4]float64{}, KeyNames: map[string]string{}, WallHP: map[int]int{},
	}
}

// Digest is a deterministic fingerprint of the whole state.
func (w *WorldState) Digest() string {
	s := sha256.Sum256([]byte(fmt.Sprintf("%+v", *w)))
	return hex.EncodeToString(s[:8])
}

// AdvanceTimers adds dt ms to the three scenario count timers (the original
// never writes them outside the resets, so the port counts game time, [H]).
func (w *WorldState) AdvanceTimers(dt int) {
	for i := range w.CountTime {
		w.CountTime[i] += dt
	}
	w.tickTimeLimit(dt)
}

// DrainCamera returns and clears the camera command queue.
func (w *WorldState) DrainCamera() []CameraCmd { c := w.Camera; w.Camera = nil; return c }

// DrainEvents returns and clears the UI/sound request queue.
func (w *WorldState) DrainEvents() []UIEvent { e := w.Events; w.Events = nil; return e }

// SkipCutscene sets the skip flag; every cut-scene wait completes at once.
func (w *WorldState) SkipCutscene(on bool) { w.Cut.Skip = on }

func (w *WorldState) event(now int64, kind, text string, args ...int) {
	w.Events = append(w.Events, UIEvent{Clock: now, Kind: kind, Text: text, Args: args})
}

// resolve settles timed cut-scene transitions at time now.
func (w *WorldState) resolve(now int64) {
	c := &w.Cut
	if !c.Busy {
		return
	}
	if c.Skip && c.State != 7 {
		if c.State == 4 || c.State == 8 {
			*c = CutScene{Skip: c.Skip, Aux: c.Aux, CameraEnd: c.CameraEnd}
			return
		}
		if c.State == 1 || c.State == 3 {
			c.State = 2
		}
	}
	if (c.State == 1 || c.State == 3) && now >= c.Until {
		c.State = 2
	}
	if (c.State == 4 || c.State == 8) && now >= c.Until {
		*c = CutScene{Skip: c.Skip, Aux: c.Aux, CameraEnd: c.CameraEnd}
	}
}

// CutStateAt is the cut-scene state byte (0x65AFB0).
func (w *WorldState) CutStateAt(now int64) int { w.resolve(now); return w.Cut.State }

// startCut is 0x6CB9E0/0x6CAD50: refused while a cut scene runs; move=false
// settles in state 2 at once, move=true runs the camera track first.
func (w *WorldState) startCut(now int64, move bool) bool {
	w.resolve(now)
	if w.Cut.Busy {
		return false
	}
	w.Cut.Busy, w.Cut.Active = true, true
	if move {
		w.Cut.State, w.Cut.Until = 1, now+CutMoveMs
	} else {
		w.Cut.State = 2
	}
	return true
}

// endCut is 0x6CC6A0: needs a running cut scene; it fades out (state 8) and
// clears when the fade ends.
func (w *WorldState) endCut(now int64) bool {
	w.resolve(now)
	if !w.Cut.Busy {
		return false
	}
	w.Cut.State, w.Cut.Until = 8, now+CutFadeMs
	return true
}

func (w *WorldState) dialogsDone(now int64) bool {
	for _, d := range w.Dialogs {
		if now < d.End && !w.Cut.Skip {
			return false
		}
	}
	return true
}

func (w *WorldState) pruneDialogs(now int64) {
	k := w.Dialogs[:0]
	for _, d := range w.Dialogs {
		if now < d.End {
			k = append(k, d)
		}
	}
	w.Dialogs = k
}

// WorldAPI gives the built-ins their state. BaseHost allocates one; an engine
// host returns its own so other subsystems can read it.
type WorldAPI interface {
	World() *WorldState
}

// World is the BaseHost default: a lazily created state.
func (h *BaseHost) World() *WorldState {
	if h.world == nil {
		h.world = NewWorldState()
	}
	return h.world
}

// WorldUnitInfo is an optional Host extension for the few world built-ins that
// read unit data; hosts without it answer 0.
type WorldUnitInfo interface {
	WorldUnitPos(u int) (x, y, z float64, ok bool)
	WorldUnitDead(u int) bool
	WorldUnitDanger(u int) bool
	WorldSetIdle(u int)
}

func (w *WorldState) unit(u int) UnitFlags { return w.Units[u] }

// formatString is the 0x5A31E0 positional format: %N<conv> (N 1..9, optional
// ",width"), %% for a percent sign.
func formatString(f string, args []Value) string {
	var b strings.Builder
	for i := 0; i < len(f); i++ {
		if f[i] != '%' {
			b.WriteByte(f[i])
			continue
		}
		if i+1 < len(f) && f[i+1] == '%' {
			b.WriteByte('%')
			i++
			continue
		}
		j := i + 1
		n := 0
		for j < len(f) && f[j] >= '0' && f[j] <= '9' {
			n = n*10 + int(f[j]-'0')
			j++
		}
		if j == i+1 || j >= len(f) {
			b.WriteByte('%')
			continue
		}
		if f[j] == ',' {
			j++
			for j < len(f) && f[j] >= '0' && f[j] <= '9' {
				j++
			}
		}
		if j >= len(f) {
			break
		}
		if n >= 1 && n <= len(args) {
			b.WriteString(args[n-1].AsString())
		}
		i = j
	}
	return b.String()
}

var keyActions = map[string]bool{
	"A_ATTACK": true, "B_ATTACK": true, "DEFEND": true, "ARROW_SHOOTING": true, "INTERACT": true,
	"RIDE": true, "CHARACTER_INTERFACE": true, "DOWN_ATTACK": true, "USE_HEAL_ITEM": true,
	"COMBO_INTERFACE": true, "SWITCH_CHARACTER": true, "FORWARD": true, "BACKWARD": true,
	"TURN_LEFT": true, "TURN_RIGHT": true, "SHIFT_LEFT": true, "SHIFT_RIGHT": true, "SHIFT": true,
	"SHIFT_CAMERA": true, "ZOOM_IN": true, "ZOOM_OUT": true, "ENERGY_ATTACK": true,
	"SWITCH_JOAN": true, "SWITCH_JEAN": true, "SWITCH_LA_HIRE": true, "RTS_MODE": true,
}

func ftol(f float64) int { return int(int32(math.Trunc(f))) }

// registerWorld adds the world built-ins and their WAIT predicates.
func registerWorld(r Registry, p Predicates) {
	ws := func(c *Ctx) *WorldState { return c.Host.World() }
	now := func(c *Ctx) int64 { return c.Host.Clock() }
	ret1 := func(name string, f func(c *Ctx, a Args, w *WorldState)) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) { f(c, a, ws(c)); return Int(1), nil })
	}
	get := func(name string, f func(w *WorldState) int) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) { return Int(f(ws(c))), nil })
	}
	// ec returns the end-condition record of a 1-based id; the original does
	// not range-check, the port ignores ids outside 1..40.
	ec := func(w *WorldState, id int) *EndCondition {
		if id < 1 || id > MaxEndConditions {
			return &EndCondition{}
		}
		return &w.EndCond[id-1]
	}

	// ---- end conditions (objectives) ----
	r.reg("add_end_condition", func(c *Ctx, a Args) (Value, error) { // 0x65A350 -> 0x471E20
		w := ws(c)
		if w.EndCount >= MaxEndConditions {
			return Int(0), nil
		}
		w.EndCond[w.EndCount] = EndCondition{Enabled: 1}
		w.EndCount++
		return Int(w.EndCount), nil
	})
	ret1("set_end_condition_type", func(c *Ctx, a Args, w *WorldState) { ec(w, a.Int(0)).Type = a.Int(1) & 0xFF }) // 0x65A390
	r.reg("set_end_condition_enabled", func(c *Ctx, a Args) (Value, error) {                                       // 0x65A720
		w, e, v := ws(c), ec(ws(c), a.Int(0)), int(int16(a.Int(1)))
		if e.Enabled == 0 && v != 0 {
			w.event(now(c), "OBJECTIVE_ADD", "", a.Int(0))
		}
		if e.Enabled != v {
			e.Enabled = v
			w.event(now(c), map[bool]string{true: "OBJECTIVE_HIDE", false: "OBJECTIVE_SHOW"}[v == 0], "", a.Int(0))
		}
		return Int(1), nil
	})
	r.reg("get_end_condition_enabled", func(c *Ctx, a Args) (Value, error) { return Int(ec(ws(c), a.Int(0)).Enabled), nil }) // 0x65A7E0
	r.reg("get_end_condition_finish", func(c *Ctx, a Args) (Value, error) { return Int(ec(ws(c), a.Int(0)).Finish), nil })   // 0x65A670
	r.reg("set_end_condition_finish", func(c *Ctx, a Args) (Value, error) {                                                  // 0x65A4A0
		w, e, s := ws(c), ec(ws(c), a.Int(0)), a.Str(1)
		switch {
		case s == "WIN" && e.Finish != 1:
			e.Finish = 1
			w.event(now(c), "OBJECTIVE_FINISH", "", a.Int(0))
		case s == "LOSE" && e.Finish != 2:
			e.Finish = 2
			w.event(now(c), "OBJECTIVE_LOSE", "", a.Int(0))
		case s == "NORMAL" && e.Finish != 0:
			e.Finish = 0
			w.event(now(c), "OBJECTIVE_SHOW", "", a.Int(0))
		}
		return Int(1), nil
	})
	ret1("set_end_condition_des", func(c *Ctx, a Args, w *WorldState) { e := ec(w, a.Int(0)); e.Desc, e.DescSet = a.Str(1), true }) // 0x65A3C0 -> 0x467300
	ret1("set_end_condition_des_2", func(c *Ctx, a Args, w *WorldState) {                                                           // 0x65A400
		e := ec(w, a.Int(0))
		e.Desc, e.DescSet = a.Str(1), true
		w.event(now(c), "OBJECTIVE_UPDATE", a.Str(1), a.Int(0))
	})
	ret1("set_end_condition_para1", func(c *Ctx, a Args, w *WorldState) { ec(w, a.Int(0)).Para1 = int(int16(a.Int(1))) }) // 0x65A6A0
	ret1("set_end_condition_para2", func(c *Ctx, a Args, w *WorldState) { ec(w, a.Int(0)).Para2 = int(int16(a.Int(1))) }) // 0x65A6E0
	ret1("set_end_condition_territory_link", func(c *Ctx, a Args, w *WorldState) { ec(w, a.Int(0)).TerritoryLink = a.Str(1) })
	r.reg("set_end_condition_gold_award", func(c *Ctx, a Args) (Value, error) { // 0x65A810 returns the amount
		ec(ws(c), a.Int(0)).GoldAward = a.Int(1)
		return Int(a.Int(1)), nil
	})
	ret1("show_objective", func(c *Ctx, a Args, w *WorldState) { // 0x653970 -> 0x707CE0
		w.ObjectivesShown++
		w.event(now(c), "SHOW_OBJECTIVE", "")
	})
	get("is_objective_menu_opened_in_scenario", func(w *WorldState) int { return b2i(w.ObjectiveMenuOpen) }) // 0x65FBD0
	set := func(name string, f func(w *WorldState, v int)) {
		ret1(name, func(c *Ctx, a Args, w *WorldState) { f(w, a.Int(0)) })
	}

	// ---- timers, counters, economy ----
	for i, suf := range []string{"", "_2", "_3"} {
		i := i
		ret1("set_scenario_count_time"+suf, func(c *Ctx, a Args, w *WorldState) { w.CountTime[i] = 0 }) // 0x659910/60/B0
		get("get_scenario_count_time"+suf, func(w *WorldState) int { return w.CountTime[i] })           // 0x659940/90/E0
	}
	set("set_objective_count_time", func(w *WorldState, v int) { w.ObjectiveCountTime = v })
	set("add_gold", func(w *WorldState, v int) { w.Gold += v }) // 0x65C220
	set("add_reputation", func(w *WorldState, v int) { w.Reputation += v })
	set("set_reputation", func(w *WorldState, v int) { w.Reputation = v })
	get("get_reputation", func(w *WorldState) int { return w.Reputation })
	set("set_total_food", func(w *WorldState, v int) { w.TotalFood = v })
	get("get_total_food", func(w *WorldState) int { return w.TotalFood })
	get("get_gold_crates_get", func(w *WorldState) int { return w.GoldCratesGot })
	get("get_food_crates_get", func(w *WorldState) int { return w.FoodCratesGot })
	get("get_food_picked_up", func(w *WorldState) int { return w.FoodPicked })
	set("set_food_can_be_picked", func(w *WorldState, v int) { w.FoodCanBePicked = v&0xFF != 0 })
	ret1("set_citizen_saved", func(c *Ctx, a Args, w *WorldState) { w.CitizenSaved = 0 })         // 0x659D60 resets
	ret1("set_citizen_killed_count", func(c *Ctx, a Args, w *WorldState) { w.CitizenKilled = 0 }) // 0x659AE0 resets
	get("get_citizen_saved", func(w *WorldState) int { return w.CitizenSaved })
	get("get_citizen_killed_count", func(w *WorldState) int { return w.CitizenKilled })
	r.reg("increase_citizen_saved", func(c *Ctx, a Args) (Value, error) { // 0x659DB0 returns the old value
		w := ws(c)
		old := w.CitizenSaved
		w.CitizenSaved++
		return Int(old), nil
	})
	set("set_scenario_rescue_count", func(w *WorldState, v int) { w.RescueCount = v })
	set("set_scenario_rescue_limit", func(w *WorldState, v int) { w.RescueLimit = v })
	for _, k := range []struct {
		name string
		dst  func(w *WorldState) *int
	}{{"set_kill_citizen_limit", func(w *WorldState) *int { return &w.KillLimit }},
		{"set_kill_citizen_limit_2", func(w *WorldState) *int { return &w.KillLimit2 }}} {
		k := k
		r.reg(k.name, func(c *Ctx, a Args) (Value, error) { // 0x65E7D0/0x65E880: stored only when > 0
			if v := a.Int(0); v > 0 {
				*k.dst(ws(c)) = v
				return Int(1), nil
			}
			return Int(0), nil
		})
	}
	set("set_game_time_limit", func(w *WorldState, v int) { w.GameTimeLimit = [2]int{v, v} }) // 0x659610
	get("get_game_time_limit", func(w *WorldState) int { return w.GameTimeLimit[1] })         // 0x6596A0
	get("is_game_finish", func(w *WorldState) int { return b2i(w.Result != 0) })              // 0x6595E0 (DAT_00A59298 != 0)
	r.reg("set_game_finish", func(c *Ctx, a Args) (Value, error) {                            // 0x6594E0: "WIN" -> 1, "LOSE" -> 2, else unchanged
		switch a.Str(0) {
		case "WIN":
			ws(c).Result = ResultWon
		case "LOSE":
			ws(c).Result = ResultLost
		}
		return Int(1), nil
	})
	get("battle_is_in_game", func(w *WorldState) int { return b2i(w.InGame) }) // 0x65A2D0
	ret1("set_game_start_date", func(c *Ctx, a Args, w *WorldState) {          // 0x659550
		for i := range w.StartDate {
			w.StartDate[i] = a.Int(i)
		}
	})
	set("set_fog_distance", func(w *WorldState, v int) { w.Fog = v }) // 0x659890
	set("set_delay_before_win", func(w *WorldState, v int) { w.DelayBeforeWin = v })
	set("set_end_cut_scene_type", func(w *WorldState, v int) { w.EndCutSceneType = v & 0xFF })
	set("set_charmove_detect_block_flag", func(w *WorldState, v int) { w.CharMoveDetectBlock = v&0xFF != 0 })
	ret1("set_scenario_name", func(c *Ctx, a Args, w *WorldState) { w.ScenarioName = a.Str(0) })        // 0x65AB10
	ret1("set_scenario_description", func(c *Ctx, a Args, w *WorldState) { w.ScenarioDesc = a.Str(0) }) // 0x65AB50
	set("set_music_side_environment_enable", func(w *WorldState, v int) { w.MusicSideEnv = v != 0 })    // 0x65ADB0
	get("get_read_letter_once", func(w *WorldState) int { return b2i(w.LetterReadOnce) })               // 0x653110
	set("show_ending", func(w *WorldState, v int) {                                                     // 0x65FCC0 only 0 and 1
		if v >= 0 && v < 2 {
			w.Ending = v
		}
	})
	ret1("save_game", func(c *Ctx, a Args, w *WorldState) { // 0x65BED0
		w.Saves = append(w.Saves, UIEvent{Clock: now(c), Kind: "SAVE", Text: a.Str(0), Args: []int{a.Int(2)}})
	})
	ret1("change_mission_gold_to_real_gold", func(c *Ctx, a Args, w *WorldState) { w.GoldRealConverted = true }) // 0x659B80
	ret1("set_main_character", func(c *Ctx, a Args, w *WorldState) {                                             // 0x658F70
		if k := a.Int(1); k == 1 || k == 2 {
			w.Main[k] = a.Int(0)
		}
	})
	get("get_main_character", func(w *WorldState) int { return w.Main[1] }) // 0x659060

	// ---- minimap and HUD requests ----
	set("set_minimap_rotation", func(w *WorldState, v int) { w.MinimapRotation = int(int16(v)) })
	set("set_minimap_display_gold_enable", func(w *WorldState, v int) { w.MinimapGold = int(int16(v)) })
	r.reg("set_minimap_icon_display_enable", func(c *Ctx, a Args) (Value, error) { // 0x65EC90
		ws(c).Icons[a.Str(0)] = a.Int(1)
		return Int(1), nil
	})
	ret1("minimap_set_way_point", func(c *Ctx, a Args, w *WorldState) { // 0x6539E0
		w.WayPoints[a.Int(0)] = WayPoint{X: a.Float(1), Y: a.Float(2), Z: a.Float(3), A: a.Int(4), B: a.Int(5)}
	})
	ret1("minimap_set_way_point_follow_unit", func(c *Ctx, a Args, w *WorldState) { // 0x653A50
		w.WayPoints[a.Int(0)] = WayPoint{Unit: a.Int(1), A: a.Int(2), Follow: true}
	})
	for _, v := range []struct {
		name, kind string
		n          int
	}{{"set_minimap_rectangular_vision_area_enable", "rect", 4}, {"set_minimap_circular_vision_area_enable", "circle", 3},
		{"set_minimap_quadrilateral_vision_area_enable", "quad", 8}} {
		v := v
		ret1(v.name, func(c *Ctx, a Args, w *WorldState) {
			co := make([]float64, v.n)
			for i := range co {
				co[i] = a.Float(1 + i)
			}
			w.Vision[a.Int(0)] = VisionArea{Kind: v.kind, Coords: co}
		})
	}
	ret1("disable_minimap_vision_area", func(c *Ctx, a Args, w *WorldState) { delete(w.Vision, a.Int(0)) })
	ret1("display_string", func(c *Ctx, a Args, w *WorldState) { // 0x65D9C0
		w.HUDText = append(w.HUDText, UIEvent{Clock: now(c), Kind: "STRING", Text: a.Str(0), Args: []int{a.Int(1), a.Int(2)}})
	})
	ret1("display_number", func(c *Ctx, a Args, w *WorldState) { // 0x65DA50
		w.HUDText = append(w.HUDText, UIEvent{Clock: now(c), Kind: "NUMBER", Text: fmt.Sprint(a.Int(0)), Args: []int{a.Int(1), a.Int(2)}})
	})
	ret1("start_scenario_part_interface", func(c *Ctx, a Args, w *WorldState) { // 0x6539A0
		w.PartInterface = a.Int(0) & 0xFF
		w.event(now(c), "PART_INTERFACE", "", a.Int(0))
	})
	for i, n := range []string{"start_kill_interface", "start_kill_interface_2"} {
		i := i
		ret1(n, func(c *Ctx, a Args, w *WorldState) { // 0x65E810/0x65E8C0: only when not already up
			if w.KillIface[i] == 0 {
				w.KillIface[i] = 1 + a.Int(0)&0xFF
				w.event(now(c), n, "", a.Int(0))
			}
		})
	}
	ret1("end_kill_interface", func(c *Ctx, a Args, w *WorldState) { w.KillIface[0] = 0 })   // 0x65E850
	ret1("end_kill_interface_2", func(c *Ctx, a Args, w *WorldState) { w.KillIface[1] = 0 }) // 0x65E900
	ret1("call_gameover_msg", func(c *Ctx, a Args, w *WorldState) {                          // 0x65EBD0
		w.GameOverMsg = a.Str(0)
		w.event(now(c), "GAMEOVER", a.Str(0))
	})
	ret1("set_victory_display_flag", func(c *Ctx, a Args, w *WorldState) { // 0x65F6A0 resets the three timers
		w.CountTime = [3]int{}
	})
	ret1("turn_camera", func(c *Ctx, a Args, w *WorldState) { // 0x65EEE0
		w.Camera = append(w.Camera, CameraCmd{Clock: now(c), Name: "turn_camera"})
	})

	// ---- strings ----
	r.reg("get_key_string", func(c *Ctx, a Args) (Value, error) { // 0x65E0A0: known action names only
		n := a.Str(0)
		if !keyActions[n] {
			return Str(""), nil
		}
		if k, ok := ws(c).KeyNames[n]; ok {
			return Str(k), nil
		}
		return Str(n), nil
	})
	r.reg("format_string", func(c *Ctx, a Args) (Value, error) { // 0x65E060 -> 0x5A31E0
		f := a.Str(0)
		if t, ok := ws(c).Texts[f]; ok {
			f = t
		}
		var rest []Value
		if len(a) > 1 {
			rest = a[1:]
		}
		return Str(formatString(f, rest)), nil
	})

	// ---- unit flags ----
	uset := func(name string, f func(u *UnitFlags, v int)) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) {
			if c.Host.UnitValid(a.Int(0)) {
				w := ws(c)
				u := w.unit(a.Int(0))
				f(&u, a.Int(1))
				w.Units[a.Int(0)] = u
			}
			return Int(1), nil
		})
	}
	uget := func(name string, f func(u UnitFlags) int) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) {
			if !c.Host.UnitValid(a.Int(0)) {
				return Int(0), nil
			}
			return Int(f(ws(c).unit(a.Int(0)))), nil
		})
	}
	uset("set_can_interact_flag", func(u *UnitFlags, v int) { u.CanInteract = int(int16(v)) }) // 0x655E30
	uget("get_can_interact_flag", func(u UnitFlags) int { return u.CanInteract })              // 0x655DE0
	uset("set_interact_stage", func(u *UnitFlags, v int) { u.Stage = int(int16(v)) })          // 0x655D80
	uget("get_interact_stage", func(u UnitFlags) int { return u.Stage })                       // 0x655D30
	uset("set_can_bribe_flag", func(u *UnitFlags, v int) {                                     // 0x655E90: 2 (bribed) is final
		if u.CanBribe != 2 {
			u.CanBribe = int(int16(v))
		}
	})
	uget("get_can_bribe_flag", func(u UnitFlags) int { // 0x655F10
		if u.CanBribe == 2 {
			return 0
		}
		return u.CanBribe
	})
	r.reg("set_control_flag", func(c *Ctx, a Args) (Value, error) { // 0x6574A0: -1 invalid unit
		u := a.Int(0)
		if !c.Host.UnitValid(u) {
			return Int(-1), nil
		}
		w := ws(c)
		f := w.unit(u)
		f.NoControl = a.Int(1) == 0
		w.Units[u] = f
		return Int(1), nil
	})
	r.reg("set_prisoner", func(c *Ctx, a Args) (Value, error) { // 0x65DAF0
		u := a.Int(0)
		if !c.Host.UnitValid(u) {
			return Int(0), nil
		}
		w := ws(c)
		f := w.unit(u)
		f.Prisoner = 1
		if len(a) > 1 {
			f.Prisoner = a.Int(1)
		}
		w.Units[u] = f
		return Int(1), nil
	})
	r.reg("free_prisoner", func(c *Ctx, a Args) (Value, error) { // 0x65DBA0
		u := a.Int(0)
		if !c.Host.UnitValid(u) {
			return Int(0), nil
		}
		w := ws(c)
		f := w.unit(u)
		f.Prisoner = 0
		w.Units[u] = f
		return Int(1), nil
	})
	r.reg("set_idle", func(c *Ctx, a Args) (Value, error) { // 0x657610 -> 0x508B90(0,1)
		u := a.Int(0)
		if !c.Host.UnitValid(u) {
			return Int(0), nil
		}
		w := ws(c)
		f := w.unit(u)
		f.Idle++
		w.Units[u] = f
		if ui, ok := c.Host.(WorldUnitInfo); ok {
			ui.WorldSetIdle(u)
		}
		return Int(1), nil
	})
	r.reg("is_died", func(c *Ctx, a Args) (Value, error) { // 0x653C60: unit state 0x2A
		if ui, ok := c.Host.(WorldUnitInfo); ok {
			return Bool(ui.WorldUnitDead(a.Int(0))), nil
		}
		return Int(0), nil
	})
	r.reg("is_in_danger", func(c *Ctx, a Args) (Value, error) { // 0x652A40 -> 0x4FD980
		if !c.Host.UnitValid(a.Int(0)) {
			return Int(0), nil
		}
		if ui, ok := c.Host.(WorldUnitInfo); ok {
			return Bool(ui.WorldUnitDanger(a.Int(0))), nil
		}
		return Int(0), nil
	})
	r.reg("get_distance", func(c *Ctx, a Args) (Value, error) { // 0x65B800: -1 invalid unit
		u := a.Int(0)
		if !c.Host.UnitValid(u) {
			return Int(-1), nil
		}
		if ui, ok := c.Host.(WorldUnitInfo); ok {
			if x, y, z, ok := ui.WorldUnitPos(u); ok {
				dx, dy, dz := float64(float32(a.Int(1)))-x, float64(float32(a.Int(2)))-y, float64(float32(a.Int(3)))-z
				return Int(ftol(math.Sqrt(dx*dx + dy*dy + dz*dz))), nil
			}
		}
		return Int(0), nil
	})
	r.reg("get_rotation", func(c *Ctx, a Args) (Value, error) { // 0x652EE0 -> 0x505A00: bearing to the other unit relative to the heading, degrees [-180,180]
		u, t := a.Int(0), a.Int(1)
		if !c.Host.UnitValid(u) || !c.Host.UnitValid(t) {
			return Int(0), nil
		}
		ui, ok := c.Host.(WorldUnitInfo)
		if !ok {
			return Int(0), nil
		}
		x0, y0, _, ok0 := ui.WorldUnitPos(u)
		x1, y1, _, ok1 := ui.WorldUnitPos(t)
		if !ok0 || !ok1 || (x0 == x1 && y0 == y1) {
			return Int(0), nil
		}
		rel := math.Atan2(y1-y0, x1-x0)*180/math.Pi - c.Host.UnitDir(u)*180/math.Pi
		for rel > 180 {
			rel -= 360
		}
		for rel < -180 {
			rel += 360
		}
		return Int(ftol(rel)), nil
	})
	ret1("set_formation_pos", func(c *Ctx, a Args, w *WorldState) { // 0x658810
		w.Formation[a.Int(0)] = [4]float64{a.Float(1), a.Float(2), a.Float(3), a.Float(4)}
	})

	// ---- gates, walls, facilities ----
	gate := func(name string, f func(g *GateState, v int)) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) { // 0x6525F0/0x652520: -1 invalid item
			id := a.Int(0)
			if id == 0 {
				return Int(-1), nil
			}
			w := ws(c)
			g := w.Gates[id]
			f(&g, int(int8(a.Int(1))))
			w.Gates[id] = g
			return Int(int(int8(a.Int(1)))), nil
		})
	}
	gate("set_gate_invincible", func(g *GateState, v int) { g.Invincible = v })
	gate("set_gate_need_key", func(g *GateState, v int) { g.NeedKey = v })
	r.reg("set_wall_invincible", func(c *Ctx, a Args) (Value, error) { // 0x650F40
		if a.Int(0) == 0 {
			return Int(-1), nil
		}
		ws(c).Walls[a.Int(0)] = int(int8(a.Int(1)))
		return Int(int(int8(a.Int(1)))), nil
	})
	r.reg("add_gate_trigger", func(c *Ctx, a Args) (Value, error) { // 0x65C530: item valid -> timed trigger at clock+arg2
		if a.Int(0) == 0 {
			return Int(0), nil
		}
		w := ws(c)
		w.Triggers = append(w.Triggers, UIEvent{Clock: now(c) + int64(a.Int(1)), Kind: "GATE_TRIGGER", Args: []int{a.Int(0), a.Int(1)}})
		return Int(1), nil
	})
	r.reg("search_facility_by_name", func(c *Ctx, a Args) (Value, error) { // 0x6548B0 -> 0x46D200
		if a.Str(0) == "" {
			return Int(0), nil
		}
		return Int(ws(c).Names[a.Str(0)]), nil
	})
	r.reg("search_recruit_list_by_code", func(c *Ctx, a Args) (Value, error) { // 0x65B7C0 -> 0x4CAD00
		code := a.Str(0)
		if code == "" {
			return Int(0), nil
		}
		w := ws(c)
		id, ok := w.Recruit[code]
		if !ok { // the table id is not in the port yet: allocate ids in request order [H]
			id = len(w.Recruit) + 1
			w.Recruit[code] = id
		}
		return Int(id), nil
	})
	fac := func(name string, f func(c *Ctx, a Args, fa *Facility)) {
		ret1(name, func(c *Ctx, a Args, w *WorldState) {
			fa := w.Facilities[a.Int(0)]
			f(c, a, &fa)
			w.Facilities[a.Int(0)] = fa
		})
	}
	fac("facility_barrack_add_member", func(c *Ctx, a Args, f *Facility) { // 0x654960
		f.Members = append(f.Members, [5]int{a.Int(1), a.Int(2), a.Int(3), a.Int(4), 0})
		f.Spawned += a.Int(2)
	})
	fac("set_barrack_captured", func(c *Ctx, a Args, f *Facility) { f.Captured = a.Int(1) == 1 || f.Captured }) // 0x654C80
	fac("reset_spawn_count_in_facility", func(c *Ctx, a Args, f *Facility) { f.Spawned = 0 })                   // 0x6541D0
	fac("set_recruit_level", func(c *Ctx, a Args, f *Facility) { f.RecruitLevel = a.Int(1) & 0xFF })            // 0x654C20
	fac("set_parking_dir", func(c *Ctx, a Args, f *Facility) { f.Parking = a.Int(1) })                          // 0x654830
	fac("barrack_set_recruit_list", func(c *Ctx, a Args, f *Facility) { f.Recruit = [3]int{a.Int(1), a.Int(2), a.Int(3)} })
	fac("workshop_set_recruit_list", func(c *Ctx, a Args, f *Facility) { f.Recruit = [3]int{a.Int(1), 0, 0} })
	r.reg("get_spawning_count", func(c *Ctx, a Args) (Value, error) { return Int(ws(c).Facilities[a.Int(0)].Spawned), nil }) // 0x654B30

	// ---- dialogs (DIALOG node 0x65FD70, done 0x660E60) ----
	dlg := func(name string, f func(c *Ctx, a Args, w *WorldState) Value) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) {
			if c.Call != nil && c.Call.Kind != fscript.KindDialog {
				return zero(c.Call.Result), nil // the DIALOG node alone runs ids 0x13C..0x142
			}
			return f(c, a, ws(c)), nil
		})
	}
	open := func(c *Ctx, a Args, w *WorldState, choices []string) Value {
		t := now(c)
		w.Dialogs = w.Dialogs[:0] // 0x63D150: a new dialog closes all open ones
		w.NextDialog++
		txt := a.Str(1)
		dur := DialogMsPerChar * len(txt)
		if dur < DialogMinMs {
			dur = DialogMinMs
		}
		d := Dialog{ID: w.NextDialog, Unit: a.Int(0), Text: txt, Start: t, End: t + int64(dur), Choices: choices}
		if len(a) >= 6 { // argc 6/7: a screen rectangle after the text
			d.HasRect = true
			d.Rect = [4]int{a.Int(2), a.Int(3), a.Int(4), a.Int(5)}
		}
		w.Dialogs = append(w.Dialogs, d)
		return Int(d.ID)
	}
	dlg("add_dialog", func(c *Ctx, a Args, w *WorldState) Value { return open(c, a, w, nil) })
	dlg("del_dialog", func(c *Ctx, a Args, w *WorldState) Value { // 0x63D120
		for i, d := range w.Dialogs {
			if d.ID == a.Int(0) {
				w.Dialogs = append(w.Dialogs[:i], w.Dialogs[i+1:]...)
				break
			}
		}
		return Int(0)
	})
	dlg("del_all_dialog", func(c *Ctx, a Args, w *WorldState) Value { w.Dialogs = w.Dialogs[:0]; return Int(0) }) // 0x63D150
	dlg("add_choice_dialog", func(c *Ctx, a Args, w *WorldState) Value {
		var ch []string
		for i := 2; i < len(a); i += 2 {
			ch = append(ch, a.Str(i))
		}
		return open(c, a, w, ch)
	})
	dlg("get_choice", func(c *Ctx, a Args, w *WorldState) Value { // 0x63D770
		for _, d := range w.Dialogs {
			if d.ID == a.Int(0) {
				return Int(d.Choice)
			}
		}
		return Int(0)
	})
	dlg("dialog_text", func(c *Ctx, a Args, w *WorldState) Value { // localised text of the id prelude; raw without a table
		if t, ok := w.Texts[a.Str(0)]; ok {
			return Str(t)
		}
		return Str(a.Str(0))
	})
	dlg("set_dialog_voice", func(c *Ctx, a Args, w *WorldState) Value { // done returns 0x101: never blocks
		for i := range w.Dialogs {
			if w.Dialogs[i].ID == a.Int(0) {
				w.Dialogs[i].Voice = a.Str(1)
			}
		}
		return Int(1)
	})
	dlgDone := func(c *Ctx, a Args) bool { // 0x660E60 case 0x13C: blocks only in a cut scene
		w, t := ws(c), now(c)
		w.resolve(t)
		return w.dialogsDone(t) || !w.Cut.Active || w.Cut.Skip
	}
	p[0x13C] = dlgDone
	p[0x13F] = func(c *Ctx, a Args) bool { // 0x63D860: until the choice is made (auto-first after the display time)
		w, t := ws(c), now(c)
		for i := range w.Dialogs {
			if w.Dialogs[i].ID != a.Int(0) && len(a) > 0 {
				continue
			}
			if t >= w.Dialogs[i].End || w.Cut.Skip {
				if w.Dialogs[i].Choice == 0 && len(w.Dialogs[i].Choices) > 0 {
					w.Dialogs[i].Choice = 1
				}
			}
		}
		return dlgDone(c, a)
	}

	// ---- attention messages ----
	attention := func(name string) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) { // 0x65CEA0 / 0x65CF00 -> 0x4AD710 "TMESS"
			w, t := ws(c), now(c)
			if a.Str(0) == "" {
				return Int(0), nil
			}
			w.NextMsg++
			w.Attention = append(w.Attention, AttentionMsg{ID: w.NextMsg, Text: a.Str(0), Until: t + AttentionMs})
			w.event(t, "ATTENTION", a.Str(0), a.Int(1))
			return Int(w.NextMsg), nil
		})
	}
	attention("attention_call_message")
	attention("attention_call_message_2")
	r.reg("is_attention_call_message_shown", func(c *Ctx, a Args) (Value, error) { // 0x65FBF0: 0 while that text is still up
		w, t := ws(c), now(c)
		for _, m := range w.Attention {
			if t < m.Until && m.Text == a.Str(0) {
				return Int(0), nil
			}
		}
		return Int(1), nil
	})

	// ---- cut scenes ----
	r.reg("start_cut_scene", startCut)                                                                       // 0x649920 case 0x128 -> 0x65AEF0 / 0x65AE60
	r.reg("start_cut_scene_2", startCut)                                                                     // case 0x129 (same handlers)
	r.reg("end_cut_scene", func(c *Ctx, a Args) (Value, error) { return Bool(ws(c).endCut(now(c))), nil })   // 0x65AFF0 -> 0x6CC6A0
	r.reg("end_cut_scene_2", func(c *Ctx, a Args) (Value, error) { return Bool(ws(c).endCut(now(c))), nil }) // same handler
	r.reg("set_cut_scene_flag", func(c *Ctx, a Args) (Value, error) {                                        // 0x65ADE0
		if a.Int(0) == 1 {
			return Bool(ws(c).startCut(now(c), false)), nil
		}
		return Bool(ws(c).endCut(now(c))), nil
	})
	r.reg("get_cut_scene_flag", func(c *Ctx, a Args) (Value, error) { return Bool(ws(c).Cut.Active), nil }) // 0x65B130
	r.reg("change_camera_in_cut_scene", func(c *Ctx, a Args) (Value, error) {                               // 0x65B030 / 0x65B070 -> 0x6CD720 / 0x6CCF00
		w, t := ws(c), now(c)
		w.resolve(t)
		if w.Cut.State != 2 && w.Cut.State != 7 { // refused unless settled
			return Int(0), nil
		}
		w.Cut.State, w.Cut.Until = 3, t+CutMoveMs
		w.Camera = append(w.Camera, CameraCmd{Clock: t, Name: "change_camera", Args: argStrings(a)})
		return Int(1), nil
	})
	r.reg("is_cut_scene_finished", func(c *Ctx, a Args) (Value, error) { // 0x65F600
		w, t := ws(c), now(c)
		w.resolve(t)
		return Bool((!w.Cut.Active && !w.Cut.Busy) || (a.Int(0) != 0 && w.Cut.Skip)), nil
	})
	r.reg("start_cut_scene_camera", func(c *Ctx, a Args) (Value, error) { // 0x6537A0: (unit, path, delay, speed, a, b)
		if !c.Host.UnitValid(a.Int(0)) {
			return Int(0), nil
		}
		w, t := ws(c), now(c)
		w.Cut.CameraEnd = t + int64(a.Int(2)) + CameraPathMs
		w.Camera = append(w.Camera, CameraCmd{Clock: t, Name: "cut_scene_camera", Args: argStrings(a)})
		return Int(1), nil
	})

	// ---- modal interfaces ----
	r.reg("start_buy_interface", func(c *Ctx, a Args) (Value, error) { // 0x653890: shop and seller must be valid
		if a.Int(0) == 0 || !c.Host.UnitValid(a.Int(1)) {
			return Int(0), nil
		}
		w := ws(c)
		w.BuyUntil = now(c) + ModalMs
		w.event(now(c), "BUY", "", a.Int(0), a.Int(1))
		return Int(1), nil
	})
	ret1("show_scenario_brief", func(c *Ctx, a Args, w *WorldState) { // 0x65EE60
		w.BriefUntil = now(c) + ModalMs
		w.event(now(c), "BRIEF", "")
	})
	ret1("show_letter_interface", func(c *Ctx, a Args, w *WorldState) { // 0x65F910
		w.LetterUntil = now(c) + ModalMs
		w.LetterReadOnce = true
		w.event(now(c), "LETTER", "", a.Int(0))
	})
	ret1("display_title_screen", func(c *Ctx, a Args, w *WorldState) { // 0x65C420: (text, hold ms, fade ms, fade ms)
		w.TitleUntil = now(c) + int64(a.Int(1))
		w.event(now(c), "TITLE", a.Str(0), a.Int(1), a.Int(2), a.Int(3))
	})
}

// startCut is shared by start_cut_scene(_2): (kind, move, unit|x, ...) and the
// 8-argument coordinate form; arg 1 selects the animated camera track.
func startCut(c *Ctx, a Args) (Value, error) {
	w, t := c.Host.World(), c.Host.Clock()
	if len(a) <= 7 && !c.Host.UnitValid(a.Int(2)) {
		return Int(0), nil // 0x6CB9E0: the unit form needs a valid target unit
	}
	if !w.startCut(t, a.Int(1) != 0) {
		return Int(0), nil
	}
	w.Camera = append(w.Camera, CameraCmd{Clock: t, Name: c.Call.Name, Args: argStrings(a)})
	return Int(1), nil
}

func argStrings(a Args) []string {
	s := make([]string, len(a))
	for i, v := range a {
		s[i] = v.AsString()
	}
	return s
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
