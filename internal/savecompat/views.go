package savecompat

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Typed views over the section records (M12, docs/ghidra/i11-save-state.md).
// Each section has a view struct holding the fields the original owns and a
// pair XFromView / ViewFromX. The builders start from a ZERO record, never from
// a retail shadow, so a synthesized save contains only modelled state. The
// views import nothing but the standard library: the engine maps live state to
// them (docs/07 layering).

func put32(b []byte, off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
func put16(b []byte, off int, v uint16) { binary.LittleEndian.PutUint16(b[off:], v) }
func get32(b []byte, off int) uint32    { return binary.LittleEndian.Uint32(b[off:]) }

// cstr reads a NUL-terminated string from a fixed char array.
func cstr(b []byte) string {
	if i := indexZero(b); i >= 0 {
		b = b[:i]
	}
	return DecodeCP1252(b)
}

func indexZero(b []byte) int {
	for i, c := range b {
		if c == 0 {
			return i
		}
	}
	return -1
}

// putCStr stores s into a fixed char array, NUL-terminated and truncated.
func putCStr(dst []byte, s string) error {
	enc := EncodeCP1252(s)
	if len(enc) > len(dst)-1 {
		return fmt.Errorf("string %q does not fit in %d bytes", s, len(dst)-1)
	}
	clear(dst)
	copy(dst, enc)
	return nil
}

// ---------------------------------------------------------------- section 1

// CalendarView is the 0x50-byte game-date object (section 1, owner 0xA47BA8).
type CalendarView struct {
	DayNumber     int32 // +0 and +8: Julian day number of the game date
	Year          int32 // +4 and +0x18
	Month, Day    int32 // +0x14, +0x10
	Minutes       float32
	MinutesPerDay float32 // +0x20, 1440 when zero
	WallClock     int32   // +0x3C unix time at save (the reader overwrites it)
	PlaySeconds   int32   // +0x40 accumulated play seconds
}

// JulianDayNumber is the Gregorian calendar day number the original stores
// (1429-04-29 = 0x223A26).
func JulianDayNumber(y, m, d int) int32 {
	a := (14 - m) / 12
	yy := y + 4800 - a
	mm := m + 12*a - 3
	return int32(d + (153*mm+2)/5 + 365*yy + yy/4 - yy/100 + yy/400 - 32045)
}

// NewCalendarView builds the view for a game date.
func NewCalendarView(y, m, d int, minutes float32, playSeconds int32, wall int32) CalendarView {
	return CalendarView{DayNumber: JulianDayNumber(y, m, d), Year: int32(y), Month: int32(m), Day: int32(d),
		Minutes: minutes, MinutesPerDay: 1440, WallClock: wall, PlaySeconds: playSeconds}
}

// CalendarRec encodes the section 1 record.
func CalendarRec(v CalendarView) []byte {
	b := make([]byte, 0x50)
	put32(b, 0, uint32(v.DayNumber))
	put32(b, 4, uint32(v.Year))
	put32(b, 8, uint32(v.DayNumber))
	put32(b, 0xC, math.Float32bits(v.Minutes))
	put32(b, 0x10, uint32(v.Day))
	put32(b, 0x14, uint32(v.Month))
	put32(b, 0x18, uint32(v.Year))
	mpd := v.MinutesPerDay
	if mpd == 0 {
		mpd = 1440
	}
	put32(b, 0x20, math.Float32bits(mpd))
	put32(b, 0x3C, uint32(v.WallClock))
	put32(b, 0x40, uint32(v.PlaySeconds))
	// +0x48 = 0x57FEF0(year, month, day): Gregorian day of the year (29 Apr 1429 = 0x77).
	doy := uint32(0x77)
	if v.Year > 0 && v.Month >= 1 && v.Month <= 12 && v.Day >= 1 {
		doy = uint32(time.Date(int(v.Year), time.Month(v.Month), int(v.Day), 0, 0, 0, 0, time.UTC).YearDay())
	}
	put32(b, 0x48, doy)
	return b
}

// ViewFromCalendar decodes the section 1 record.
func ViewFromCalendar(b []byte) CalendarView {
	return CalendarView{
		DayNumber: int32(get32(b, 0)), Year: int32(get32(b, 4)), Day: int32(get32(b, 0x10)), Month: int32(get32(b, 0x14)),
		Minutes: math.Float32frombits(get32(b, 0xC)), MinutesPerDay: math.Float32frombits(get32(b, 0x20)),
		WallClock: int32(get32(b, 0x3C)), PlaySeconds: int32(get32(b, 0x40)),
	}
}

// ---------------------------------------------------------------- section 2

// SysView is section 2 (sys object 0xA50088).
type SysView struct {
	Speed      float32 // +0x44, 1.0 normally
	SavedSpeed int16   // +0x48
	Running    uint8   // +0x4A (forced 1 after load)
	ClockMs    uint32  // +0x32 game clock
}

// SysRecs encodes the four section 2 records.
func SysRecs(v SysView) [][]byte {
	a := make([]byte, 4)
	put32(a, 0, math.Float32bits(v.Speed))
	b := make([]byte, 2)
	put16(b, 0, uint16(v.SavedSpeed))
	d := make([]byte, 4)
	put32(d, 0, v.ClockMs)
	return [][]byte{a, b, {v.Running}, d}
}

// ViewFromSys decodes section 2.
func ViewFromSys(r [][]byte) SysView {
	return SysView{Speed: math.Float32frombits(get32(r[0], 0)), SavedSpeed: int16(binary.LittleEndian.Uint16(r[1])),
		Running: r[2][0], ClockMs: get32(r[3], 0)}
}

// EndingProgressDefault is the only value seen in section 5 (S12 table).
const EndingProgressDefault uint32 = 0x0A

// ---------------------------------------------------------------- 15/16/17

// ControllerView is the part of section 15 (controller object 0xA5B9E8, then
// the 0x28-byte camera slot copy 0x423FE0) that survives a load (the whole
// 0x126E block is copied back over the controller after the reset 0x42DE70
// of the load 0x41EA60, so +0xC4/+0xC5/+0xC9 come back as saved): the reader
// 0x485930 post-processes the block with 0x485990, which zeroes +0x18, +0x7C,
// +0x82, +0x86, +0x8E..+0x91, +0x9B, +0x1261, +0x1265, +0x126A, forces
// +0x92..+0x95 = 1 and +0xAC = 1 (modes other than 2 and 4), so those bytes are
// never state. The rest of the 0x126E block (timestamps, hero codes, cut-scene
// strings) is written as zeros in a fresh save.
type ControllerView struct {
	MainChar      int32   // +0 main character recno
	CommandPoints int32   // +8
	Mode          int32   // +0x10 current mode = 0x42E040 argument (control scheme 0 K, 1 J, 3 FPS; 4 RTS)
	PrevMode      int32   // +0x14 mode before the last switch (0 after the reset)
	ComboLevel    uint8   // +0x9D
	Mounted       uint8   // +0xC4 MOUNTED (0x43C7D0 sets, 0x43C920 / 0x43C500 clear)
	RideDesired   float32 // +0xC5 last moving-horse desired heading, radians (0x43DAB0, read by 0x43EF30)
	RideHeading   float32 // +0xC9 ride heading in degrees (0x43C480 at mount, 0x43D7A0 per issue)
	RTSDistance   float32 // +0xED remembered RTS camera distance (700.0 after the reset 0x42DE70)
	// Camera is the 0x28 camera slot copy: dword 0 unknown, 1..3 pivot x y z,
	// 4 heading and 5 pitch in radians, 6 roll, 7 distance, 8 and 9 = 1.0.
	Camera [10]float32
}

// ControllerResetRTSDistance is the value 0x42DE70 stores at +0xED.
const ControllerResetRTSDistance float32 = 700

// ControllerRecs encodes the two section 15 records.
func ControllerRecs(v ControllerView) [][]byte {
	a := make([]byte, 0x126E)
	put32(a, 0, uint32(v.MainChar))
	put32(a, 8, uint32(v.CommandPoints))
	put32(a, 0x10, uint32(v.Mode))
	put32(a, 0x14, uint32(v.PrevMode))
	a[0x9D] = v.ComboLevel
	a[0xC4] = v.Mounted
	putF32(a, 0xC5, v.RideDesired)
	putF32(a, 0xC9, v.RideHeading)
	putF32(a, 0xED, v.RTSDistance)
	c := make([]byte, 0x28)
	for i, f := range v.Camera {
		putF32(c, 4*i, f)
	}
	return [][]byte{a, c}
}

// ViewFromController decodes the understood part of section 15.
func ViewFromController(r [][]byte) ControllerView {
	v := ControllerView{MainChar: int32(get32(r[0], 0)), CommandPoints: int32(get32(r[0], 8)), Mode: int32(get32(r[0], 0x10)),
		PrevMode: int32(get32(r[0], 0x14)), ComboLevel: r[0][0x9D], Mounted: r[0][0xC4],
		RideDesired: math.Float32frombits(get32(r[0], 0xC5)), RideHeading: math.Float32frombits(get32(r[0], 0xC9)),
		RTSDistance: math.Float32frombits(get32(r[0], 0xED))}
	if len(r) > 1 && len(r[1]) >= 0x28 {
		for i := range v.Camera {
			v.Camera[i] = math.Float32frombits(get32(r[1], 4*i))
		}
	}
	return v
}

// LightView is section 16: 8 dwords (+0x58C..+0x5A8 of the owner), the active
// 0x18C light-stage record and the two 0x194 weather records. The stage layout
// is built by LightStageRec; the words come from LightWords (RollWeather) and
// the weather records are zero before the first light tick, else
// WeatherDefaultsRec (docs/ghidra/i13-save-remaining.md §1).
type LightView struct {
	Words   [8]uint32
	Stage   []byte // 0x18C or nil
	Weather [2][]byte
}

// DefaultLightWords are the dwords equal in all retail saves (word 1 = 0.7f).
var DefaultLightWords = [8]uint32{0, 0x3F333333}

// LightRecs encodes the eleven section 16 records.
func LightRecs(v LightView) ([][]byte, error) {
	var out [][]byte
	for _, w := range v.Words {
		b := make([]byte, 4)
		put32(b, 0, w)
		out = append(out, b)
	}
	for i, sz := range []int{0x18C, 0x194, 0x194} {
		b := make([]byte, sz)
		var src []byte
		if i == 0 {
			src = v.Stage
		} else {
			src = v.Weather[i-1]
		}
		if len(src) > sz {
			return nil, fmt.Errorf("light block %d is %d bytes, max %d", i, len(src), sz)
		}
		copy(b, src)
		out = append(out, b)
	}
	return out, nil
}

// HudView is section 17 (nine records): the objective banner list, see
// ObjectiveList.Hud.
type HudView struct{ Recs [9][]byte }

// HudRecs encodes the nine section 17 records.
func HudRecs(v HudView) ([][]byte, error) {
	var out [][]byte
	for i, sz := range FixedSectionRecSizes[17] {
		b := make([]byte, sz)
		if len(v.Recs[i]) > sz {
			return nil, fmt.Errorf("hud record %d is %d bytes, max %d", i, len(v.Recs[i]), sz)
		}
		copy(b, v.Recs[i])
		out = append(out, b)
	}
	return out, nil
}

// ---------------------------------------------------------------- section 4

// Offsets inside B (0xA58F90, 0x745 bytes) [i11 §4.1].
const (
	bHeroes       = 0x05
	bAutoPending  = 0x06
	bBackup       = 0x07
	bMission      = 0x17
	bStage        = 0x1B
	bTarget       = 0x1F
	bStageCount   = 0x23
	bEmbedded     = 0x2B
	bStartClock   = 0x1DD
	bCountTime    = 0x1E1
	bPlayMs       = 0x1F1
	bCitizenKill  = 0x1FD
	bFCitizenKill = 0x209
	bHouseBurnt   = 0x215
	bBribed       = 0x219
	bBribedCost   = 0x21D
	bBribedKills  = 0x221
	bGoldCrates   = 0x226
	bTotalFood    = 0x22A
	bFoodCrates   = 0x22E
	bFoodPicked   = 0x232
	bFoodCan      = 0x236
	bObjMenu      = 0x237
	bCitizenSaved = 0x238
	bObjCount     = 0x23C
	bRescue       = 0x240
	bRescueLimit  = 0x244
	bReputation   = 0x248
	bGenerals     = 0x24C
	bGeneralCount = 0x28C
	bChallenge    = 0x29F
	bResult       = 0x308
	bObjRecs      = 0x30B
	bStopUnits    = 0x71B
	bListAPtr     = 0x71C
	bListACap     = 0x724
	bListBPtr     = 0x728
	bListBCap     = 0x730
	bGold         = 0x734
	bDelayWin     = 0x738
	bWinSince     = 0x73C
	bTotalPlayMs  = 0x740

	// MaxEndConditions is the number of objective slots inline in B.
	MaxEndConditions = 40
	// ListCapSlack is the capacity the reader allocates over the count.
	ListCapSlack = 10

	// stage record offsets
	stName      = 0
	stUni       = 0x41
	stScript    = 0x82
	stDesc      = 0xC3
	stObj       = 0x104
	stMap       = 0x145
	stVM        = 0x186
	stBits      = 0x18A
	stValue     = 0x19A
	stTitle     = 0x19E
	stSubtitle  = 0x1A2
	stLimit     = 0x1A6
	stRemaining = 0x1AA
	stMode      = 0x1AE
)

// StageView is one stage record (elem1B2) [i11 §4.4].
type StageView struct {
	World, Uni, Script, Desc, Obj, Map string
	Bits                               [4]uint32 // +0x18A: scenario bit bank, event banks 1..3
	Value                              int32     // +0x19A set_scenario_stage value
	Title, Subtitle                    string    // "" = absent
	TimeLimit, Remaining               int32     // -1 = none
	Mode                               int32     // 0 normal 1 interact 2 training 3 battle
}

// EndCondView is one objective (obj1A) [i11 §4.3].
type EndCondView struct {
	Type                 uint8
	Desc, Link           string
	DescSet, LinkSet     bool
	Finish, Para1, Para2 int16
	Enabled              int16
	Gold, Exp            int32
	Paid                 bool
}

// BattleView is the typed content of section 4 (B, S, stage records,
// objectives and the two id lists).
type BattleView struct {
	Mission, Stage, TargetStage int32
	HeroesAvailable             bool // B+5: profile heroes can be loaded (mission >= 2)
	AutoSavePending             bool // B+6
	FlagBackup                  [4]uint32
	Stages                      []StageView

	StartClock uint32
	CountTime  [3]uint32
	PlayMs     uint32 // B+0x1F1 mission play time

	CitizenKilled, FCitizenKilled, HouseBurnt uint32
	Bribed, BribedCost, BribedKills           uint32
	GoldCrates, TotalFood, FoodCrates         uint32
	FoodPicked                                uint32
	FoodCanBePicked, ObjMenuOpened            bool
	CitizenSaved, ObjCountTime                uint32
	RescueCount, RescueLimit                  uint32
	Reputation                                int32
	Generals                                  [31]int16
	GeneralCount                              int16
	Challenge                                 [0x69]byte // B+0x29F..0x307
	Result                                    uint8      // 0 playing 1 won 2 lost
	EndConds                                  []EndCondView
	StopUnits                                 uint8
	ListA, ListB                              []uint16

	Gold           int32
	DelayBeforeWin uint32
	WinSince       uint32
	TotalPlayMs    uint32
}

func stageRec(v StageView) (StageRec, error) {
	var e StageRec
	for _, f := range []struct {
		off int
		s   string
	}{{stName, v.World}, {stUni, v.Uni}, {stScript, v.Script}, {stDesc, v.Desc}, {stObj, v.Obj}, {stMap, v.Map}} {
		if err := putCStr(e.Rec[f.off:f.off+0x41], f.s); err != nil {
			return e, err
		}
	}
	for i, b := range v.Bits {
		put32(e.Rec[:], stBits+4*i, b)
	}
	// +0x19A is what the retail init{} guard tests (get_scenario_stage == 0
	// runs the one-time setup). A save written after init must carry >= 1.
	val := v.Value
	if val < 1 {
		val = 1
	}
	put32(e.Rec[:], stValue, uint32(val))
	put32(e.Rec[:], stLimit, uint32(v.TimeLimit))
	put32(e.Rec[:], stRemaining, uint32(v.Remaining))
	put32(e.Rec[:], stMode, uint32(v.Mode))
	if v.Subtitle != "" && v.Title == "" {
		return e, fmt.Errorf("stage subtitle without title (the original writer reads the first pointer)")
	}
	if v.Title != "" {
		put32(e.Rec[:], stTitle, 1)
		e.Str1 = append(EncodeCP1252(v.Title), 0)
	}
	if v.Subtitle != "" {
		put32(e.Rec[:], stSubtitle, 1)
		e.Str2 = BuggyStr2(string(EncodeCP1252(v.Title)), string(EncodeCP1252(v.Subtitle)))
	}
	return e, nil
}

func viewStage(e *StageRec) StageView {
	r := e.Rec[:]
	v := StageView{
		World: cstr(r[stName:]), Uni: cstr(r[stUni:]), Script: cstr(r[stScript:]), Desc: cstr(r[stDesc:]),
		Obj: cstr(r[stObj:]), Map: cstr(r[stMap:]),
		Value: int32(get32(r, stValue)), TimeLimit: int32(get32(r, stLimit)), Remaining: int32(get32(r, stRemaining)),
		Mode: int32(get32(r, stMode)),
	}
	for i := range v.Bits {
		v.Bits[i] = get32(r, stBits+4*i)
	}
	if len(e.Str1) > 0 {
		v.Title = DecodeCP1252(e.Str1[:len(e.Str1)-1])
	}
	if len(e.Str2) > 0 {
		// The writer bug stores the first string's bytes, so the subtitle text
		// cannot be recovered; only its length survives.
		v.Subtitle = strings.Repeat(" ", len(e.Str2)-1)
	}
	return v
}

func endCondRec(c EndCondView) Objective {
	var o Objective
	b := o.Rec[:]
	b[0] = c.Type
	if c.DescSet || c.Desc != "" {
		put32(b, 1, 1)
		o.Str1 = append(EncodeCP1252(c.Desc), 0)
	}
	if c.LinkSet || c.Link != "" {
		put32(b, 5, 1)
		o.Str2 = append(EncodeCP1252(c.Link), 0)
	}
	put16(b, 9, uint16(c.Finish))
	put16(b, 0xB, uint16(c.Para1))
	put16(b, 0xD, uint16(c.Para2))
	put16(b, 0xF, uint16(c.Enabled))
	put32(b, 0x11, uint32(c.Gold))
	put32(b, 0x15, uint32(c.Exp))
	if c.Paid {
		b[0x19] = 1
	}
	return o
}

func viewEndCond(o *Objective) EndCondView {
	b := o.Rec[:]
	c := EndCondView{Type: b[0], Finish: le16at(b, 9), Para1: le16at(b, 0xB), Para2: le16at(b, 0xD), Enabled: le16at(b, 0xF),
		Gold: int32(get32(b, 0x11)), Exp: int32(get32(b, 0x15)), Paid: b[0x19] != 0}
	if len(o.Str1) > 0 {
		c.DescSet, c.Desc = true, DecodeCP1252(o.Str1[:len(o.Str1)-1])
	}
	if len(o.Str2) > 0 {
		c.LinkSet, c.Link = true, DecodeCP1252(o.Str2[:len(o.Str2)-1])
	}
	return c
}

// BattleFromView builds section 4 from the typed view. Invariants kept: S is
// B[0x17:0x2A0] and written twice, the embedded stage record is zero, counts
// are real, list capacities are count+10 (the reader's allocation).
func BattleFromView(v BattleView) (*BattleSnapshot, error) {
	if len(v.EndConds) > MaxEndConditions {
		return nil, fmt.Errorf("%d end conditions, max %d", len(v.EndConds), MaxEndConditions)
	}
	if v.Mission != 0 && (v.Stage < 1 || int(v.Stage) > len(v.Stages)) {
		return nil, fmt.Errorf("stage index %d outside 1..%d", v.Stage, len(v.Stages))
	}
	s := &BattleSnapshot{}
	b := s.B[:]
	for i := 0; i < 5; i++ {
		b[i] = 1
	}
	if v.HeroesAvailable {
		b[bHeroes] = 1
	}
	if v.AutoSavePending {
		b[bAutoPending] = 1
	}
	for i, x := range v.FlagBackup {
		put32(b, bBackup+4*i, x)
	}
	put32(b, bMission, uint32(v.Mission))
	put32(b, bStage, uint32(v.Stage))
	put32(b, bTarget, uint32(v.TargetStage))
	put32(b, bStageCount, uint32(len(v.Stages)))
	put32(b, bStartClock, v.StartClock)
	for i, x := range v.CountTime {
		put32(b, bCountTime+4*i, x)
	}
	put32(b, bPlayMs, v.PlayMs)
	for _, f := range []struct {
		off int
		v   uint32
	}{{bCitizenKill, v.CitizenKilled}, {bFCitizenKill, v.FCitizenKilled}, {bHouseBurnt, v.HouseBurnt},
		{bBribed, v.Bribed}, {bBribedCost, v.BribedCost}, {bBribedKills, v.BribedKills},
		{bGoldCrates, v.GoldCrates}, {bTotalFood, v.TotalFood}, {bFoodCrates, v.FoodCrates}, {bFoodPicked, v.FoodPicked},
		{bCitizenSaved, v.CitizenSaved}, {bObjCount, v.ObjCountTime}, {bRescue, v.RescueCount}, {bRescueLimit, v.RescueLimit},
		{bReputation, uint32(v.Reputation)}} {
		put32(b, f.off, f.v)
	}
	if v.FoodCanBePicked {
		b[bFoodCan] = 1
	}
	if v.ObjMenuOpened {
		b[bObjMenu] = 1
	}
	for i, g := range v.Generals {
		put16(b, bGenerals+2*i, uint16(g))
	}
	put16(b, bGeneralCount, uint16(v.GeneralCount))
	copy(b[bChallenge:bChallenge+len(v.Challenge)], v.Challenge[:])
	b[bResult] = v.Result
	put16(b, 0x309, uint16(len(v.EndConds)))
	for i, c := range v.EndConds {
		o := endCondRec(c)
		copy(b[bObjRecs+i*ObjectiveSize:], o.Rec[:])
		s.Objs = append(s.Objs, o)
	}
	b[bStopUnits] = v.StopUnits
	s.ListA, s.ListB = append([]uint16(nil), v.ListA...), append([]uint16(nil), v.ListB...)
	put32(b, bListAPtr+4, uint32(len(v.ListA)))
	put32(b, bListACap, uint32(len(v.ListA)+ListCapSlack))
	put32(b, bListBPtr+4, uint32(len(v.ListB)))
	put32(b, bListBCap, uint32(len(v.ListB)+ListCapSlack))
	put32(b, bGold, uint32(v.Gold))
	put32(b, bDelayWin, v.DelayBeforeWin)
	put32(b, bWinSince, v.WinSince)
	put32(b, bTotalPlayMs, v.TotalPlayMs)
	for i := range v.Stages {
		e, err := stageRec(v.Stages[i])
		if err != nil {
			return nil, fmt.Errorf("stage %d: %w", i+1, err)
		}
		s.Stages = append(s.Stages, e)
	}
	// S = B[0x17:0x2A0]; the embedded record (S+0x14 = B+0x2B) is zero for
	// campaign missions, so S only needs its counts copied in.
	copy(s.S[:], b[bMission:bMission+ScenarioSize])
	// S was derived from B, so B already holds the same bytes; keep both in sync.
	s.SyncScenario()
	return s, nil
}

// ViewFromBattle decodes section 4 into the typed view.
func ViewFromBattle(s *BattleSnapshot) BattleView {
	b := s.B[:]
	v := BattleView{
		Mission: int32(get32(b, bMission)), Stage: int32(get32(b, bStage)), TargetStage: int32(get32(b, bTarget)),
		HeroesAvailable: b[bHeroes] != 0, AutoSavePending: b[bAutoPending] != 0,
		StartClock: get32(b, bStartClock), PlayMs: get32(b, bPlayMs),
		CitizenKilled: get32(b, bCitizenKill), FCitizenKilled: get32(b, bFCitizenKill), HouseBurnt: get32(b, bHouseBurnt),
		Bribed: get32(b, bBribed), BribedCost: get32(b, bBribedCost), BribedKills: get32(b, bBribedKills),
		GoldCrates: get32(b, bGoldCrates), TotalFood: get32(b, bTotalFood), FoodCrates: get32(b, bFoodCrates),
		FoodPicked: get32(b, bFoodPicked), FoodCanBePicked: b[bFoodCan] != 0, ObjMenuOpened: b[bObjMenu] != 0,
		CitizenSaved: get32(b, bCitizenSaved), ObjCountTime: get32(b, bObjCount),
		RescueCount: get32(b, bRescue), RescueLimit: get32(b, bRescueLimit), Reputation: int32(get32(b, bReputation)),
		GeneralCount: le16at(b, bGeneralCount), Result: b[bResult], StopUnits: b[bStopUnits],
		Gold: int32(get32(b, bGold)), DelayBeforeWin: get32(b, bDelayWin), WinSince: get32(b, bWinSince),
		TotalPlayMs: get32(b, bTotalPlayMs),
		ListA:       append([]uint16(nil), s.ListA...), ListB: append([]uint16(nil), s.ListB...),
	}
	for i := range v.FlagBackup {
		v.FlagBackup[i] = get32(b, bBackup+4*i)
	}
	for i := range v.CountTime {
		v.CountTime[i] = get32(b, bCountTime+4*i)
	}
	for i := range v.Generals {
		v.Generals[i] = le16at(b, bGenerals+2*i)
	}
	copy(v.Challenge[:], b[bChallenge:bChallenge+len(v.Challenge)])
	for i := range s.Stages {
		v.Stages = append(v.Stages, viewStage(&s.Stages[i]))
	}
	for i := range s.Objs {
		v.EndConds = append(v.EndConds, viewEndCond(&s.Objs[i]))
	}
	return v
}

// ---------------------------------------------------------------- section 11

// ModifyEligible is 0x4A4050: whether an item of this type category is entered
// into the modify_item_array index (true for 1-4, 6-11, 13-15, 17-20).
func ModifyEligible(category int) bool {
	switch category {
	case 1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 13, 14, 15, 17, 18, 19, 20:
		return true
	}
	return false
}

// ModifyItem is a live item for the modify index.
type ModifyItem struct {
	Recno    int32
	Category int
}

// BuildModifyIndex builds section 11 as an index over the live items in recno
// order: slot s (1-based) holds the item's recno, no free list [i11 §8]. The
// returned map gives each indexed item's slot, which the caller must store in
// the item's section-10 record (rec[+2]) BEFORE marshalling section 10; items
// that are not eligible keep slot 0.
func BuildModifyIndex(items []ModifyItem) (*ModifyArraySnapshot, map[int32]int16, error) {
	sorted := append([]ModifyItem(nil), items...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Recno < sorted[j].Recno })
	s := &ModifyArraySnapshot{}
	slots := map[int32]int16{}
	for _, it := range sorted {
		if !ModifyEligible(it.Category) {
			continue
		}
		if it.Recno <= 0 || it.Recno > math.MaxInt16 {
			return nil, nil, fmt.Errorf("item recno %d does not fit the i16 index entry", it.Recno)
		}
		s.Slots = append(s.Slots, ModifySlot{Live: true, ID: int16(it.Recno)})
		slots[it.Recno] = int16(len(s.Slots))
	}
	return s, slots, nil
}

