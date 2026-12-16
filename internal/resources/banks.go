package resources

import (
	"fmt"
	"strconv"
	"strings"

	"joanofarc/internal/format/res"
	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// ItemDef is one item definition parsed from item\item.res or a loose .pro
// property file (doc 03 §13, doc 04 §4.3, S06 §3.1).
type ItemDef struct {
	Code                string
	ItemClass           string
	ItemType            string
	Width               int
	Height              int
	Weight              float32
	Quantity            int
	MaxQuantity         int
	Price               int
	Damage              int
	IncDamage           int
	MinLevel            int
	MaxLevel            int
	Defense             int
	Duration            int
	Pickable            bool
	CanSell             bool
	CanDrop             bool
	UniqueItem          bool
	UseImmediately      bool
	ShowArmoryInterface bool
	OpenWithInteract    bool

	// Remaining 0x4A0160 flags (i33 6). HasAntiPortal / AntiPortalPercentage
	// are dead (no reader found) and kept only in Raw.
	ItemUsage             int  // ItemUsage: ItemUsageBoth / AI / Main (blocker filter)
	NeedCollision         bool // projectiles hit the object
	SkipIntersectWithItem bool // projectiles pass through
	CanTransparent        bool // may turn translucent instead of blocking the camera
	ModifyCamera          bool // takes part in the pivot-to-eye ray test
	EnlargeSceneSector    bool // grows the bounds of the sectors that hold it
	HasPath               int  // 0, 1 (ground click), 2 (camera track)
	HasEmitter            bool // item effect emitter slots
	BlurVertexCtr         int  // weapon slash-trail control point count
	// BlurVertices are the BlurVertexCtr blade points BlurVertexX/Y/Z<i>
	// (type +0xE6 + 12*i, i33 6) in the item model's frame, and
	// BlurTexture the BlurTextureName (type +0xC5; empty: SLASH_02).
	BlurVertices              [][3]float32
	BlurTexture               string
	UsableUnit                string
	RequiredLevel             int
	AttachBoneName            string
	ShadowModel               string
	CollisionType             string
	Sound                     string
	MessageName               string
	CombineItem               string
	ResultItem                string
	AdditionalEffectType      string
	AdditionalEffectValue     int
	AdditionalEffectIncValue  int
	EffectiveRequirementType  string
	EffectiveRequirementValue int
	// Effects and Requirements are every repeated effect / requirement group
	// in file order (the fields above only hold the first of each).
	Effects      []ItemEffect
	Requirements []ItemRequirement

	// ModelNames are the ModelName lines in file order: the level models of
	// a WEAPON type (0x4A0160 class 6 stores them at T+0x77 + 4*i), level L
	// using ModelNames[L-1] and level 0 (or an empty entry) the base Model
	// (0x4A3F20). Raw keeps only the last one.
	ModelNames []string

	// Raw preserves all Key : value fields (lowercased key -> value) for
	// item-class-specific properties not promoted to top-level fields yet.
	Raw map[string]string
}

// ItemCatalogue indexes item definitions by code (case-insensitive) and 1-based ID.
type ItemCatalogue struct {
	Items  []ItemDef
	byCode map[string]int
}

// LoadItems reads and parses item\item.res from fsys.
func LoadItems(fsys *vfs.FS) (*ItemCatalogue, error) {
	b, err := fsys.ReadFile("item/item.res")
	if err != nil {
		return nil, fmt.Errorf("resources: read item/item.res: %w", err)
	}
	return ParseItems(b)
}

// ParseItems decodes an item.res RES38 bank into an ItemCatalogue.
func ParseItems(b []byte) (*ItemCatalogue, error) {
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		return nil, fmt.Errorf("resources: parse item.res container: %w", err)
	}
	cat := &ItemCatalogue{
		Items:  make([]ItemDef, 0, len(c.Entries)),
		byCode: make(map[string]int, len(c.Entries)),
	}
	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: item.res/%s payload: %w", e.Name, err)
		}
		def, err := ParseItemDef(e.Name, pl)
		if err != nil {
			return nil, fmt.Errorf("resources: item.res/%s: %w", e.Name, err)
		}
		cat.byCode[strings.ToUpper(def.Code)] = len(cat.Items)
		cat.byCode[strings.ToUpper(e.Name)] = len(cat.Items)
		cat.Items = append(cat.Items, def)
	}
	return cat, nil
}

