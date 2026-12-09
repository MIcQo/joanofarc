// Package resources provides typed catalogues for STD.SET, INTERFAC.SET,
// GAMEPLAY.RES, item.res, unit.res, animscr.res, and .scr scenario steps,
// plus texture loading (with quality search order), asset caching, 2-worker
// async streaming, and ADR-002 media cache lookup (docs/subsystems/S04-resource-loading.md).
package resources

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"joanofarc/internal/format/dbf"
	"joanofarc/internal/format/res"
	"joanofarc/internal/resources/vfs"
)

// HeaderRow represents a row from HEADER in STD.SET or INTERFAC.SET.
type HeaderRow struct {
	Code string
	Des  string
}

// AnimateRow maps a character/unit animation code to its action DBF table name (ANIMATE).
type AnimateRow struct {
	Code    string
	DBFName string
}

// UpgradeLinkRow maps a character/troop code to its upgrade DBF table name (UPGRADE).
type UpgradeLinkRow struct {
	Code    string
	DBFName string
}

// ActionRow is one row from any of the 81 character/troop/mount/siege action
// tables in STD.SET (S04 §4.2). Handles both column-name variants
// (SOUND/SOUND1 and SOUND_TIME/SOUNDTIME1).
type ActionRow struct {
	AnimCode   string
	Position   string
	Movement   string
	Combo      string
	ComboAvail string
	ChainAvail string
	ItemUsing  string
	Special    string
	EnergyPt   int
	Damage     int
	BlendTime  int
	StartTime  int
	EndTime    int
	UpperFile  string
	UpperName  string
	Script     string
	Sound1     string
	SoundTime1 int
	Sound2     string
	SoundTime2 int
	ShowCrit   string
}

// UpgradeRow is one row from any of the 42 *UP/*UPC upgrade tables (S04 §4.3).
type UpgradeRow struct {
	Level int
	Code  string
}

// SDateRow is one row from SDATE (S04 §4.4).
type SDateRow struct {
	DateName string
	Year     int
	Month    int
	Day      int
	Weekday  int
}

// MorphRow is one row from MORPH.
type MorphRow struct {
	ModelName string
	MorphName string
	MorphFile string
	MorphAnim string
}

// ModelRow is one row from MODEL.
type ModelRow struct {
	ModelCode string
	Filename  string
	ModelType string
	AnimGroup string
}

// RaceRow is one row from RACE.
type RaceRow struct {
	RaceCode  string
	Name      string
	Adjective string
}

// NationRow is one row from NATION.
type NationRow struct {
	NationCode string
	Name       string
	Race       string
}

// ItemClassRow is one row from ITEMCLAS.
type ItemClassRow struct {
	Code string
	Name string
}

// ItemTypeRow is one row from ITEMTYPE.
type ItemTypeRow struct {
	Class string
	Type  string
}

// LevelRow is one row from LEVEL (30-level XP/point progression curve).
type LevelRow struct {
	Level      int
	Experience int
	AttPoint   int
	SkiPoint   int
}

// SoundRow is one row from SOUND (505 sound definitions, S04 §4.4, S10).
type SoundRow struct {
	ID        int // 1-based position after sorting by SOUND_CODE (loader 0x4D0DE0)
	SoundCode string
	WaveFile  string
	WFRandMax int
	Gain      float32
	MinPitch  float32
	MaxPitch  float32
	MinDist   float32
	MaxDist   float32
	Rolloff   float32
	SoundTime int
	LoopFlag  int
	SpeedInde int
	DelayBeg  int
	DelayEnd  int
	MainChar  int
}

// MusicRow is one row from MUSIC (42 tracks, S04 §4.4, S10).
type MusicRow struct {
	Code     string
	Filename string
	Type     string
	StartMin int
	EndMin   int
	StartSce int
	EndSce   int
	EType    string
}

// DefaultKeyRow is one row from DEFAULTK (55 key actions across K/J/FPS schemes).
type DefaultKeyRow struct {
	KeyAction string
	KKey      string
	JKey      string
	JJoypad   string
	FPSKey    string
	FPSMouse  string
}

