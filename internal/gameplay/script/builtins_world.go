package script

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	fscript "joanofarc/internal/format/script"
	"joanofarc/internal/gameplay/structure"
)

// Scenario/world built-ins (M8b part B): stage objectives (end conditions),
// timers, economy, dialogs, cut scenes, UI requests and minimap requests.
// Handlers live in the dispatcher 0x649920 (ids = table ids); every handler
// below cites its wrapper address. Systems the engine does not have yet (dialog
// UI, audio, camera, economy screens) are recorded as script-visible state in
// WorldState; future subsystems consume it through the accessors, and WAIT
// predicates read the same state with the deterministic completion rules
// documented on the constants below.

// Port-side constants (the original's values are noted where known).
const (
	// DefaultCutMoveMs is how long a moving cut-scene camera state (1 and 3)
	// lasts before it settles in state 2: the cut_scene_move track of
	// Resource/cutscene.cm runs 15 keys over 0..5200 ms [C i9 Q6]. The engine
	// overrides it with the value read from the file (WorldState.CutMoveMs).
	DefaultCutMoveMs = 5200
	// DialogMsPerChar is the typewriter rate of every shipped dialog: the dialog
	// manager (ctor 0x63C000, +2) holds 40.0 chars/s and the entry finishes
	// when ftol(progress) reaches strlen(text) (0x63B830) [C i9 Q5]. The script
	// clock steps the wait; the UI reveals the text on the frame clock.
	DialogMsPerChar = 1000 / 40
	// WipeWidth is the screen width of the cut-scene wipe (DAT_A4885C).
	WipeWidth = 1024
	// WipeTexW is the width of int8x6/cut_scene_texture.dds (512 x 1024, DXT5)
	// [C file header, S that +0x3C is the width] (i9 Q6).
	WipeTexW = 512
	// WipeBlackHoldMs is the black hold of the wipe, state 7: it ends when the
	// hold is longer than 749 ms (0x6CA660).
	WipeBlackHoldMs = 749
	// WipeDivisor is the wipe speed divisor (0x5DC): the wipe crosses
	// (texW+W) pixels in 1.5 s.
	WipeDivisor = 1500
	// FadeRate is the plain cut-scene fade, alpha per second (+-128).
	FadeRate = 128
	// AttentionMs is the on-screen time of attention_call_message texts.
	AttentionMs = 5000
	// MaxEndConditions is the capacity of the end-condition table (0x471E20).
	MaxEndConditions = 40
)

// ftolF is __ftol: truncation toward zero, 0x80000000 for values out of the
// int32 range (and NaN).
func ftolF(v float64) int32 {
	if v != v || v >= 2147483648 || v < -2147483648 {
		return math.MinInt32
	}
	return int32(v)
}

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

// EndOp is one call of add_end_condition (Add), set_end_condition_enabled
// (Recno, On) or a set_end_condition_finish state change (Note: 1 WIN
// 0x707960, 2 LOSE 0x707B20, 3 NORMAL 0x707400) with the game clock in ms,
// or a press of the banner key (Note EndNoteKey, action 0x2E in 0x42E1A0).
type EndOp struct {
	Add   bool
	Recno int
	On    bool
	Note  int
	Clock int64
	// Stage is the scenario stage value (step record +0x19A) when the call
	// ran: 0x707400 skips the text / kind / time of the new front entry when
	// DAT_00A58FA7 == 6 and +0x19A == 1 (dis 0x7074E4 / 0x707501).
	Stage int
}

// scenarioStage is get_scenario_stage (step record +0x19A), 0 without a VM.
func scenarioStage(c *Ctx) int {
	if c == nil || c.VM == nil || c.VM.state == nil {
		return 0
	}
	return c.VM.state.Stage
}

// Dialog is one entry of the dialog manager (0x63CDC0).
type Dialog struct {
	ID   int
	Unit int
	Text string
	// Voice is the voice SOUND (+0x340, i7). It plays alongside the text and
	// does not end the dialog [C i65 2]. Script / VoiceScript record the
	// enclosing SCRIPT path (0x6509A0 in 0x65FD70) for voice-bank lookup.
	Voice       string
	Script      string
	VoiceScript string
	Start       int64
	// Done is +0x334: the typewriter progress (+0x330) reached the text
	// length (FinishDialog). Only a speech-script dialog (+0x336 == 1, an 'M'
	// dialogue entry; none ship) completes on its speech object instead
	// [C i65 2, corrects i8 Q3 "voiced"].
	Done    bool
	Choices []string
	// ChoiceFlags are the per-choice flag arguments (0x65FD70: the value after
	// each choice text, stored as entry+0x335 = flag != 0 by 0x63D250).
	ChoiceFlags []bool
	Choice      int // 1-based selected choice, 0 = none yet
	HasRect     bool
	Rect        [4]int
}

// CameraCmd is one camera/cut-scene command for the camera subsystem.
type CameraCmd struct {
	Clock int64
	Name  string
	Args  []string
	// HasPose: Pose is the target pivot (world x, y, z), distance, heading and
	// pitch in degrees (0x6CCF00 +0x18..+0x2C; the unit forms add 50 to the
	// unit's z). Move: the camera blends there over the cut_scene_move track
	// (state 1/3) instead of cutting at once.
	HasPose bool
	Pose    [6]float64
	Move    bool
	// Return is end_cut_scene's camera flag (0x6CC6A0 param 4): the camera
	// glides back over the cut_scene_move track from the cut-scene pose to
	// the pose of the camera slot saved at start_cut_scene (+0x30).
	Return bool
	// Wipe: the cut scene ends with the wipe (the gameplay slot is restored
	// in the black, 0x6CA660 state 7 -> 6).
	Wipe bool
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
	// Speaker is the second argument of 0x4AD710: "" (no speaker),
	// "TMESS" (attention_call_message with a non-zero second argument,
	// 0x65CEA0) or a speaker display name (attention_call_message_2 with a
	// string second argument, 0x65CF00). The HUD picks the log portrait and
	// the "_name:_ " prefix from it (ui.AttentionPortrait).
	Speaker string
	// ByUnit marks the unit form of attention_call_message_2 (an integer
	// second argument, 0x65CF40 -> 0x4AD9A0 -> record ctor 0x4AB330): Unit
	// is the recno the portrait and the "_name:_ " prefix come from
	// (ui.AttentionUnitPortrait); Speaker is unused.
	ByUnit bool
	Unit   int
}

// SMSNotice is a line for the unlogged SMS ticker raised by a built-in
// (i10 Q1c: "SMS" text row Row formatted with Arg), drained by the HUD.
type SMSNotice struct {
	Row int
	Arg string
	// Table is the text table of Row, "" = "SMS" (the workshop notice is
	// WORKSHOP row 0x11, the screen capture of action 0x37 SYSDET row 1).
	Table string
	// Num replaces Arg as the %1d argument when HasNum is set (barrels of gold).
	Num    int
	HasNum bool
	// Kind and Flag are the queue arguments of 0x6E5700 (kinds 1 and 2
	// interrupt the shown line; flag 1 drops the queued flag-1 lines first).
	// KindFromHead takes the kind from the ticker instead: 1 when the line
	// being shown has kind 1 (0x6E6010), else 0.
	Kind, Flag   int
	KindFromHead bool
	// Retext replaces the text of the line being shown instead of queueing
	// one: 0x6298C0 on the ticker's text widget (0xA48AF0), as the stream
	// step 0x44C800 does with "Map loaded." (SMS row 14).
	Retext bool
}