// ItemUsage values (.pro, +0x1E7): which side's path-finding the item blocks.
const (
	ItemUsageBoth = 0 // BOTH
	ItemUsageAI   = 1 // AI: blocks only AI path-finding
	ItemUsageMain = 2 // MAIN: blocks only the main character
)

func itemUsageID(v string) int {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "AI":
		return ItemUsageAI
	case "MAIN":
		return ItemUsageMain
	}
	return ItemUsageBoth
}

// WeaponClassNames is the weapon-class name table of 0x416910 (i36 3.11):
// the ITEM_USING / UsableWeapon names in id order. Any other name is -1.
var WeaponClassNames = []string{"DEFAULT", "1SWORD", "2SWORD", "2HAMMER", "2SPEAR", "2STAFF", "2FLAIL", "BOW", "CROSSBOW", "SHIELD"}

// WeaponClassID maps a weapon-class name (case-sensitive in the original, any
// case here) to its id 0..9, or -1 for an unknown name.
func WeaponClassID(name string) int {
	n := strings.ToUpper(strings.TrimSpace(name))
	for i, w := range WeaponClassNames {
		if w == n {
			return i
		}
	}
	return -1
}

// ParseItemDef decodes a single Key : value item property payload.
func ParseItemDef(fallbackCode string, b []byte) (ItemDef, error) {
	doc, err := text.ParseKeyValue(b)
	if err != nil {
		return ItemDef{}, err
	}
	raw := kvMap(doc)
	code := kvStr(doc, "Code")
	if code == "" {
		code = fallbackCode
	}
	fx, rq := itemEffectsFrom(doc.Pairs, kvInt(doc, "Damage"), kvInt(doc, "IncDamage"), kvStr(doc, "DamageType"))
	return ItemDef{
		Effects:                   fx,
		Requirements:              rq,
		Code:                      code,
		ItemClass:                 kvStr(doc, "ItemClass"),
		ItemType:                  kvStr(doc, "ItemType"),
		Width:                     kvInt(doc, "Width"),
		Height:                    kvInt(doc, "Height"),
		Weight:                    kvFloat32(doc, "Weight"),
		Quantity:                  kvInt(doc, "Quantity"),
		MaxQuantity:               kvInt(doc, "MaxQuantity"),
		Price:                     kvInt(doc, "Price"),
		Damage:                    kvInt(doc, "Damage"),
		IncDamage:                 kvInt(doc, "IncDamage"),
		MinLevel:                  kvInt(doc, "MinLevel"),
		MaxLevel:                  kvInt(doc, "MaxLevel"),
		Defense:                   kvInt(doc, "Defense"),
		Duration:                  kvInt(doc, "Duration"),
		Pickable:                  kvBool(doc, "Pickable"),
		CanSell:                   kvBoolDef(doc, "CanSell", true), // 0x4A0160 presets +0x25D = 1 [C]
		CanDrop:                   kvBool(doc, "CanDrop"),
		UniqueItem:                kvBool(doc, "UniqueItem"),
		UseImmediately:            kvBool(doc, "UseImmediately"),
		ShowArmoryInterface:       kvBool(doc, "ShowArmoryInterface"),
		OpenWithInteract:          kvBool(doc, "OpenWithInteract"),
		ItemUsage:                 itemUsageID(kvStr(doc, "ItemUsage")),
		NeedCollision:             kvBool(doc, "NeedCollision"),
		SkipIntersectWithItem:     kvBool(doc, "SkipIntersectWithItem"),
		CanTransparent:            kvBool(doc, "CanTransparent"),
		ModifyCamera:              kvBool(doc, "ModifyCamera"),
		EnlargeSceneSector:        kvBool(doc, "EnlargeSceneSector"),
		HasPath:                   kvInt(doc, "HasPath"),
		HasEmitter:                kvBool(doc, "HasEmitter"),
		BlurVertexCtr:             kvInt(doc, "BlurVertexCtr"),
		BlurVertices:              blurVertices(doc, kvInt(doc, "BlurVertexCtr")),
		BlurTexture:               strings.TrimSpace(kvStr(doc, "BlurTextureName")),
		UsableUnit:                kvStr(doc, "UsableUnit"),
		RequiredLevel:             kvInt(doc, "RequiredLevel"),
		AttachBoneName:            kvStr(doc, "AttachBoneName"),
		ShadowModel:               kvStr(doc, "ShadowModel"),
		CollisionType:             kvStr(doc, "CollisionType"),
		Sound:                     kvStr(doc, "Sound"),
		MessageName:               kvStr(doc, "MessageName"),
		CombineItem:               kvStr(doc, "CombineItem"),
		ResultItem:                kvStr(doc, "ResultItem"),
		AdditionalEffectType:      kvStr(doc, "AdditionalEffectType"),
		AdditionalEffectValue:     kvInt(doc, "AdditionalEffectValue"),
		AdditionalEffectIncValue:  kvInt(doc, "AdditionalEffectIncValue"),
		EffectiveRequirementType:  kvStr(doc, "EffectiveRequirementType"),
		EffectiveRequirementValue: kvInt(doc, "EffectiveRequirementValue"),
		ModelNames:                kvAll(doc, "ModelName"),
		Raw:                       raw,
	}, nil
}