// KeyDescRow is one row from KEYDESC (115 display names for input events).
type KeyDescRow struct {
	Device string
	Event  string
	String string
}

// UpItemRow is one row from UPITEM (72 upgrade items; preserves PARA12 [sic]).
type UpItemRow struct {
	Type    string
	Code    string
	Desc    string
	Para1   string
	Para12  string // [sic] original column name in STD.SET
	Para3   string
	Cost    int
	Require string
}

// STDSet holds all typed catalogues decoded from Resource\STD.SET (140 tables).
type STDSet struct {
	Header   []HeaderRow
	Animate  []AnimateRow
	Upgrade  []UpgradeLinkRow
	SDate    []SDateRow
	Morph    []MorphRow
	Model    []ModelRow
	Race     []RaceRow
	Nation   []NationRow
	ItemClas []ItemClassRow
	ItemType []ItemTypeRow
	Level    []LevelRow
	Sound    []SoundRow
	Music    []MusicRow
	DefaultK []DefaultKeyRow
	KeyDesc  []KeyDescRow
	UpItem   []UpItemRow

	// ActionTables maps uppercased DBF table name (e.g. "JOAN", "ELINFANT") to rows.
	ActionTables map[string][]ActionRow
	// UpgradeTables maps uppercased DBF table name (e.g. "JOANUP", "DEFUP") to rows.
	UpgradeTables map[string][]UpgradeRow
	// RawTables keeps every parsed DBF table by uppercased entry name for
	// generic inspection and any non-standard tables.
	RawTables map[string]*dbf.Table

	// Case-insensitive lookup indices.
	animateByCode map[string]string
	upgradeByCode map[string]string
	soundByCode   map[string]int
	musicByCode   map[string]int
	modelByCode   map[string]int
	nationByCode  map[string]int
	upItemByCode  map[string]int
}

// LoadSTDSet reads and decodes Resource\STD.SET from fsys.
func LoadSTDSet(fsys *vfs.FS) (*STDSet, error) {
	b, err := fsys.ReadFile("Resource/STD.SET")
	if err != nil {
		return nil, fmt.Errorf("resources: read STD.SET: %w", err)
	}
	return ParseSTDSet(b)
}