// ---------------------------------------------------------------- section 14

// ProfileView is the cross-mission profile (section 14, one slot) [i11 §9].
type ProfileView struct {
	Name          string
	Gold          int32 // P+0x38
	PlayMs        int32 // P+0x3C
	CommandPoints int32 // P+0x40
	Characters    []ProfileCharacter
	ListA, ListB  []uint16
}

// NewGameProfile is the profile before mission 1 (gold 100, nobody in the roster).
func NewGameProfile(name string) ProfileView {
	return ProfileView{Name: name, Gold: 100}
}

// ProfileFromView builds section 14 (current profile index 1, one slot).
func ProfileFromView(v ProfileView) (*ProfileArraySnapshot, error) {
	var p Profile
	if err := putCStr(p.P[:ProfileNameSize], v.Name); err != nil {
		return nil, err
	}
	if err := putCStr(p.Name[:], v.Name); err != nil {
		return nil, err
	}
	for _, c := range v.Characters {
		p.CharCodes = append(p.CharCodes, c.Code)
	}
	p.Characters = v.Characters
	p.List1, p.List2 = append([]uint16(nil), v.ListA...), append([]uint16(nil), v.ListB...)
	p.CommandPts = uint32(v.CommandPoints)
	put32(p.P[:], 0x20, uint32(len(v.Characters)))
	put32(p.P[:], 0x28, uint32(len(v.ListA)))
	put32(p.P[:], 0x30, uint32(len(v.ListB)))
	put32(p.P[:], 0x38, uint32(v.Gold))
	put32(p.P[:], 0x3C, uint32(v.PlayMs))
	put32(p.P[:], 0x40, uint32(v.CommandPoints))
	return &ProfileArraySnapshot{Hdr: 1, Slots: []ProfileSlot{{Live: true, Profile: p}}}, nil
}