// index is the position of a code in Items. A catalogue that ParseItems did
// not build has no code map and is searched in order.
func (c *ItemCatalogue) index(code string) (int, bool) {
	if c.byCode != nil {
		idx, ok := c.byCode[strings.ToUpper(code)]
		return idx, ok
	}
	for i := range c.Items {
		if strings.EqualFold(c.Items[i].Code, code) {
			return i, true
		}
	}
	return 0, false
}

// ByCode looks up an ItemDef by code (case-insensitive).
func (c *ItemCatalogue) ByCode(code string) (ItemDef, bool) {
	idx, ok := c.index(code)
	if !ok {
		return ItemDef{}, false
	}
	return c.Items[idx], true
}

// IDByCode returns the 1-based item type ID (matching item_code_to_id) or 0 if not found.
func (c *ItemCatalogue) IDByCode(code string) int {
	idx, ok := c.index(code)
	if !ok {
		return 0
	}
	return idx + 1
}

// UnitDef is one unit definition parsed from unit\unit.res (S07 §4.1, S06 §3).
type UnitDef struct {
	Code            string
	WalkSpeed       float32
	RunSpeed        float32
	ShiftLeftSpeed  float32
	ShiftRightSpeed float32
	ShiftBackSpeed  float32
	PowerJump       float32
	CylinderRadius  float32
	Height          float32
	Model           string // skinned mesh file, e.g. joan_armorC.am1
	ShadowModel     string
	// ActionTable is the unit's "Animation" value: an ANIMATE code (or an
	// action DBF table name) resolved by STDSet.ActionTableByCode.
	ActionTable string
	// ModelLevels lists the "ModelName"/"AnimationName" pairs in file order
	// (equipment levels switch the body mesh, S05 §2).
	ModelLevels []UnitModelLevel
	// AttachPoints are the crew slots of a siege engine in file order (the
	// repeated AttachPointX/Y/Z/Dir/Usage + AttachUnitWeapon groups; the
	// original keeps them as the type record's +0x1AD arrays).
	AttachPoints []UnitAttachPoint
	// TriggerMask is the type record's +0x11C hit-target mask built from the
	// TriggerType tokens (0x525080 l.219-250): ATTACK 1, ARROW_ATTACK 2,
	// THROW 0x10, STONE_ATTACK 0x40, INTERACT 0x200, DOWN_ATTACK 0x400,
	// EXPLOSIVE_ARROW_ATTACK 0x2000, EXPLOSIVE_KEG_ATTACK 0x4000, up to
	// TRIGGER_END.
	TriggerMask uint32
	Raw         map[string]string
}