// ParseSTDSet decodes a raw STD.SET RES13 container into typed catalogues.
func ParseSTDSet(b []byte) (*STDSet, error) {
	c, err := res.Parse(b, res.RES13)
	if err != nil {
		return nil, fmt.Errorf("resources: parse STD.SET container: %w", err)
	}

	s := &STDSet{
		ActionTables:  make(map[string][]ActionRow),
		UpgradeTables: make(map[string][]UpgradeRow),
		RawTables:     make(map[string]*dbf.Table, len(c.Entries)),
		animateByCode: make(map[string]string),
		upgradeByCode: make(map[string]string),
		soundByCode:   make(map[string]int),
		musicByCode:   make(map[string]int),
		modelByCode:   make(map[string]int),
		nationByCode:  make(map[string]int),
		upItemByCode:  make(map[string]int),
	}

	// Pass 1: parse all DBF payloads.
	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: STD.SET/%s payload: %w", e.Name, err)
		}
		tb, err := dbf.Parse(pl)
		if err != nil {
			return nil, fmt.Errorf("resources: STD.SET/%s dbf: %w", e.Name, err)
		}
		s.RawTables[strings.ToUpper(e.Name)] = tb
	}

	// Pass 2: decode directory & singleton tables.
	if tb, ok := s.RawTables["HEADER"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			s.Header = append(s.Header, HeaderRow{
				Code: cellStr(r, "CODE"),
				Des:  cellStr(r, "DES"),
			})
		}
	}
	if tb, ok := s.RawTables["ANIMATE"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			row := AnimateRow{
				Code:    cellStr(r, "CODE"),
				DBFName: cellStr(r, "DBFNAME"),
			}
			s.Animate = append(s.Animate, row)
			s.animateByCode[strings.ToUpper(row.Code)] = strings.ToUpper(row.DBFName)
		}
	}
	if tb, ok := s.RawTables["UPGRADE"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			row := UpgradeLinkRow{
				Code:    cellStr(r, "CODE"),
				DBFName: cellStr(r, "DBFNAME"),
			}
			s.Upgrade = append(s.Upgrade, row)
			s.upgradeByCode[strings.ToUpper(row.Code)] = strings.ToUpper(row.DBFName)
		}
	}
	if tb, ok := s.RawTables["SDATE"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			s.SDate = append(s.SDate, SDateRow{
				DateName: cellStr(r, "DATENAME"),
				Year:     cellInt(r, "YEAR"),
				Month:    cellInt(r, "MONTH"),
				Day:      cellInt(r, "DAY"),
				Weekday:  cellInt(r, "WEEKDAY"),
			})
		}
	}
	if tb, ok := s.RawTables["MORPH"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			s.Morph = append(s.Morph, MorphRow{
				ModelName: cellStr(r, "MODEL_NAME"),
				MorphName: cellStr(r, "MORPH_NAME"),
				MorphFile: cellStr(r, "MORPH_FILE"),
				MorphAnim: cellStr(r, "MORPH_ANIM"),
			})
		}
	}
	if tb, ok := s.RawTables["MODEL"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			row := ModelRow{
				ModelCode: cellStr(r, "MODEL_CODE"),
				Filename:  cellStr(r, "FILENAME"),
				ModelType: cellStr(r, "MODELTYPE"),
				AnimGroup: cellStr(r, "ANIMGROUP"),
			}
			s.modelByCode[strings.ToUpper(row.ModelCode)] = len(s.Model)
			s.Model = append(s.Model, row)
		}
	}
	if tb, ok := s.RawTables["RACE"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			s.Race = append(s.Race, RaceRow{
				RaceCode:  cellStr(r, "RACE_CODE"),
				Name:      cellStr(r, "NAME"),
				Adjective: cellStr(r, "ADJECTIVE"),
			})
		}
	}
	if tb, ok := s.RawTables["NATION"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			row := NationRow{
				NationCode: cellStr(r, "NATIONCODE"),
				Name:       cellStr(r, "NAME"),
				Race:       cellStr(r, "RACE"),
			}
			s.nationByCode[strings.ToUpper(row.NationCode)] = len(s.Nation)
			s.Nation = append(s.Nation, row)
		}
	}
	if tb, ok := s.RawTables["ITEMCLAS"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			s.ItemClas = append(s.ItemClas, ItemClassRow{
				Code: cellStr(r, "CODE"),
				Name: cellStr(r, "NAME"),
			})
		}
	}
	if tb, ok := s.RawTables["ITEMTYPE"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			s.ItemType = append(s.ItemType, ItemTypeRow{
				Class: cellStr(r, "CLASS"),
				Type:  cellStr(r, "TYPE"),
			})
		}
	}
	if tb, ok := s.RawTables["LEVEL"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			s.Level = append(s.Level, LevelRow{
				Level:      cellInt(r, "LEVEL"),
				Experience: cellInt(r, "EXPERIENCE"),
				AttPoint:   cellInt(r, "ATT_POINT"),
				SkiPoint:   cellInt(r, "SKI_POINT"),
			})
		}
	}
	if tb, ok := s.RawTables["SOUND"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			row := SoundRow{
				SoundCode: cellStr(r, "SOUND_CODE"),
				WaveFile:  cellStr(r, "WAVE_FILE"),
				WFRandMax: cellInt(r, "WF_RANDMAX"),
				Gain:      cellFloat32(r, "GAIN"),
				MinPitch:  cellFloat32(r, "MIN_PITCH"),
				MaxPitch:  cellFloat32(r, "MAX_PITCH"),
				MinDist:   cellFloat32(r, "MIN_DIST"),
				MaxDist:   cellFloat32(r, "MAX_DIST"),
				Rolloff:   cellFloat32(r, "ROLLOFF"),
				SoundTime: cellInt(r, "SOUNDTIME"),
				LoopFlag:  cellYes(r, "LOOP_FLAG", false),
				SpeedInde: cellYes(r, "SPEED_INDE", false),
				DelayBeg:  cellInt(r, "DELAY_BEG"),
				DelayEnd:  cellInt(r, "DELAY_END"),
				MainChar:  cellYes(r, "MAIN_CHAR", true),
			}
			// WF_RANDMAX is stored as a signed byte, minimum 1.
			if row.WFRandMax < 1 {
				row.WFRandMax = 1
			} else if row.WFRandMax > 127 {
				row.WFRandMax = 127
			}
			s.Sound = append(s.Sound, row)
		}
		// The engine sorts SOUND by SOUND_CODE (ASCII case-insensitive,
		// comparator 0x4D1400) and ids are the 1-based sorted positions.
		sort.SliceStable(s.Sound, func(i, j int) bool {
			return asciiFoldLess(s.Sound[i].SoundCode, s.Sound[j].SoundCode)
		})
		for i := range s.Sound {
			s.Sound[i].ID = i + 1
			key := strings.ToUpper(s.Sound[i].SoundCode)
			if _, dup := s.soundByCode[key]; !dup {
				s.soundByCode[key] = i
			}
		}
	}
	if tb, ok := s.RawTables["MUSIC"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			row := MusicRow{
				Code:     cellStr(r, "CODE"),
				Filename: cellStr(r, "FILENAME"),
				Type:     cellStr(r, "TYPE"),
				StartMin: cellInt(r, "STARTMIN"),
				EndMin:   cellInt(r, "ENDMIN"),
				StartSce: cellInt(r, "STARTSCE"),
				EndSce:   cellInt(r, "ENDSCE"),
				EType:    cellStr(r, "E_TYPE"),
			}
			s.musicByCode[strings.ToUpper(row.Code)] = len(s.Music)
			s.Music = append(s.Music, row)
		}
	}
	if tb, ok := s.RawTables["DEFAULTK"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			s.DefaultK = append(s.DefaultK, DefaultKeyRow{
				KeyAction: cellStr(r, "KEY_ACTION"),
				KKey:      cellStr(r, "K_KEY"),
				JKey:      cellStr(r, "J_KEY"),
				JJoypad:   cellStr(r, "J_JOYPAD"),
				FPSKey:    cellStr(r, "FPS_KEY"),
				FPSMouse:  cellStr(r, "FPS_MOUSE"),
			})
		}
	}
	if tb, ok := s.RawTables["KEYDESC"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			s.KeyDesc = append(s.KeyDesc, KeyDescRow{
				Device: cellStr(r, "DEVICE"),
				Event:  cellStr(r, "EVENT"),
				String: cellStr(r, "STRING"),
			})
		}
	}
	if tb, ok := s.RawTables["UPITEM"]; ok {
		for i := range tb.Rows {
			r := tb.Row(i)
			if r.Deleted() {
				continue
			}
			row := UpItemRow{
				Type:    cellStr(r, "TYPE"),
				Code:    cellStr(r, "CODE"),
				Desc:    cellStr(r, "DESC"),
				Para1:   cellStr(r, "PARA1"),
				Para12:  cellStr(r, "PARA12", "PARA2"),
				Para3:   cellStr(r, "PARA3"),
				Cost:    cellInt(r, "COST"),
				Require: cellStr(r, "REQUIRE"),
			}
			s.upItemByCode[strings.ToUpper(row.Code)] = len(s.UpItem)
			s.UpItem = append(s.UpItem, row)
		}
	}

	// Pass 3: decode all referenced (and schema-matching) action & upgrade tables.
	for name, tb := range s.RawTables {
		if tb.ColumnIndex("ANIM_CODE") >= 0 {
			s.ActionTables[name] = decodeActionTable(tb)
		} else if name != "UPGRADE" && len(tb.Fields) == 2 && tb.ColumnIndex("LEVEL") >= 0 && tb.ColumnIndex("CODE") >= 0 {
			s.UpgradeTables[name] = decodeUpgradeTable(tb)
		}
	}

	return s, nil
}