// ViewFromProfile decodes the current (first live) profile of section 14.
func ViewFromProfile(s *ProfileArraySnapshot) (ProfileView, bool) {
	for i := range s.Slots {
		if !s.Slots[i].Live {
			continue
		}
		p := &s.Slots[i].Profile
		return ProfileView{Name: cstr(p.Name[:]), Gold: int32(get32(p.P[:], 0x38)), PlayMs: int32(get32(p.P[:], 0x3C)),
			CommandPoints: int32(p.CommandPts), Characters: p.Characters,
			ListA: append([]uint16(nil), p.List1...), ListB: append([]uint16(nil), p.List2...)}, true
	}
	return ProfileView{}, false
}

// ---------------------------------------------------------------- section 18

// TerritoryFromView stamps recnos 1..N and zeroes everything the original's
// parser never writes (stack residue). The typed fields of ts are used; Raw is
// ignored.
func TerritoryFromView(ts []Territory) *TerritorySnapshot {
	s := &TerritorySnapshot{}
	for i := range ts {
		t := ts[i]
		t.Raw = [TerritorySize]byte{}
		t.RecNo = int32(i + 1)
		t.ZeroResidue()
		s.Recs = append(s.Recs, t)
	}
	return s
}

// ---------------------------------------------------------------- section 19