// unitTriggerBits are the TriggerType tokens 0x525080 compares (stricmp).
var unitTriggerBits = map[string]uint32{
	"TRIGGER_ATTACK": 1, "TRIGGER_DOWN_ATTACK": 0x400, "TRIGGER_ARROW_ATTACK": 2,
	"TRIGGER_STONE_ATTACK": 0x40, "TRIGGER_EXPLOSIVE_ARROW_ATTACK": 0x2000,
	"TRIGGER_EXPLOSIVE_KEG_ATTACK": 0x4000, "TRIGGER_THROW": 0x10, "TRIGGER_INTERACT": 0x200,
}

// ParseTriggerMask ORs the bits of the whitespace-separated TriggerType
// tokens up to TRIGGER_END (0x525080); unknown tokens add nothing.
func ParseTriggerMask(v string) uint32 {
	var m uint32
	for _, tok := range strings.Fields(v) {
		tok = strings.ToUpper(tok)
		if tok == "TRIGGER_END" {
			break
		}
		m |= unitTriggerBits[tok]
	}
	return m
}

// UnitAttachPoint is one AttachPoint group of a unit definition.
type UnitAttachPoint struct {
	X, Y, Z float32
	Dir     float32 // degrees
	Usage   string  // "M" (pusher) or "F" (operator)
	Weapon  string  // AttachUnitWeapon item code ("none" = nothing)
}

// UnitModelLevel is one ModelName/AnimationName pair of a unit definition.
type UnitModelLevel struct {
	Model     string
	Animation string
}

// UnitCatalogue indexes unit definitions by code (case-insensitive) and 1-based ID.
type UnitCatalogue struct {
	Units  []UnitDef
	byCode map[string]int
}

// LoadUnits reads and parses unit\unit.res from fsys.
func LoadUnits(fsys *vfs.FS) (*UnitCatalogue, error) {
	b, err := fsys.ReadFile("unit/unit.res")
	if err != nil {
		return nil, fmt.Errorf("resources: read unit/unit.res: %w", err)
	}
	return ParseUnits(b)
}

// ParseUnits decodes a unit.res RES38 bank into a UnitCatalogue.
func ParseUnits(b []byte) (*UnitCatalogue, error) {
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		return nil, fmt.Errorf("resources: parse unit.res container: %w", err)
	}
	cat := &UnitCatalogue{
		Units:  make([]UnitDef, 0, len(c.Entries)),
		byCode: make(map[string]int, len(c.Entries)),
	}
	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: unit.res/%s payload: %w", e.Name, err)
		}
		doc, err := text.ParseKeyValueLenient(pl)
		if err != nil {
			return nil, fmt.Errorf("resources: unit.res/%s: %w", e.Name, err)
		}
		code := kvStr(doc, "Code")
		if code == "" {
			code = e.Name
		}
		def := UnitDef{
			Code:            code,
			WalkSpeed:       kvFloat32(doc, "WalkSpeed"),
			RunSpeed:        kvFloat32(doc, "RunSpeed"),
			ShiftLeftSpeed:  kvFloat32(doc, "ShiftLeftSpeed"),
			ShiftRightSpeed: kvFloat32(doc, "ShiftRightSpeed"),
			ShiftBackSpeed:  kvFloat32(doc, "ShiftBackSpeed"),
			PowerJump:       kvFloat32(doc, "PowerJump"),
			CylinderRadius:  kvFloat32(doc, "CylinderRadius"),
			Height:          kvFloat32(doc, "Height"),
			Model:           kvStr(doc, "Model"),
			ShadowModel:     kvStr(doc, "ShadowModel"),
			ActionTable:     kvStr(doc, "Animation"),
			Raw:             kvMap(doc),
		}
		def.TriggerMask = ParseTriggerMask(kvStr(doc, "TriggerType"))
		for _, p := range doc.Pairs {
			switch {
			case strings.EqualFold(p.Key, "ModelName"):
				def.ModelLevels = append(def.ModelLevels, UnitModelLevel{Model: p.Value})
			case strings.EqualFold(p.Key, "AnimationName") && len(def.ModelLevels) > 0:
				def.ModelLevels[len(def.ModelLevels)-1].Animation = p.Value
			case strings.EqualFold(p.Key, "AttachPointX"):
				def.AttachPoints = append(def.AttachPoints, UnitAttachPoint{X: cAtof32(p.Value)})
			case len(def.AttachPoints) > 0 && strings.HasPrefix(strings.ToLower(p.Key), "attach"):
				ap := &def.AttachPoints[len(def.AttachPoints)-1]
				switch strings.ToLower(p.Key) {
				case "attachpointy":
					ap.Y = cAtof32(p.Value)
				case "attachpointz":
					ap.Z = cAtof32(p.Value)
				case "attachpointdir":
					ap.Dir = cAtof32(p.Value)
				case "attachpointusage":
					ap.Usage = strings.TrimSpace(p.Value)
				case "attachunitweapon":
					ap.Weapon = strings.TrimSpace(p.Value)
				}
			}
		}
		cat.byCode[strings.ToUpper(def.Code)] = len(cat.Units)
		cat.byCode[strings.ToUpper(e.Name)] = len(cat.Units)
		cat.Units = append(cat.Units, def)
	}
	return cat, nil
}