// CutScene is the cut-scene object behind the predicates (0x6CA170 layout:
// +4 active, +5/+6 wipe flags, +0xB alpha, +0xF state, +0x13 camera move,
// +0x34 wipe offset, +0x36 state timestamp, +0x3F closing).
type CutScene struct {
	Active    bool  // ctl+0x744 (0x4725F0)
	Busy      bool  // cutsceneObj+4
	State     int   // cutsceneObj+0xF: 0 idle, 1/3 camera moving, 2 on, 4 plain end fade, 6/8 wipe, 7 black hold
	Until     int64 // when a moving camera state settles
	Skip      bool  // DAT_A5D3C0
	Aux       bool  // DAT_A5D3BF
	CameraEnd int64 // start_cut_scene_camera path end

	Wipe       bool    // the cut scene was started/ended with the wipe flag (+5/+6)
	Closing    bool    // +0x3F: the wipe is closing (offset falls) rather than opening
	Flip       bool    // +0x3E: the wipe texture is drawn mirrored horizontally [C i10 Q6]
	CamMove    bool    // +0x13: a camera track follows the wipe
	Alpha      float64 // +0xB, 0..255 (255 = full black in state 7)
	WipeOffset int     // +0x34
	TexW       int     // width of the wipe texture (+0x3C), WipeTexW
	StateStart int64   // +0x36: clock when state 7 began
	moveMs     int64   // camera track length captured at start
	Ending     bool    // +0x40: end_cut_scene ran (a second end is ignored unless state 2)
	Clock      int64   // clock up to which the machine has run
}

// BlackOverlay is what a renderer draws over the frame: the black alpha (0..1)
// and, in the wipe states, the sweeping texture's left edge. Visible is false
// when nothing is drawn.
type BlackOverlay struct {
	Visible bool
	Alpha   float64
	Sweep   bool // states 6/8: draw the cut_scene_texture sweep at Offset (black right of it in 6, left of it in 8)
	Offset  int  // screen x of the texture's left edge, -TexW..WipeWidth
	TexW    int  // width of the sweeping texture
	State   int  // cut-scene state (+0xF): which side the black fill is on
	Flip    bool // +0x3E: mirrored texture
}

// Letterbox is the cut-scene object's bar state (0x6CA230 bars, 0x6CA660 ramp)
// [C: i10 Q6]. The bars are drawn whenever the object is active and the state
// is not 6; their height follows Alpha (0..255), their colour alpha does too
// except in states 7 and 8 where it is forced to 255.
type Letterbox struct {
	Active bool
	State  int
	Alpha  float64
	Opaque bool
}

// Letterbox returns the bar state of the cut-scene object.
func (c *CutScene) Letterbox() Letterbox {
	return Letterbox{Active: c.Busy, State: c.State, Alpha: c.Alpha, Opaque: c.State == 7 || c.State == 8}
}

// DialogGate is the draw gate of the dialog manager (DAT_00A5D38F == 2 and
// DAT_00A5D38B == 255.0): the bars are fully on [C: i10 Q5].
func (l Letterbox) DialogGate() bool { return l.Active && l.State == 2 && l.Alpha >= 255 }

// Overlay returns what 0x6CA230 draws for the current cut-scene state: state 7
// is a full-screen black quad; in the wipe states the 512 px soft-edged
// texture sweeps across with solid black behind it; state 4 is the plain fade.
func (c *CutScene) Overlay() BlackOverlay {
	switch c.State {
	case 7:
		return BlackOverlay{Visible: true, Alpha: 1}
	case 6, 8:
		return BlackOverlay{Visible: true, Alpha: 1, Sweep: true, Offset: c.WipeOffset, TexW: c.TexW, State: c.State, Flip: c.Flip}
	}
	// State 4 (plain end) draws no quad: 0x6CA230 only shrinks the bars with Alpha.
	return BlackOverlay{}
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
	// RecruitList is the barrack's +0x79 != 0: barrack_set_recruit_list
	// (0x654F10) calls 0x468790, which always allocates the list object
	// +0x79 (only the destructor 0x4684E0 clears it again).
	RecruitList bool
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
	// EndLog is the ordered list of add_end_condition / set_end_condition_enabled
	// calls: the objective banner list of save section 17 (docs/ghidra/i13 §2)
	// depends on their order (stale tail slots), not just on the final flags.
	EndLog []EndOp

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
	// DayMinute is the time of day DAT_00A47BB4 (game minutes, float32),
	// valid once DayClock is set by set_game_start_date; the engine advances
	// it (0x476BB0, 0.4 game minutes per second). DaySnap asks the engine to
	// re-snap the light stage (0x659550 calls 0x4A5630).
	DayMinute                  float32
	DayClock, DaySnap          bool
	Fog                        int
	DelayBeforeWin             int
	EndCutSceneType            int
	CharMoveDetectBlock        bool
	ScenarioName, ScenarioDesc string
	MusicSideEnv               bool
	Main                       [3]int  // set_main_character (1 = player hero, 2 = second)
	PlayerNation               int     // DAT_A57FAE: nation slot of the main character
	CameraHeading              float64 // camera slot 0 heading (radians) set by set_main_character
	Ending                     int     // show_ending, -1 none
	GameOverMsg                string
	InGame                     bool
	LetterReadOnce             bool
	ObjectiveMenuOpen          bool
	ObjectivesShown            int
	PartInterface              int
	KillIface                  [2]int // start_kill_interface(_2): 0 closed, else arg+1
	GoldRealConverted          bool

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
	Notices    []SMSNotice // pending SMS ticker lines (give_item_to_unit: SMS 4)
	NextMsg    int
	Camera     []CameraCmd
	Events     []UIEvent
	KeyNames   map[string]string           // get_key_string overrides (action name -> key label)
	KeyString  func(origAction int) string // 0x65E0A0 -> 0x4CB5B0 live bound key name for 1-based DEFAULTK action id
	Texts      map[string]string           // localised text by raw string (text-id prelude), nil = raw
	// Format is the UI string formatter 0x5A31E0 (ui.Format): format_string
	// (0x649920 case 0x16B -> 0x65E060) calls the same function the UI uses,
	// so it supports every UI code [C i65 9]. The engine host sets it (the
	// gameplay layer may not import ui); nil falls back to formatString,
	// which only substitutes %N as text (headless tests).
	Format func(tmpl string, args ...any) string

	Cut  CutScene
	Misc MiscState // part C built-ins (builtins_m8b.go)
	// WallHP is set_wall_hp: the int at +0xC6 of the wall object, by item recno.
	WallHP map[int]int

	// Modal interfaces. The original closes them when the player does
	// (0x653C20, 0x65EEA0, 0x65F950); ManualClose says a UI that calls
	// CloseBuy/CloseBrief/CloseLetter and ChooseDialog/FinishDialog is
	// attached. Without it (harness, tests) they are dismissed on the next
	// clock step after opening and dialogs reveal at DialogMsPerChar.
	ManualClose bool
	// ManualModal makes only the buy/brief/letter interfaces wait for the
	// player (CloseBuy/CloseBrief/CloseLetter) while dialogs keep their
	// deterministic reveal; a UI that can dismiss them sets it.
	ManualModal bool
	// DialogClickMode says a UI with the dialog input of 0x63C1C0 is attached:
	// a line is done (+0x334) only when the UI says so (FinishDialog: the
	// typewriter reached the end) and the dialog wait 0x63D7B0 completes only
	// on a player click (manager+1, ClickDialog) once every line is done.
	// Without it (harness, tests) lines end on the DialogMsPerChar timer.
	DialogClickMode bool
	dialogAdvance   bool // manager+1: a click arrived while every line was done
	// CutMoveMs is the length of the cut_scene_move camera track (0 = DefaultCutMoveMs).
	CutMoveMs int
	// CameraTrackMs maps the lower-case track_name of every animated
	// (CreateCameraAnimatedTrack) track of the stage .cm files to its last
	// key time (ms); start_cut_scene_camera reads it (0x428850).
	CameraTrackMs      map[string]int
	Buy, Brief, Letter Modal
	// BuyShop and BuySeller are the arguments of the open start_buy_interface
	// (shop facility recno, seller unit recno); LetterItem is the item type
	// id of show_letter_interface.
	BuyShop, BuySeller, LetterItem int
	// TitleUntil is the end of the title screen on the game clock: total ms
	// of the script call (0x761630: gone when start+total < now).
	TitleUntil int64
}