// triggerUsesI3F: +0x3F is stored only for these trigger types.
func triggerUsesI3F(t uint32) bool { return t == 4 || t == 8 || t == 0x80 }

// triggerUsesArgs: the f32 area arguments exist for these types only (the
// runtime GATE trigger keeps its radius 1.0 in the fourth).
func triggerUsesArgs(t uint32) bool {
	return t == 0x100 || t == 0x1000 || t == 0x800 || t == TriggerGate
}

// TriggerFromView builds section 19 from the pending triggers only (consumed
// triggers are removed from the live list). Raw is ignored; fields a trigger
// type does not use are written as zero.
func TriggerFromView(ts []Trigger) *TriggerSnapshot {
	s := &TriggerSnapshot{}
	for i := range ts {
		t := ts[i]
		t.Raw = [TriggerSize]byte{}
		if !triggerUsesArgs(t.Type) {
			t.ArgBits = [4]uint32{}
		}
		if !triggerUsesI3F(t.Type) {
			t.I3F = 0
		}
		s.Recs = append(s.Recs, t)
	}
	return s
}

// ---------------------------------------------------------------- section 20

// MsgView is one logged message.
type MsgView struct {
	Mission  int16
	Kind     uint8 // 0 dialog, 1 attention
	Stamp    uint32
	Text     string
	Portrait string
}