// ByCode looks up a UnitDef by code (case-insensitive).
func (c *UnitCatalogue) ByCode(code string) (UnitDef, bool) {
	idx, ok := c.byCode[strings.ToUpper(code)]
	if !ok {
		return UnitDef{}, false
	}
	return c.Units[idx], true
}

// IDByCode returns the 1-based unit type ID (matching unit_code_to_id) or 0 if not found.
func (c *UnitCatalogue) IDByCode(code string) int {
	idx, ok := c.byCode[strings.ToUpper(code)]
	if !ok {
		return 0
	}
	return idx + 1
}

// DefaultAnimGravityLevel is the default GravityLevel (+0x48) preset by the
// animscr.res loader 0x419320 (0x40400000 = 3.0) before parsing keys [C].
const DefaultAnimGravityLevel float32 = 3.0

// AnimScript is one animation hit-window / cone script entry from
// Resource\animscr.res (doc 04 §10b, S05 §3c).
type AnimScript struct {
	Code                 string
	StartTime            int     // ms hit window start
	EndTime              int     // ms hit window end
	Range                float32 // melee hit range
	StartForceTime       int     // ms when knock-back applies
	StartVerticalAngle   float32 // degrees
	EndVerticalAngle     float32 // degrees
	StartHorizontalAngle float32 // degrees
	EndHorizontalAngle   float32 // degrees
	GravityLevel         float32 // +0x48, default 3.0 (0x419320); truncated to int by 0x504010
	SoundScriptName      string
	AttackForce          float32
	VerticalAttackForce  float32
	EmitterFlag          int
	TerrainEmitterFlag   int
	// Emitters are the repeated Emitter* blocks in file order; each block
	// starts at an EmitterFileName line ("none" = unused slot).
	Emitters []AnimEmitter
	Raw      map[string]string
}

// AnimEmitter is one particle emitter block of a hit script: a pscript
// system spawned during [StartTime, EndTime] ms of the action at offset X/Y/Z
// (actor space) with a lock mode.
type AnimEmitter struct {
	FileName        string
	StartTime       int
	EndTime         int
	MinSeparateDist float32
	X, Y, Z         float32
	LockType        int
	WeaponType      int
}

// Used reports whether the emitter slot names a particle system.
func (e AnimEmitter) Used() bool {
	return e.FileName != "" && !strings.EqualFold(e.FileName, "none")
}