// Modal is one player-closed interface.
type Modal struct {
	Open  bool
	Since int64
}

func (w *WorldState) modalOpen(m *Modal, now int64) bool {
	if m.Open && !w.ManualClose && !w.ManualModal && now > m.Since {
		m.Open = false
	}
	return m.Open
}

// BuyOpen, BriefOpen and LetterOpen are the WAIT predicates' reads.
func (w *WorldState) BuyOpen(now int64) bool    { return w.modalOpen(&w.Buy, now) }
func (w *WorldState) BriefOpen(now int64) bool  { return w.modalOpen(&w.Brief, now) }
func (w *WorldState) LetterOpen(now int64) bool { return w.modalOpen(&w.Letter, now) }

// CloseBuy, CloseBrief and CloseLetter are what the UI calls when the player
// closes the interface.
func (w *WorldState) CloseBuy()    { w.Buy.Open = false }
func (w *WorldState) CloseBrief()  { w.Brief.Open = false }
func (w *WorldState) CloseLetter() { w.Letter.Open = false }

// FinishDialog marks a dialog finished (the voice ended, or the UI's typewriter
// reached the end of the text); id 0 marks every open dialog.
func (w *WorldState) FinishDialog(id int) {
	for i := range w.Dialogs {
		if id == 0 || w.Dialogs[i].ID == id {
			w.Dialogs[i].Done = true
		}
	}
}

// ClickDialog is the dialog input of 0x63C1C0 (left click, Space or Enter,
// joypad buttons 0..3) in DialogClickMode. With every open line done it sets
// the advance flag (manager+1) that lets the dialog wait complete; otherwise
// it reveals the lines at once (progress = strlen; +0x334 follows on the next
// draw) and the player has to click again. It reports whether the click only
// revealed text. Entries always take the click (0x63CDC0 stores +0x335 = 1).
func (w *WorldState) ClickDialog() (revealed bool) {
	if len(w.Dialogs) == 0 {
		return false
	}
	for i := range w.Dialogs {
		if !w.Dialogs[i].Done {
			w.FinishDialog(0)
			return true
		}
	}
	w.dialogAdvance = true
	return false
}

// DialogAdvancePending reports a click that will let the current dialog wait
// complete (manager+1 latched). Not called yet: the choice-dialogue input path
// would use it (shipped scripts do not use choice dialogs).
func (w *WorldState) DialogAdvancePending() bool { return w.dialogAdvance }

// ChooseDialog records the player's choice (1-based) of a choice dialog. Not
// called yet: pairs with DialogAdvancePending for the choice-dialogue path.
func (w *WorldState) ChooseDialog(id, choice int) {
	for i := range w.Dialogs {
		if w.Dialogs[i].ID == id && choice >= 1 && choice <= len(w.Dialogs[i].Choices) {
			w.Dialogs[i].Choice = choice
			w.Dialogs[i].Done = true
		}
	}
}

// dialogFinished is +0x334: the text reveals at DialogMsPerChar from Start.
// A voice does not hold the dialog: +0x336 is the speech-script flag, not
// "voiced", and shipped dialogs always complete on the typewriter (voice and
// typewriter run together) [C i65 2, corrects i8 Q3].
func (w *WorldState) dialogFinished(d *Dialog, now int64) bool {
	if d.Done || w.DialogClickMode {
		return d.Done
	}
	return now-d.Start >= int64(DialogMsPerChar*len(d.Text))
}