func decodeActionTable(tb *dbf.Table) []ActionRow {
	rows := make([]ActionRow, 0, len(tb.Rows))
	for i := range tb.Rows {
		r := tb.Row(i)
		if r.Deleted() {
			continue
		}
		rows = append(rows, ActionRow{
			AnimCode:   cellStr(r, "ANIM_CODE"),
			Position:   cellStr(r, "POSITION"),
			Movement:   cellStr(r, "MOVEMENT"),
			Combo:      cellStr(r, "COMBO"),
			ComboAvail: cellStr(r, "COMBOAVAIL"),
			ChainAvail: cellStr(r, "CHAINAVAIL"),
			ItemUsing:  cellStr(r, "ITEM_USING"),
			Special:    cellStr(r, "SPECIAL"),
			EnergyPt:   cellInt(r, "ENERGY_PT"),
			Damage:     cellInt(r, "DAMAGE"),
			BlendTime:  cellInt(r, "BLEND_TIME"),
			StartTime:  cellInt(r, "START_TIME"),
			EndTime:    cellInt(r, "END_TIME"),
			UpperFile:  cellStr(r, "UPPERFILE"),
			UpperName:  cellStr(r, "UPPERNAME"),
			Script:     cellStr(r, "SCRIPT"),
			Sound1:     cellStr(r, "SOUND", "SOUND1"),
			SoundTime1: cellInt(r, "SOUND_TIME", "SOUNDTIME1"),
			Sound2:     cellStr(r, "SOUND2"),
			SoundTime2: cellInt(r, "SOUNDTIME2"),
			ShowCrit:   cellStr(r, "SHOW_CRIT"),
		})
	}
	return rows
}