// MsgLogView is the live message log plus the current mission number.
type MsgLogView struct {
	CurrentMission uint32 // header +0x36 (the mission being played)
	Entries        []MsgView
}

const msgGroups = 9

// MessageLogFromView builds section 20: ids are the 1-based ordinals, prev/next
// follow the global append order, the group arrays are per mission [i11 §11].
func MessageLogFromView(v MsgLogView) (*MessageLogSnapshot, error) {
	s := &MessageLogSnapshot{}
	n := len(v.Entries)
	s.Hdr = [3]uint32{uint32(n), uint32(n), v.CurrentMission}
	for i, e := range v.Entries {
		if e.Mission < 0 || int(e.Mission) >= msgGroups {
			return nil, fmt.Errorf("message %d: mission %d outside 0..%d", i+1, e.Mission, msgGroups-1)
		}
		id := uint32(i + 1)
		if s.ArrB[e.Mission] == 0 {
			s.ArrA[e.Mission] = id
		}
		s.ArrB[e.Mission]++
		text, portrait := EncodeCP1252(e.Text), EncodeCP1252(e.Portrait)
		var sl MessageSlot
		sl.Live = true
		b := sl.Rec[:]
		put16(b, 0, uint16(e.Mission))
		b[2] = e.Kind
		put32(b, 3, id)
		if i > 0 {
			put32(b, 7, id-1)
		}
		if i < n-1 {
			put32(b, 0xB, id+1)
		}
		put32(b, 0xF, e.Stamp)
		put16(b, msgOffLen1, uint16(len(text)))
		put16(b, msgOffLen2, uint16(len(portrait)))
		sl.Text1 = append(text, 0)
		if len(portrait) > 0 {
			sl.Text2 = append(portrait, 0)
		}
		s.Slots = append(s.Slots, sl)
	}
	return s, nil
}

// ViewFromMessageLog decodes section 20.
func ViewFromMessageLog(s *MessageLogSnapshot) MsgLogView {
	v := MsgLogView{CurrentMission: s.Hdr[2]}
	for i := range s.Slots {
		sl := &s.Slots[i]
		if !sl.Live {
			continue
		}
		e := MsgView{Mission: le16at(sl.Rec[:], 0), Kind: sl.Rec[2], Stamp: get32(sl.Rec[:], 0xF)}
		if len(sl.Text1) > 0 {
			e.Text = DecodeCP1252(sl.Text1[:len(sl.Text1)-1])
		}
		if len(sl.Text2) > 0 {
			e.Portrait = DecodeCP1252(sl.Text2[:len(sl.Text2)-1])
		}
		v.Entries = append(v.Entries, e)
	}
	return v
}

// NewPlaceFromRaw wraps a live place record (typed fields decoded from Raw so
// marshalling does not overwrite it with zeros).
func NewPlaceFromRaw(raw [PlaceSize]byte) Place {
	p := Place{Raw: raw}
	p.decode()
	return p
}