// NewWorldState returns an empty world state (in-game, no ending, no dialogs).
func NewWorldState() *WorldState {
	return &WorldState{
		Ending: -1, InGame: true, MusicSideEnv: true, // 0x4D6C50 inits the flag to 1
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

// AdvanceTimers is 0x4CD5D0 for one world update of dt scaled ms (DAT_A500BE)
// [C i55 Q6]: nothing once the mission result is set (DAT_A59298 != 0); the
// time limit first (it runs in cut scenes too), then the three count timers
// 0xA59171/75/79, which skip cut scenes (ctl+0x744, Cut.Active). The pause
// gate (DAT_A500D2) and the stopped world block (speed 0) reach the port as
// dt 0 or a skipped script tick. The counters still advance in the update
// whose time limit expires (the result is tested once at entry).
func (w *WorldState) AdvanceTimers(dt int) {
	if w.Result != ResultRunning {
		return
	}
	w.tickTimeLimit(dt)
	if w.Cut.Active {
		return
	}
	for i := range w.CountTime {
		w.CountTime[i] += dt
	}
}

// DrainCamera returns and clears the camera command queue.
func (w *WorldState) DrainCamera() []CameraCmd { c := w.Camera; w.Camera = nil; return c }

// SkipCutscene sets the skip flag; every cut-scene wait completes at once.
func (w *WorldState) SkipCutscene(on bool) { w.Cut.Skip = on }

func (w *WorldState) event(now int64, kind, text string, args ...int) {
	w.Events = append(w.Events, UIEvent{Clock: now, Kind: kind, Text: text, Args: args})
}

// resolve runs the cut-scene machine of 0x6CA660 up to time now, in steps of
// at most 34 ms (the per-tick delta), so the result does not depend on how
// often it is asked.
func (w *WorldState) resolve(now int64) {
	c := &w.Cut
	if !c.Busy {
		return
	}
	if c.Skip && c.State != 7 {
		if c.State == 4 {
			*c = CutScene{Skip: c.Skip, Aux: c.Aux, CameraEnd: c.CameraEnd}
			return
		}
		if c.State == 1 || c.State == 3 {
			c.State = 2
		}
	}
	for c.Busy && c.Clock < now {
		dt := now - c.Clock
		if dt > 34 {
			dt = 34
		}
		c.Clock += dt
		c.step(int(dt))
	}
	if c.Busy && c.Clock < now {
		c.Clock = now
	}
}

// step is one 0x6CA660 update with scaled step dt (ms); c.Clock is the clock
// at the end of the step.
func (c *CutScene) step(dt int) {
	switch c.State {
	case 1, 3: // camera track, then the cut scene is on
		c.rampBars(dt, FadeRate)
		if c.Clock >= c.Until {
			c.State = 2
		}
	case 2: // bars still fading in (alpha 0..255 at 128/s)
		c.rampBars(dt, FadeRate)
	case 4: // plain fade out: alpha -= dt*128/1000, 30 ms when the step is >= 1000
		d := dt
		if d >= 1000 {
			d = 30
		}
		c.Alpha -= float64(d) * FadeRate / 1000
		if c.Alpha <= 0 && (!c.CamMove || c.Clock >= c.Until) { // 0x428AA0: no camera track playing
			*c = CutScene{Skip: c.Skip, Aux: c.Aux, CameraEnd: c.CameraEnd}
		}
		c.Alpha = max(c.Alpha, 0)
	case 6, 8:
		move := int(uint32((c.TexW+WipeWidth)*dt) / WipeDivisor)
		if c.Closing {
			c.WipeOffset -= move
		} else {
			c.WipeOffset += move
		}
		switch {
		case c.Closing && c.WipeOffset <= -c.TexW && c.State == 6: // covered: black hold
			c.State, c.StateStart, c.Alpha = 7, c.Clock, 255
		case c.Closing && c.WipeOffset <= -c.TexW: // state 8 opened again: the cut scene is on
			c.Closing = false
			c.finishOpen()
		case !c.Closing && c.WipeOffset >= WipeWidth && c.State == 8: // state 8 counted up to W: state 7 with alpha 0 (i8)
			c.State, c.StateStart, c.Alpha = 7, c.Clock, 0
		case !c.Closing && c.WipeOffset >= WipeWidth && c.CamMove && c.Clock < c.Until:
			// +0x13: state 1 with alpha 0 until the camera track ends (0x6CA660);
			// the port waits in state 4 (same end test).
			c.State, c.Alpha = 4, 0
		case !c.Closing && c.WipeOffset >= WipeWidth: // state 6 opened: the cut scene is over
			*c = CutScene{Skip: c.Skip, Aux: c.Aux, CameraEnd: c.CameraEnd}
		}
	case 7: // black hold, then the wipe reverses
		if c.Clock-c.StateStart > WipeBlackHoldMs {
			c.Flip = !c.Flip // +0x3E toggles every time state 7 expires
			if c.Closing {
				c.State, c.WipeOffset = 8, WipeWidth
			} else {
				c.State, c.WipeOffset = 6, -1
			}
		}
	}
}

// rampBars is the default-state alpha ramp of 0x6CA660: alpha += dt*rate/1000
// (dt = 30 when the step is >= 1000 ms), clamped to 0..255.
func (c *CutScene) rampBars(dt int, rate float64) {
	if dt >= 1000 {
		dt = 30
	}
	c.Alpha = min(max(c.Alpha+float64(dt)*rate/1000, 0), 255)
}

// finishOpen ends the opening wipe: camera track (state 1) or settled (2).
func (c *CutScene) finishOpen() {
	if c.CamMove {
		c.State, c.Until = 1, c.Clock+c.moveMs
	} else {
		c.State = 2
	}
}

// cutMoveMs is the cut_scene_move track length in ms.
func (w *WorldState) cutMoveMs() int64 {
	if w.CutMoveMs > 0 {
		return int64(w.CutMoveMs)
	}
	return DefaultCutMoveMs
}

// CutStateAt is the cut-scene state byte (0x65AFB0).
func (w *WorldState) CutStateAt(now int64) int { w.resolve(now); return w.Cut.State }

// startCut is 0x6CB9E0/0x6CAD50: refused while a cut scene runs. Without the
// wipe flag it settles in state 2 at once (move=false) or runs the camera
// track first; with it (last argument 1) the screen wipes to black first:
// state 6, hold in state 7 for at least 750 ms, state 8 opens onto the scene.
func (w *WorldState) startCut(now int64, move, wipe bool) bool {
	w.resolve(now)
	if w.Cut.Busy {
		return false
	}
	w.Cut = CutScene{Skip: w.Cut.Skip, Aux: w.Cut.Aux, CameraEnd: w.Cut.CameraEnd, Busy: true, Active: true, Clock: now, CamMove: move, moveMs: w.cutMoveMs()}
	switch {
	case wipe:
		c := &w.Cut
		c.Wipe, c.Closing, c.TexW = true, true, WipeTexW
		c.State, c.WipeOffset, c.Flip = 6, WipeWidth, false
	case move:
		w.Cut.State, w.Cut.Until = 1, now+w.cutMoveMs()
	default:
		w.Cut.State = 2
	}
	return true
}

// endCutCam is 0x6CC6A0: needs a running cut scene (+4; false otherwise). A
// second call while ending is ignored (returns true) unless the state is 2
// (+0x40). With the camera flag the cut_scene_play track back to the saved
// gameplay slot starts now (+0x13 = 1, state 4) and the cut scene, with its
// control lock (ctl+0x744), lasts until the bars have faded AND the track
// has finished (0x6CA660 default branch, 0x428AA0). With the wipe flag it
// wipes to black (state 8 rising), holds (7), then opens (6) and the cut
// scene is over; otherwise it fades out at 128 alpha/s (state 4).
func (w *WorldState) endCutCam(now int64, cam, wipe bool) bool {
	w.resolve(now)
	c := &w.Cut
	if !c.Busy {
		return false
	}
	if c.Ending && c.State != 2 {
		return true
	}
	c.Clock, c.Ending = now, true
	if cam {
		c.CamMove, c.Until = true, now+c.moveMs
	}
	if wipe {
		c.Wipe, c.Closing, c.TexW = true, false, WipeTexW
		c.State, c.WipeOffset, c.Flip = 8, -c.TexW, true
	} else {
		c.State, c.Alpha = 4, 255
	}
	return true
}

// EscapeCut is the Esc key of 0x6CA5C0 while a cut scene runs (+4): a cut
// scene started or ended with the wipe (+5/+6) is left alone unless it is
// settled (state 2); otherwise 0x6CC6A0(now, -128, camFlag 0, wipe +6). +6 is
// only set by an ending wipe, which never returns to state 2, so the Esc end
// is the plain fade [S]. A scene already ending is ignored by 0x6CC6A0's +0x40
// test (endCutCam). It reports whether the cut-scene object took the key (any
// running cut scene), so the in-game menu does not open.
func (w *WorldState) EscapeCut(now int64) bool {
	w.resolve(now)
	c := &w.Cut
	if !c.Busy {
		return false
	}
	if !c.Wipe || c.State == 2 {
		w.endCutCam(now, false, false)
	}
	return true
}

// dialogsDone is 0x63D7B0: no dialog is open, or every open dialog has
// finished; in DialogClickMode the latter also needs the player's click
// (manager+1).
func (w *WorldState) dialogsDone(now int64) bool {
	if len(w.Dialogs) == 0 {
		return true
	}
	if w.DialogClickMode && !w.dialogAdvance {
		return false
	}
	for i := range w.Dialogs {
		if !w.dialogFinished(&w.Dialogs[i], now) {
			return false
		}
	}
	return true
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

// formatArgs passes each script argument as its node value (0x649920 pushes
// the 4-byte value: int, float bits or string pointer) [C i65 9]: ints as int,
// strings as string. Floats go as float64 [H: the original's %Nf reads 8 bytes
// from the 4-byte slot and prints garbage; no shipped script formats a float].
func formatArgs(vs []Value) []any {
	out := make([]any, len(vs))
	for i, v := range vs {
		switch v.T {
		case fscript.Int:
			out[i] = v.I
		case fscript.Float:
			out[i] = v.F
		default:
			out[i] = v.S
		}
	}
	return out
}

// formatString is the headless fallback of the 0x5A31E0 positional format: %N<conv> (N 1..9, optional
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

// keyActionIDs is the complete 27-entry action-name -> 1-based DEFAULTK row
// table of get_key_string (0x65E0A0 -> 0x4CB5B0).
var keyActionIDs = map[string]int{
	"A_ATTACK":            0x0D,
	"B_ATTACK":            0x0E,
	"DEFEND":              0x0C,
	"ARROW_SHOOTING":      0x12,
	"INTERACT":            0x11,
	"RIDE":                0x11,
	"CHARACTER_INTERFACE": 0x23,
	"DOWN_ATTACK":         0x0C,
	"USE_HEAL_ITEM":       0x13,
	"COMBO_INTERFACE":     0x24,
	"SWITCH_CHARACTER":    0x18,
	"FORWARD":             0x04,
	"BACKWARD":            0x05,
	"TURN_LEFT":           0x08,
	"TURN_RIGHT":          0x09,
	"SHIFT_LEFT":          0x06,
	"SHIFT_RIGHT":         0x07,
	"SHIFT":               0x03,
	"SHIFT_CAMERA":        0x02,
	"ZOOM_IN":             0x30,
	"ZOOM_OUT":            0x31,
	"ENERGY_ATTACK":       0x0F,
	"SWITCH_JOAN":         0x19,
	"SWITCH_JEAN":         0x1A,
	"SWITCH_LA_HIRE":      0x1B,
	"GAME_OBJECTIVE_KEY":  0x28,
	"RTS_MODE":            0x17,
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
		w.EndLog = append(w.EndLog, EndOp{Add: true, Recno: w.EndCount, Clock: now(c)})
		return Int(w.EndCount), nil
	})
	ret1("set_end_condition_type", func(c *Ctx, a Args, w *WorldState) { ec(w, a.Int(0)).Type = a.Int(1) & 0xFF }) // 0x65A390
	r.reg("set_end_condition_enabled", func(c *Ctx, a Args) (Value, error) {                                       // 0x65A720
		w, e, v := ws(c), ec(ws(c), a.Int(0)), int(int16(a.Int(1)))
		if id := a.Int(0); id >= 1 && id <= w.EndCount {
			w.EndLog = append(w.EndLog, EndOp{Recno: id, On: v != 0, Clock: now(c), Stage: scenarioStage(c)})
		}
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
			w.endNote(a.Int(0), 1, now(c), scenarioStage(c))
		case s == "LOSE" && e.Finish != 2:
			e.Finish = 2
			w.event(now(c), "OBJECTIVE_LOSE", "", a.Int(0))
			w.endNote(a.Int(0), 2, now(c), scenarioStage(c))
		case s == "NORMAL" && e.Finish != 0:
			e.Finish = 0
			w.event(now(c), "OBJECTIVE_SHOW", "", a.Int(0))
			w.endNote(a.Int(0), 3, now(c), scenarioStage(c))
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
		// DAT_00A47BB4 = clamp(minute, calStart, calEnd) (0x590B00), then the
		// light state snaps to the schedule entry of that minute (0x4A5630).
		m, lo, hi := float64(w.StartDate[3]), float64(w.StartDate[4]), float64(w.StartDate[5])
		switch {
		case m < lo:
			m = lo
		case m > hi:
			m = hi
		}
		w.DayMinute, w.DayClock, w.DaySnap = float32(m), true, true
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
		// Slot 0 (the only form the tactic scripts use mid-mission: S5L1 l.3089,
		// S9L1 l.2682 / l.5773) hits neither branch and does nothing [C i63 Q7].
		k, u := a.Int(1), a.Int(0)
		if k != 1 && k != 2 {
			return
		}
		old := w.Main[1]
		w.Main[k] = u // slot 1: DAT_A47C36, slot 2: DAT_A5B9EC
		if k != 1 {
			return
		}
		// Slot 1 also: unit +0x102 = 0 (every spawned unit has 1, the hero 0),
		// the core rebind 0x42F9C0 (the previous controlled unit gets +0x102 =
		// 1 back [S: ctl[0] is the previous DAT_A47C36]), the player nation
		// DAT_A57FAE = unit +2, and camera slot 0 reset to the unit heading
		// (+0x1A, instant). It does NOT call 0x5639F0: the follow-camera target
		// camMgr+8 keeps the old unit [C i63 Q7]; harmless in shipped data,
		// where the call runs in init blocks before 0x41C810 sets camMgr+8.
		if uh, ok := c.Host.(UnitHost); ok {
			if old != 0 && old != u {
				if r := unitRec(uh, old); r != nil {
					r.s16(uSpawned, 1)
					uh.Touch(TabUnit, old)
				}
			}
			if r := unitRec(uh, u); r != nil {
				r.s16(uSpawned, 0)
				w.PlayerNation = r.i16(uNation)
				w.CameraHeading = c.Host.UnitDir(u)
				uh.Touch(TabUnit, u)
			}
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
				typ := a.Int(0) & 0xFF
				w.KillIface[i] = 1 + typ
				// 0x6DFE10 / 0x6E00B0: the counter types 0, 1 and 4 clear the
				// hit-point-bar byte +0x52 of every citizen.
				if typ == 0 || typ == 1 || typ == 4 {
					killIfaceCitizenBars(c, 0)
				}
				w.event(now(c), n, "", a.Int(0))
			}
		})
	}
	// 0x65E850 -> 0x6DFF10 and 0x65E900 -> 0x6E01D0. Slot 1 always closes;
	// slot 2 only when open. Both branches of either function set the
	// citizens' byte to 1 (the else-branch test "(t != 0 && t != 1) || t != 4"
	// is always true).
	ret1("end_kill_interface", func(c *Ctx, a Args, w *WorldState) {
		w.KillIface[0] = 0
		killIfaceCitizenBars(c, 1)
	})
	ret1("end_kill_interface_2", func(c *Ctx, a Args, w *WorldState) {
		if w.KillIface[1] != 0 {
			w.KillIface[1] = 0
			killIfaceCitizenBars(c, 1)
		}
	})
	ret1("call_gameover_msg", func(c *Ctx, a Args, w *WorldState) { // 0x65EBD0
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
		up := strings.ToUpper(a.Str(0))
		orig, ok := keyActionIDs[up] // 0x65E0A0: case-insensitive action lookup (i6)
		if !ok {
			return Str(""), nil
		}
		w := ws(c)
		if k, ok := w.KeyNames[up]; ok {
			return Str(k), nil
		}
		if w.KeyString != nil {
			return Str(w.KeyString(orig)), nil
		}
		return Str(up), nil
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
		if fm := ws(c).Format; fm != nil {
			return Str(fm(f, formatArgs(rest)...)), nil
		}
		return Str(formatString(f, rest)), nil
	})

	// ---- unit flags ----
	// The interact flag and stage are the unit's i16 +0x2E9 and +0x2E7
	// (0x655E30 / 0x655DE0, 0x655D80 / 0x655D30): hosts with unit records
	// keep them there, so the unit section of a save carries them.
	recI16 := func(name string, off int, f func(u *UnitFlags, v int)) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) {
			u := a.Int(0)
			if !c.Host.UnitValid(u) {
				return Int(1), nil
			}
			if rr := hostUnitRec(c, u); rr != nil {
				rr.s16(off, a.Int(1))
				c.Host.(UnitHost).Touch(TabUnit, u)
				return Int(1), nil
			}
			w := ws(c)
			fl := w.unit(u)
			f(&fl, a.Int(1))
			w.Units[u] = fl
			return Int(1), nil
		})
	}
	recGet := func(name string, off int, f func(u UnitFlags) int) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) {
			u := a.Int(0)
			if !c.Host.UnitValid(u) {
				return Int(0), nil
			}
			if rr := hostUnitRec(c, u); rr != nil {
				return Int(rr.i16(off)), nil
			}
			return Int(f(ws(c).unit(u))), nil
		})
	}
	recI16("set_can_interact_flag", uCanTalk, func(u *UnitFlags, v int) { u.CanInteract = int(int16(v)) }) // 0x655E30
	recGet("get_can_interact_flag", uCanTalk, func(u UnitFlags) int { return u.CanInteract })              // 0x655DE0
	recI16("set_interact_stage", uInterStage, func(u *UnitFlags, v int) { u.Stage = int(int16(v)) })       // 0x655D80
	recGet("get_interact_stage", uInterStage, func(u UnitFlags) int { return u.Stage })                    // 0x655D30
	// The bribe flag is unit +0x2EB, shared with is_unit_bribed, contain_team_member and
	// the set_units_*_can_bribe_flag built-ins; hosts with unit records use it.
	r.reg("set_can_bribe_flag", func(c *Ctx, a Args) (Value, error) { // 0x655E90: 2 (bribed) is final
		u := a.Int(0)
		if !c.Host.UnitValid(u) {
			return Int(1), nil
		}
		if rr := hostUnitRec(c, u); rr != nil {
			if rr.i16(uBribe) != 2 {
				rr.s16(uBribe, a.Int(1))
				c.Host.(UnitHost).Touch(TabUnit, u)
			}
			return Int(1), nil
		}
		w := ws(c)
		f := w.unit(u)
		if f.CanBribe != 2 {
			f.CanBribe = int(int16(a.Int(1)))
		}
		w.Units[u] = f
		return Int(1), nil
	})
	r.reg("get_can_bribe_flag", func(c *Ctx, a Args) (Value, error) { // 0x655F10
		u := a.Int(0)
		if !c.Host.UnitValid(u) {
			return Int(0), nil
		}
		v := ws(c).unit(u).CanBribe
		if rr := hostUnitRec(c, u); rr != nil {
			v = rr.i16(uBribe)
		}
		if v == 2 {
			return Int(0), nil
		}
		return Int(v), nil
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
		if rr := hostUnitRec(c, u); rr != nil { // +0x2F, shared with set_team_control_flag
			rr.s8(uControl, b2i(f.NoControl))
			c.Host.(UnitHost).Touch(TabUnit, u)
		}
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
		if rr := hostUnitRec(c, u); rr != nil { // +0x2E1, shared with set_team_prisoner
			rr.s8(uPrisoner, f.Prisoner)
			c.Host.(UnitHost).Touch(TabUnit, u)
		}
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
		if rr := hostUnitRec(c, u); rr != nil {
			rr.s8(uPrisoner, 0)
			rr.s8(uPrisoner2, 0)
			c.Host.(UnitHost).Touch(TabUnit, u)
		}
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
		rel := relAngleDeg(c.Host.UnitDir(u), x0, y0, x1, y1)
		return Int(ftol(rel)), nil
	})
	ret1("set_formation_pos", func(c *Ctx, a Args, w *WorldState) { // 0x658810
		w.Formation[a.Int(0)] = [4]float64{a.Float(1), a.Float(2), a.Float(3), a.Float(4)}
	})

	// ---- gates, walls, facilities ----
	gate := func(name string, f func(g *GateState, v int), sf func(s *structure.Structure, v int)) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) { // 0x6525F0/0x652520: -1 invalid item
			id := a.Int(0)
			if id == 0 {
				return Int(-1), nil
			}
			w := ws(c)
			g := w.Gates[id]
			f(&g, int(int8(a.Int(1))))
			w.Gates[id] = g
			if s := structOf(c.Host)(id); s != nil && s.Proto.Class == structure.ClassGate {
				sf(s, int(int8(a.Int(1))))
			}
			return Int(int(int8(a.Int(1)))), nil
		})
	}
	gate("set_gate_invincible", func(g *GateState, v int) { g.Invincible = v },
		func(s *structure.Structure, v int) { s.Invulnerable = v != 0 }) // gate +0xCF
	gate("set_gate_need_key", func(g *GateState, v int) { g.NeedKey = v },
		func(s *structure.Structure, v int) { s.NeedKey = v }) // gate +0xCE
	r.reg("set_wall_invincible", func(c *Ctx, a Args) (Value, error) { // 0x650F40
		if a.Int(0) == 0 {
			return Int(-1), nil
		}
		ws(c).Walls[a.Int(0)] = int(int8(a.Int(1)))
		if s := structOf(c.Host)(a.Int(0)); s != nil && s.Proto.Class == structure.ClassWall {
			s.Invulnerable = int8(a.Int(1)) != 0 // wall +0xE6
		}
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
		for n, rec := range ws(c).Names { // 0x7C07B0 is case-insensitive
			if strings.EqualFold(n, a.Str(0)) {
				return Int(rec), nil
			}
		}
		return Int(0), nil
	})
	r.reg("search_recruit_list_by_code", func(c *Ctx, a Args) (Value, error) { // 0x65B7C0 -> 0x4CAD00
		code := a.Str(0)
		if code == "" {
			return Int(0), nil
		}
		if rl, ok := c.Host.(RecruitLister); ok {
			return Int(rl.RecruitListID(code)), nil
		}
		// Without unit\recruit.res the original finds no entry: 0 [C:
		// 0x4CAD00, i53]; ids a script set earlier are kept.
		id := ws(c).Recruit[code]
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
		if g, ok := c.Host.(GarrisonHost); ok { // 0x467EA0(type, group, n, level) (i31 4.2)
			g.GarrisonMember(s16(a.Int(0)), s16(a.Int(1)), s16(a.Int(2)), s16(a.Int(3)), s16(a.Int(4)))
		}
	})
	fac("set_barrack_captured", func(c *Ctx, a Args, f *Facility) { f.Captured = a.Int(1) == 1 || f.Captured }) // 0x654C80
	fac("reset_spawn_count_in_facility", func(c *Ctx, a Args, f *Facility) { f.Spawned = 0 })                   // 0x6541D0
	fac("set_recruit_level", func(c *Ctx, a Args, f *Facility) { f.RecruitLevel = a.Int(1) & 0xFF })            // 0x654C20
	fac("set_parking_dir", func(c *Ctx, a Args, f *Facility) { f.Parking = a.Int(1) })                          // 0x654830
	fac("barrack_set_recruit_list", func(c *Ctx, a Args, f *Facility) {
		f.Recruit, f.RecruitList = [3]int{a.Int(1), a.Int(2), a.Int(3)}, true
	})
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
		w.dialogAdvance = false
		w.NextDialog++
		txt := a.Str(1)
		d := Dialog{ID: w.NextDialog, Unit: a.Int(0), Text: txt, Script: c.ScriptPath, Start: t, Choices: choices}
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
		var fl []bool
		for i := 2; i < len(a); i += 2 {
			ch = append(ch, a.Str(i))
			fl = append(fl, i+1 < len(a) && a.Int(i+1) != 0)
		}
		id := open(c, a, w, ch)
		if n := len(w.Dialogs); n > 0 {
			w.Dialogs[n-1].ChoiceFlags = fl
		}
		return id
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
				w.Dialogs[i].VoiceScript = c.ScriptPath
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
	p[0x13F] = func(c *Ctx, a Args) bool { // 0x63D860: until the player clicked a choice
		w, t := ws(c), now(c)
		for i := range w.Dialogs {
			if w.Dialogs[i].ID != a.Int(0) && len(a) > 0 {
				continue
			}
			if d := &w.Dialogs[i]; d.Choice == 0 && len(d.Choices) > 0 {
				// With a UI the click calls ChooseDialog; the harness picks
				// the first choice once the text has been shown.
				if w.Cut.Skip || (!w.ManualClose && w.dialogFinished(d, t)) {
					d.Choice = 1
				} else {
					return false
				}
			}
		}
		return true
	}

	// ---- attention messages ----
	attention := func(name string) {
		r.reg(name, func(c *Ctx, a Args) (Value, error) { // 0x65CEA0 / 0x65CF00 -> 0x4AD710 "TMESS"
			w, t := ws(c), now(c)
			if a.Str(0) == "" {
				return Int(0), nil
			}
			speaker, byUnit, unit := "", false, 0
			if len(a) > 1 {
				switch {
				case name == "attention_call_message" && a.Int(1) != 0:
					speaker = "TMESS" // dis 0x64D7D9-0x64D7F3 -> 0x65CEA0(text, arg 2)
				case name == "attention_call_message_2" && a[1].T == fscript.String:
					speaker = a.Str(1) // dis 0x64D9F5-0x64DA27: argument type 3 -> 0x65CF00(text, name, voice)
				case name == "attention_call_message_2" && a[1].T == fscript.Int:
					// dis 0x64DA37-0x64DA69: argument type 1 -> 0x65CF40(text,
					// unit, voice) -> 0x4AD9A0, the record of ctor 0x4AB330.
					byUnit, unit = true, a.Int(1)
				case name == "attention_call_message_2":
					// dis 0x64DA41-0x64DA45: neither type 3 nor 1 jumps past
					// both calls, so no message is raised.
					return Int(0), nil
				}
			}
			w.NextMsg++
			w.Attention = append(w.Attention, AttentionMsg{ID: w.NextMsg, Text: a.Str(0), Until: t + AttentionMs,
				Speaker: speaker, ByUnit: byUnit, Unit: unit})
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
	r.reg("start_cut_scene", startCut)              // 0x649920 case 0x128 -> 0x65AEF0 / 0x65AE60
	r.reg("start_cut_scene_2", startCut)            // case 0x129 (same handlers)
	endCut := func(c *Ctx, a Args) (Value, error) { // 0x65AFF0 (camFlag, wipeFlag) -> 0x6CC6A0(now, -128.0, camFlag, wipeFlag)
		w, t := ws(c), now(c)
		cam, wipe := len(a) > 0 && a.Int(0) != 0, len(a) > 1 && a.Int(1) == 1
		ok := w.endCutCam(t, cam, wipe)
		if ok && cam {
			w.Camera = append(w.Camera, CameraCmd{Clock: t, Name: c.Call.Name, Args: argStrings(a), Move: true, Return: true, Wipe: wipe})
		}
		return Bool(ok), nil
	}
	r.reg("end_cut_scene", endCut)
	r.reg("end_cut_scene_2", endCut)                                  // same handler
	r.reg("set_cut_scene_flag", func(c *Ctx, a Args) (Value, error) { // 0x65ADE0
		if a.Int(0) == 1 {
			return Bool(ws(c).startCut(now(c), false, false)), nil
		}
		return Bool(ws(c).endCutCam(now(c), false, false)), nil
	})
	r.reg("get_cut_scene_flag", func(c *Ctx, a Args) (Value, error) { return Bool(ws(c).Cut.Active), nil }) // 0x65B130
	r.reg("change_camera_in_cut_scene", func(c *Ctx, a Args) (Value, error) {                               // 0x65B030 / 0x65B070 -> 0x6CD720 / 0x6CCF00 (5 / 7 arguments)
		// The dispatcher (0x649920 case 0x12E, dis 0x64CEE7-0x64CFC0) takes
		// the unit form for exactly 5 arguments and otherwise reads arguments
		// 1..7 for 0x65B070. A missing one comes back from 0x41B3F0 as a null
		// node that is read at +0x10, so 1-4 or 6 arguments fault there,
		// before any cut-scene state is touched. [PORT] such a call returns 0
		// and changes nothing; arguments past the 7th are not read.
		if len(a) != 5 && len(a) < 7 {
			return Int(0), nil
		}
		w, t := ws(c), now(c)
		w.resolve(t)
		// Refused unless settled (2) or black (7), running (+4), and not ending:
		// end_cut_scene sets the fade rate +7 to -128.0 (0x6CAB90) and 0x6CCF00
		// needs +7 >= 0.
		if (w.Cut.State != 2 && w.Cut.State != 7) || !w.Cut.Busy || w.Cut.Ending {
			return Int(0), nil
		}
		// The five-argument form (move, unit, dist, hdir, vdir) is 0x65B030 ->
		// 0x6CD720: after the same gates an invalid unit (0x428B70) gives 0
		// with nothing changed, else the target is the unit's position
		// (0x4FEDB0) with z + 50.0 (0x9CFC18) and the camera is built like the
		// pose form's (same 15-key fill). The seven-argument form is 0x65B070
		// -> 0x6CCF00 with the target (x, y, z) given.
		var pose [6]float64
		switch {
		case len(a) == 5:
			uh, ok := c.Host.(UnitHost)
			if !ok {
				return Int(0), nil
			}
			ur := unitRec(uh, s16(a.Int(1)))
			if ur == nil {
				return Int(0), nil
			}
			pose = [6]float64{float64(ur.f32(uPos)), float64(ur.f32(uPos + 4)), float64(ur.f32(uPos+8) + float32(50.0)),
				a.Float(2), a.Float(3), a.Float(4)}
		default:
			pose = [6]float64{a.Float(1), a.Float(2), a.Float(3), a.Float(4), a.Float(5), a.Float(6)}
		}
		// 0x6CCF00 (move, x, y, z, dist, hdir, vdir): move 0 cuts at once (state 2,
		// state 7 is kept so the wipe hold goes on), move != 0 runs the track (3).
		move := a.Int(0) != 0
		if move {
			w.Cut.CamMove = true
			w.Cut.State, w.Cut.Until = 3, t+w.cutMoveMs()
		} else {
			w.Cut.CamMove = false
			if w.Cut.State != 7 {
				w.Cut.State = 2
			}
		}
		cmd := CameraCmd{Clock: t, Name: "change_camera", Args: argStrings(a), Move: move, HasPose: true, Pose: pose}
		w.Camera = append(w.Camera, cmd)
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
		// 0x428850 [C: i53; dis 0x4288AB-0x4288D4]: the named stage .cm
		// track must be animated (type 1); start = now + delay, end = start
		// + ftol(lastKey.time / speed) (fild +0x9E, fdivs +0x46). With loop
		// (+0x44) the window shifts at its end forever. The shipped call
		// (S2L1 "joan_cut_scene_1", speed 1.0) runs 52000 ms. [PORT] a missing
		// name reads a garbage record in the original; the port returns 0.
		w, t := ws(c), now(c)
		ms, ok := w.CameraTrackMs[strings.ToLower(a.Str(1))]
		if !ok {
			return Int(0), nil
		}
		start := t + int64(a.Int(2))
		w.Cut.CameraEnd = start + int64(ftolF(float64(ms)/float64(float32(a.Float(3)))))
		if a.Int(4) != 0 {
			w.Cut.CameraEnd = math.MaxInt64
		}
		w.Camera = append(w.Camera, CameraCmd{Clock: t, Name: "cut_scene_camera", Args: argStrings(a)})
		return Int(1), nil
	})

	// ---- modal interfaces ----
	r.reg("start_buy_interface", func(c *Ctx, a Args) (Value, error) { // 0x653890: shop and seller must be valid
		if a.Int(0) == 0 || !c.Host.UnitValid(a.Int(1)) {
			return Int(0), nil
		}
		w := ws(c)
		w.Buy = Modal{Open: true, Since: now(c)}
		w.BuyShop, w.BuySeller = a.Int(0), a.Int(1)
		w.event(now(c), "BUY", "", a.Int(0), a.Int(1))
		return Int(1), nil
	})
	ret1("show_scenario_brief", func(c *Ctx, a Args, w *WorldState) { // 0x65EE60
		w.Brief = Modal{Open: true, Since: now(c)}
		w.event(now(c), "BRIEF", "")
	})
	ret1("show_letter_interface", func(c *Ctx, a Args, w *WorldState) { // 0x65F910
		w.Letter = Modal{Open: true, Since: now(c)}
		w.LetterItem = a.Int(0)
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
	// The wipe flag is the final parameter of the full form: argument 7 of the
	// unit form (flag, move, unit, dist, hdir, vdir, wipe; 0x6CB9E0) and
	// argument 9 of the coordinate form (flag, move, x, y, z, dist, hdir, vdir,
	// wipe; 0x6CAD50). A shorter call ends in a camera angle, never a flag [H:
	// the unsupplied byte reads as 0].
	wipe := false
	switch {
	case len(a) >= 9:
		wipe = a.Int(8) == 1
	case len(a) == 7:
		wipe = a.Int(6) == 1
	}
	if !w.startCut(t, a.Int(1) != 0, wipe) {
		return Int(0), nil
	}
	cmd := CameraCmd{Clock: t, Name: c.Call.Name, Args: argStrings(a), Move: a.Int(1) != 0}
	switch {
	case len(a) >= 8: // coordinate form: flag, move, x, y, z, dist, hdir, vdir[, wipe]
		cmd.HasPose, cmd.Pose = true, [6]float64{a.Float(2), a.Float(3), a.Float(4), a.Float(5), a.Float(6), a.Float(7)}
	case len(a) >= 6: // unit form: flag, move, unit, dist, hdir, vdir[, wipe]
		if ui, ok := c.Host.(WorldUnitInfo); ok {
			if x, y, z, ok := ui.WorldUnitPos(a.Int(2)); ok {
				cmd.HasPose, cmd.Pose = true, [6]float64{x, y, z + 50, a.Float(3), a.Float(4), a.Float(5)}
			}
		}
	}
	w.Camera = append(w.Camera, cmd)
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

// hostUnitRec is the unit's packed record when the host has one (nil for the
// bare test hosts, whose per-unit flags then live in WorldState.Units).
func hostUnitRec(c *Ctx, u int) rec {
	if h, ok := c.Host.(UnitHost); ok {
		return unitRec(h, u)
	}
	return nil
}

// EndNoteKey is the EndOp.Note of the objective banner key.
const EndNoteKey = 4

// endNote logs a banner notification of set_end_condition_finish for the
// section 17 replay (0x65A4A0 -> 0x707960 / 0x707B20 / 0x707400) [C i63 Q3.4].
func (w *WorldState) endNote(id, note int, clock int64, stage int) {
	if id >= 1 && id <= w.EndCount {
		w.EndLog = append(w.EndLog, EndOp{Recno: id, Note: note, Clock: clock, Stage: stage})
	}
}

// killIfaceCitizenBars is the unit loop shared by the kill interface
// (0x6DFE10, 0x6DFF10, 0x6E00B0, 0x6E01D0): every valid unit whose type
// class (+2) is 0 and that owns a hit-point-bar object (+0x31D) gets that
// object's byte +0x52 set to v, the byte set_unit_hide_hit_point_bar_flag
// (0x652DE0) writes; it is kept as the same side state.
func killIfaceCitizenBars(c *Ctx, v int) {
	h, ok := c.Host.(UnitHost)
	if !ok {
		return
	}
	for u := h.Slots(TabUnit); u >= 1; u-- {
		r := unitRec(h, u)
		if r == nil || h.UnitTypeInfo(r.i16(uType)).Class != 0 || r.u32(0x31D) == 0 {
			continue
		}
		h.Side().Set("hpbarhide:"+itoa(u), v)
	}
}