func decodeUpgradeTable(tb *dbf.Table) []UpgradeRow {
	rows := make([]UpgradeRow, 0, len(tb.Rows))
	for i := range tb.Rows {
		r := tb.Row(i)
		if r.Deleted() {
			continue
		}
		rows = append(rows, UpgradeRow{
			Level: cellInt(r, "LEVEL"),
			Code:  cellStr(r, "CODE"),
		})
	}
	return rows
}

// ActionTableByCode resolves an ANIMATE code (or direct DBF table name) to its ActionRows.
func (s *STDSet) ActionTableByCode(code string) ([]ActionRow, bool) {
	up := strings.ToUpper(code)
	if dbfName, ok := s.animateByCode[up]; ok {
		rows, found := s.ActionTables[dbfName]
		return rows, found
	}
	rows, found := s.ActionTables[up]
	return rows, found
}

// UpgradeTableByCode resolves an UPGRADE code (or direct DBF table name) to its UpgradeRows.
func (s *STDSet) UpgradeTableByCode(code string) ([]UpgradeRow, bool) {
	up := strings.ToUpper(code)
	if dbfName, ok := s.upgradeByCode[up]; ok {
		rows, found := s.UpgradeTables[dbfName]
		return rows, found
	}
	rows, found := s.UpgradeTables[up]
	return rows, found
}

// SoundByCode looks up a SOUND row by code (case-insensitive).
func (s *STDSet) SoundByCode(code string) (SoundRow, bool) {
	idx, ok := s.soundByCode[strings.ToUpper(code)]
	if !ok {
		return SoundRow{}, false
	}
	return s.Sound[idx], true
}

// asciiFoldLess compares a and b byte-wise with A-Z folded to a-z (FUN_007C07B0).
func asciiFoldLess(a, b string) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return ca < cb
		}
	}
	return len(a) < len(b)
}