func parseAnimEmitters(doc *text.KeyValueDoc) []AnimEmitter {
	var out []AnimEmitter
	for _, p := range doc.Pairs {
		key := strings.ToLower(p.Key)
		if key == "emitterfilename" {
			out = append(out, AnimEmitter{FileName: p.Value})
			continue
		}
		if len(out) == 0 || !strings.HasPrefix(key, "emitter") {
			continue
		}
		e := &out[len(out)-1]
		switch key {
		case "emitterstarttime":
			e.StartTime = cAtoi(p.Value)
		case "emitterendtime":
			e.EndTime = cAtoi(p.Value)
		case "emitterminseparatedist":
			e.MinSeparateDist = cAtof32(p.Value)
		case "emitterx":
			e.X = cAtof32(p.Value)
		case "emittery":
			e.Y = cAtof32(p.Value)
		case "emitterz":
			e.Z = cAtof32(p.Value)
		case "emitterlocktype":
			e.LockType = cAtoi(p.Value)
		case "emitterweapontype":
			e.WeaponType = cAtoi(p.Value)
		}
	}
	return out
}

// AnimScriptCatalogue indexes Resource\animscr.res entries by code.
type AnimScriptCatalogue struct {
	Scripts []AnimScript
	byCode  map[string]int
}

// LoadAnimScripts reads and parses Resource\animscr.res from fsys.
func LoadAnimScripts(fsys *vfs.FS) (*AnimScriptCatalogue, error) {
	b, err := fsys.ReadFile("Resource/animscr.res")
	if err != nil {
		return nil, fmt.Errorf("resources: read animscr.res: %w", err)
	}
	return ParseAnimScripts(b)
}

// ParseAnimScripts decodes an animscr.res RES38 bank into an AnimScriptCatalogue.
func ParseAnimScripts(b []byte) (*AnimScriptCatalogue, error) {
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		return nil, fmt.Errorf("resources: parse animscr.res container: %w", err)
	}
	cat := &AnimScriptCatalogue{
		Scripts: make([]AnimScript, 0, len(c.Entries)),
		byCode:  make(map[string]int, len(c.Entries)),
	}
	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			return nil, fmt.Errorf("resources: animscr.res/%s payload: %w", e.Name, err)
		}
		doc, err := text.ParseKeyValue(pl)
		if err != nil {
			return nil, fmt.Errorf("resources: animscr.res/%s: %w", e.Name, err)
		}
		code := kvStr(doc, "Code")
		if code == "" {
			code = e.Name
		}
		grav := DefaultAnimGravityLevel
		if v, ok := doc.Get("GravityLevel"); ok {
			grav = cAtof32(v)
		}
		sc := AnimScript{
			Code:                 code,
			StartTime:            kvInt(doc, "StartTime"),
			EndTime:              kvInt(doc, "EndTime"),
			Range:                kvFloat32(doc, "Range"),
			StartForceTime:       kvInt(doc, "StartForceTime"),
			StartVerticalAngle:   kvFloat32(doc, "StartVerticalAngle"),
			EndVerticalAngle:     kvFloat32(doc, "EndVerticalAngle"),
			StartHorizontalAngle: kvFloat32(doc, "StartHorizontalAngle"),
			EndHorizontalAngle:   kvFloat32(doc, "EndHorizontalAngle"),
			GravityLevel:         grav,
			SoundScriptName:      kvStr(doc, "SoundScriptName"),
			AttackForce:          kvFloat32(doc, "AttackForce"),
			VerticalAttackForce:  kvFloat32(doc, "VerticalAttackForce"),
			EmitterFlag:          kvInt(doc, "EmitterFlag"),
			TerrainEmitterFlag:   kvInt(doc, "TerrainEmitterFlag"),
			Emitters:             parseAnimEmitters(doc),
			Raw:                  kvMap(doc),
		}
		cat.byCode[strings.ToUpper(sc.Code)] = len(cat.Scripts)
		cat.byCode[strings.ToUpper(e.Name)] = len(cat.Scripts)
		cat.Scripts = append(cat.Scripts, sc)
	}
	return cat, nil
}

// NewAnimScriptCatalogue indexes already decoded scripts by code (tests and
// tools; the game loads Resourcenimscr.res with LoadAnimScripts).
func NewAnimScriptCatalogue(scripts []AnimScript) *AnimScriptCatalogue {
	cat := &AnimScriptCatalogue{Scripts: append([]AnimScript(nil), scripts...), byCode: make(map[string]int, len(scripts))}
	for i, sc := range cat.Scripts {
		cat.byCode[strings.ToUpper(sc.Code)] = i
	}
	return cat
}

