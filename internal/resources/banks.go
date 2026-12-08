package resources

import (
	"fmt"
	"strings"

	"joanofarc/internal/format/res"
	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// ItemDef is one item definition parsed from item\item.res or a loose .pro
// property file (doc 03 §13, doc 04 §4.3, S06 §3.1).
type ItemDef struct {
	Code                      string
	ItemClass                 string
	ItemType                  string
	Width                     int
	Height                    int
	Weight                    float32
	Quantity                  int
	MaxQuantity               int
	Price                     int
	Damage                    int
	IncDamage                 int
	MinLevel                  int
	MaxLevel                  int
	Defense                   int
	Duration                  int
	Pickable                  bool
	CanSell                   bool
	CanDrop                   bool
	UniqueItem                bool
	UseImmediately            bool
	ShowArmoryInterface       bool
	OpenWithInteract          bool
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
	return ItemDef{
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
		CanSell:                   kvBool(doc, "CanSell"),
		CanDrop:                   kvBool(doc, "CanDrop"),
		UniqueItem:                kvBool(doc, "UniqueItem"),
		UseImmediately:            kvBool(doc, "UseImmediately"),
		ShowArmoryInterface:       kvBool(doc, "ShowArmoryInterface"),
		OpenWithInteract:          kvBool(doc, "OpenWithInteract"),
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
		Raw:                       raw,
	}, nil
}

// ByCode looks up an ItemDef by code (case-insensitive).
func (c *ItemCatalogue) ByCode(code string) (ItemDef, bool) {
	idx, ok := c.byCode[strings.ToUpper(code)]
	if !ok {
		return ItemDef{}, false
	}
	return c.Items[idx], true
}

// IDByCode returns the 1-based item type ID (matching item_code_to_id) or 0 if not found.
func (c *ItemCatalogue) IDByCode(code string) int {
	idx, ok := c.byCode[strings.ToUpper(code)]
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
	Model           string
	ActionTable     string
	Raw             map[string]string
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
		doc, err := text.ParseKeyValue(pl)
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
			Model:           kvStr(doc, "Model"),
			ActionTable:     kvStr(doc, "AnimateCode"),
			Raw:             kvMap(doc),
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
	SoundScriptName      string
	EmitterFlag          int
	Raw                  map[string]string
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
			SoundScriptName:      kvStr(doc, "SoundScriptName"),
			EmitterFlag:          kvInt(doc, "EmitterFlag"),
			Raw:                  kvMap(doc),
		}
		cat.byCode[strings.ToUpper(sc.Code)] = len(cat.Scripts)
		cat.byCode[strings.ToUpper(e.Name)] = len(cat.Scripts)
		cat.Scripts = append(cat.Scripts, sc)
	}
	return cat, nil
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

func kvBool(doc *text.KeyValueDoc, key string) bool {
	v, ok := doc.Get(key)
	if !ok {
		return false
	}
	low := strings.ToLower(strings.TrimSpace(v))
	return low == "1" || low == "true" || low == "yes" || low == "y"
}