// SoundByID returns the SOUND row with the given 1-based sorted id.
func (s *STDSet) SoundByID(id int) (SoundRow, bool) {
	if id < 1 || id > len(s.Sound) {
		return SoundRow{}, false
	}
	return s.Sound[id-1], true
}

// SoundVariant picks the row actually played for base row id on behalf of the
// actor unitID (FUN_0050DB80): id + unitID % WF_RANDMAX when WF_RANDMAX > 1.
// Variants are the next consecutive rows of the sorted SOUND table, not
// derived from WAVE_FILE names. Deterministic per unit.
func (s *STDSet) SoundVariant(id int, unitID int16) (SoundRow, bool) {
	base, ok := s.SoundByID(id)
	if !ok {
		return SoundRow{}, false
	}
	if base.WFRandMax > 1 {
		id += int(unitID) % base.WFRandMax // C remainder: sign follows the dividend
	}
	return s.SoundByID(id)
}

// WaveKey is the WAVE.RES key for a SOUND row: the engine upper-cases
// WAVE_FILE (C-locale _strupr) and does an exact strcmp lookup.
func (r SoundRow) WaveKey() string { return asciiUpper(r.WaveFile) }

func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

// MusicByCode looks up a MUSIC row by code (case-insensitive).
func (s *STDSet) MusicByCode(code string) (MusicRow, bool) {
	idx, ok := s.musicByCode[strings.ToUpper(code)]
	if !ok {
		return MusicRow{}, false
	}
	return s.Music[idx], true
}

// ModelByCode looks up a MODEL row by code (case-insensitive).
func (s *STDSet) ModelByCode(code string) (ModelRow, bool) {
	idx, ok := s.modelByCode[strings.ToUpper(code)]
	if !ok {
		return ModelRow{}, false
	}
	return s.Model[idx], true
}

// NationByCode looks up a NATION row by code (case-insensitive).
func (s *STDSet) NationByCode(code string) (NationRow, bool) {
	idx, ok := s.nationByCode[strings.ToUpper(code)]
	if !ok {
		return NationRow{}, false
	}
	return s.Nation[idx], true
}

// UpItemByCode looks up an UPITEM row by code (case-insensitive).
func (s *STDSet) UpItemByCode(code string) (UpItemRow, bool) {
	idx, ok := s.upItemByCode[strings.ToUpper(code)]
	if !ok {
		return UpItemRow{}, false
	}
	return s.UpItem[idx], true
}

func cellStr(r dbf.Row, names ...string) string {
	v, _ := r.ByName(names...)
	return v
}

func cellInt(r dbf.Row, names ...string) int {
	v, ok := r.ByName(names...)
	if !ok || v == "" {
		return 0
	}
	return cAtoi(v)
}

// cellYes is the SOUND flag test of loader 0x4D0DE0: the first character is
// 'Y' (MAIN_CHAR also accepts 'y') -> 1, anything else -> 0.
func cellYes(r dbf.Row, name string, anyCase bool) int {
	v, _ := r.ByName(name)
	v = strings.TrimLeft(v, " ")
	if v == "" {
		return 0
	}
	if v[0] == 'Y' || (anyCase && v[0] == 'y') {
		return 1
	}
	return 0
}

func cellFloat32(r dbf.Row, names ...string) float32 {
	v, ok := r.ByName(names...)
	if !ok || v == "" {
		return 0
	}
	return cAtof32(v)
}

// cAtoi reproduces C stdlib atoi semantics: skips leading whitespace, reads an
// optional +/- sign and contiguous decimal digits, truncating any fractional
// part or trailing text (returns 0 if no digits). Used across DBF numeric
// fields and GAMEPLAY.RES (S09 §1).
func cAtoi(s string) int {
	s = strings.TrimLeft(s, " \t\r\n")
	if s == "" {
		return 0
	}
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start {
		return 0
	}
	n, err := strconv.Atoi(s[:i])
	if err != nil {
		return 0
	}
	return n
}

// cAtof32 reproduces C stdlib atof rounded to float32.
func cAtof32(s string) float32 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return float32(f)
}