// ByCode looks up an AnimScript by code (case-insensitive).
func (c *AnimScriptCatalogue) ByCode(code string) (AnimScript, bool) {
	idx, ok := c.byCode[strings.ToUpper(code)]
	if !ok {
		return AnimScript{}, false
	}
	return c.Scripts[idx], true
}

// ScenarioStep is a parsed scenario\scenario_0N.scr step file (doc 04 §4.3, S07 §1).
type ScenarioStep struct {
	Code                 string
	StepNo               int
	WorldFileName        string
	UnitFileName         string
	ScriptFileName       string
	DescriptionFileName  string
	ObjectiveFileName    string
	ObjectiveMapFileName string
	Raw                  map[string]string
}

// LoadScenarioStep reads and parses a scenario step file (e.g. "scenario/scenario_01.scr").
func LoadScenarioStep(fsys *vfs.FS, path string) (*ScenarioStep, error) {
	b, err := fsys.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", path, err)
	}
	return ParseScenarioStep(b)
}

// ParseScenarioStep decodes a Key : value .scr scenario step file.
func ParseScenarioStep(b []byte) (*ScenarioStep, error) {
	doc, err := text.ParseKeyValue(b)
	if err != nil {
		return nil, err
	}
	return &ScenarioStep{
		Code:                 kvStr(doc, "code"),
		StepNo:               kvInt(doc, "StepNo"),
		WorldFileName:        kvStr(doc, "WorldFileName"),
		UnitFileName:         kvStr(doc, "UnitFileName"),
		ScriptFileName:       kvStr(doc, "ScriptFileName"),
		DescriptionFileName:  kvStr(doc, "DescriptionFileName"),
		ObjectiveFileName:    kvStr(doc, "ObjectiveFileName"),
		ObjectiveMapFileName: kvStr(doc, "ObjectiveMapFileName"),
		Raw:                  kvMap(doc),
	}, nil
}

func kvMap(doc *text.KeyValueDoc) map[string]string {
	m := make(map[string]string, len(doc.Pairs))
	for _, p := range doc.Pairs {
		m[strings.ToLower(p.Key)] = p.Value
	}
	return m
}

func kvStr(doc *text.KeyValueDoc, key string) string {
	v, _ := doc.Get(key)
	return v
}

// kvAll returns the values of every key line, in file order.
func kvAll(doc *text.KeyValueDoc, key string) []string {
	var out []string
	for _, kv := range doc.Pairs {
		if strings.EqualFold(kv.Key, key) {
			out = append(out, strings.TrimSpace(kv.Value))
		}
	}
	return out
}

func kvInt(doc *text.KeyValueDoc, key string) int {
	v, ok := doc.Get(key)
	if !ok {
		return 0
	}
	return cAtoi(v)
}

func kvFloat32(doc *text.KeyValueDoc, key string) float32 {
	v, ok := doc.Get(key)
	if !ok {
		return 0
	}
	return cAtof32(v)
}

// kvBoolDef is kvBool with a default for a missing key.
func kvBoolDef(doc *text.KeyValueDoc, key string, def bool) bool {
	if _, ok := doc.Get(key); !ok {
		return def
	}
	return kvBool(doc, key)
}

func kvBool(doc *text.KeyValueDoc, key string) bool {
	v, ok := doc.Get(key)
	if !ok {
		return false
	}
	low := strings.ToLower(strings.TrimSpace(v))
	return low == "1" || low == "true" || low == "yes" || low == "y"
}

// blurVertices reads the n BlurVertexX/Y/Z<i> (1-based) points of an item
// type (atof, so the "f" suffix of the shipped values is ignored).
func blurVertices(doc *text.KeyValueDoc, n int) [][3]float32 {
	if n <= 0 {
		return nil
	}
	out := make([][3]float32, n)
	for i := range out {
		k := strconv.Itoa(i + 1)
		out[i] = [3]float32{kvFloat32(doc, "BlurVertexX"+k), kvFloat32(doc, "BlurVertexY"+k), kvFloat32(doc, "BlurVertexZ"+k)}
	}
	return out
}
