package resources

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"

	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// StageObject is one CreateObject block of a stage .stg (0x44E5F0 -> 0x4F3DF0,
// docs/ghidra/i13-save-remaining.md §4.1). Positions are stage-local.
type StageObject struct {
	ObjectName string
	ObjectFile string // type name, looked up as Path+ObjectFile
	Path       string // e.g. Object\Models_Items\Accessories\Treasurebox\
	X, Y, Z    float32
	HD         float64 // degrees, full precision (the original parses doubles)
	Scale      float32
	// HasScale reports the Scale key: 0x4F3DF0 l.264-273 stores its atof
	// in object +0x6E (0x49CAC0); without it the base init leaves 1.0.
	HasScale bool
	// HasInitState reports the InitState key (0x4F3DF0 l.276-291).
	HasInitState  bool
	Kingdom       string
	Treasure      string // container content item code ("" = none)
	TreasureLevel int    // -1 = item default
	InitState     int
	// FinalState is the gate's FinalState key (0x4F3DF0 -> gate +0xD2,
	// atoi to a byte) [C i63 Q6.5].
	FinalState int
	// TriggerType is the item's TriggerType key (0x4F3DF0 l.303-311): when
	// the key is present the created item's +0x7E becomes the trigger bit of
	// the name (StageTriggerBit, 0 for an unknown name such as "0"),
	// replacing the value the class constructor preset.
	TriggerType    string
	HasTriggerType bool
	// TriggerItemName is the key of the same name (0x4F3DF0 l.313-322): on
	// an item of class 13 (SWITCH) the name is copied to switch +0xC2; the
	// token is read with a 0x40 limit, so at most 63 characters.
	TriggerItemName string
	// Width, Length and Height are the WIDTH / LENGTH / HEIGHT keys (atoi);
	// the largest of the three sizes an EnlargeSceneSector item (0x4F3DF0
	// l.173-206).
	Width, Length, Height int
}

// ParseStageObjects extracts the CreateObject blocks of a .stg payload in file
// order.
func ParseStageObjects(b []byte) ([]StageObject, error) {
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil, fmt.Errorf("resources: parse stage objects: %w", err)
	}
	f64 := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
	var out []StageObject
	for i := range blocks {
		blk := &blocks[i]
		if blk.Kind != "CreateObject" {
			continue
		}
		str, f32, num := blockGetter(blk)
		o := StageObject{
			ObjectName: str("ObjectName"), ObjectFile: str("ObjectFile"), Path: str("Path"),
			X: f32("X"), Y: f32("Y"), Z: f32("Z"), HD: f64(str("HD")), Scale: f32("Scale"),
			Kingdom: str("Kingdom"), Treasure: str("Treasure"), TreasureLevel: -1, InitState: num("InitState"),
			FinalState: num("FinalState"),
		}
		if _, ok := blk.Get("TreasureLevel"); ok {
			o.TreasureLevel = num("TreasureLevel")
		}
		_, o.HasScale = blk.Get("Scale")
		_, o.HasInitState = blk.Get("InitState")
		if _, ok := blk.Get("TriggerType"); ok {
			o.TriggerType, o.HasTriggerType = str("TriggerType"), true
		}
		if o.TriggerItemName = str("TriggerItemName"); len(o.TriggerItemName) > 0x3F {
			o.TriggerItemName = o.TriggerItemName[:0x3F]
		}
		o.Width, o.Length, o.Height = num("WIDTH"), num("LENGTH"), num("HEIGHT")
		out = append(out, o)
	}
	return out, nil
}

// LoadStageObjects reads the CreateObject blocks of the stage file rel.
func LoadStageObjects(fsys *vfs.FS, rel string) ([]StageObject, error) {
	b, err := fsys.ReadFile(rel)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", rel, err)
	}
	return ParseStageObjects(b)
}

// ObjectType is one object type of the original's object table (0x4A36C0):
// the `.pro` files under item\Object.
type ObjectType struct {
	ID        int    // 250 + the 1-based position in the table, see LoadObjectTypes
	Code      string // lower-cased Path+ObjectFile with backslashes, e.g. object\models_items\accessories\squarebox\squbox
	ItemClass string // .pro ItemClass (BOX, HOUSE, GATE, ...)
	ModelCode string // .pro Code: the model path the save stores (canonical case)
	// Damage, Defense and Duration are the .pro values the item record keeps.
	Damage, Defense, Duration int
	OpenWithInteract          bool
	// ModifyCamera (.pro, item +0x1E0): the object takes part in the camera
	// boom ray test of 0x424010 (i33 6, i45 sec 1).
	ModifyCamera bool
	// CanTransparent (.pro, item +0x1DF): crossed by the camera boom ray the
	// object turns translucent instead of blocking (0x424010, i47 section 9).
	CanTransparent bool
	// EnlargeSceneSector (.pro, type +0x1E1): the stage item loader grows
	// the scene sector that holds the object (0x4F3DF0, i33 6).
	EnlargeSceneSector bool
	// ItemType is the .pro ItemType name (STD.SET ITEMTYPE row, type +0x02):
	// "Grass Terrain Object" is class 6, the sector decorations (i39 2.7).
	ItemType string
	// Proto is the destructible level block and footprint (0x4A0160).
	Proto ObjectProto
	// MiscAnim is type +0x87 of a "Miscellaneous Object" (item type 0x25,
	// 0x4A0160 l.149-158): the two pairs after Name are read by position,
	// the level count (+0x31) and the animation name the PLAY_ANIMATION
	// trigger starts (0x433670).
	MiscAnim string
	// Light2d is the HasLight2d block (0x4A0160, type +0x1B1..+0x1C1).
	Light2d Light2d
	// Light is the HasLight block (0x4A0160, type +0x186..+0x1AD).
	Light ItemLight
}

// ItemLight is the dynamic light of an item type (0x4A0160 HasLight branch,
// type +0x186..+0x1AD), created for each item actor by 0x49B7A0. The
// reader takes the values after HasLight by position, skipping each label
// token: light_type (+0x187, atoi), Red, Green, Blue, Alpha (+0x189..
// +0x18C bytes, the light colour dword +0x34), HD (+0x199; degrees when its
// label is "HD", else radians), V (+0x19D; degrees when its label is "VD"),
// X, Y, Z (+0x18D..+0x195), ATT0..ATT2 (+0x1A1..+0x1A9), Radius (+0x1AD)
// and the rest of the ModifyEffect line minus its last character
// (0x589F10, then 0x4B03E0: "NONE" 0, "RANDOM_ATTENUATION" 1, any other 0,
// case-insensitive) as the light group mode (+0x188).
type ItemLight struct {
	Has     bool // +0x186
	Type    int  // +0x187: 0 ambient, 1 directional, 2 spot, 3 point
	Colour  [4]uint8
	H, V    float32
	X, Y, Z float32
	Att     [3]float32
	Radius  float32
	Mode    int // +0x188
}

// cAtofPrefix is C atof: the longest leading decimal number of s ("0.003;"
// reads 0.003), 0 when there is none.
func cAtofPrefix(s string) float64 {
	s = strings.TrimSpace(s)
	end := 0
	seenDigit, seenDot, seenExp := false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			seenDigit = true
		case (c == '+' || c == '-') && (i == 0 || s[i-1] == 'e' || s[i-1] == 'E'):
		case c == '.' && !seenDot && !seenExp:
			seenDot = true
		case (c == 'e' || c == 'E') && seenDigit && !seenExp:
			seenExp = true
		default:
			i = len(s)
			continue
		}
		end = i + 1
	}
	for end > 0 {
		if v, err := strconv.ParseFloat(s[:end], 64); err == nil {
			return v
		}
		end--
	}
	return 0
}

// parseItemLight reads the HasLight block of a .pro document.
func parseItemLight(doc *text.KeyValueDoc) ItemLight {
	for i, p := range doc.Pairs {
		if !strings.EqualFold(p.Key, "HasLight") {
			continue
		}
		pair := func(k int) text.KeyValuePair {
			if i+k < len(doc.Pairs) {
				return doc.Pairs[i+k]
			}
			return text.KeyValuePair{}
		}
		f := func(k int) float32 { return float32(cAtofPrefix(pair(k).Value)) }
		l := ItemLight{Has: byte(cAtoi(p.Value)) != 0, Type: int(byte(cAtoi(pair(1).Value)))}
		for c := 0; c < 4; c++ {
			l.Colour[c] = byte(cAtoi(pair(2 + c).Value))
		}
		// local_514 / local_518 = 1.0, or 0.017453292 for the degree label;
		// stored float(atof * k).
		ang := func(k int, deg string) float32 {
			m := 1.0
			if strings.EqualFold(pair(k).Key, deg) {
				m = float64(float32(0.017453292))
			}
			return float32(cAtofPrefix(pair(k).Value) * m)
		}
		l.H, l.V = ang(6, "HD"), ang(7, "VD")
		l.X, l.Y, l.Z = f(8), f(9), f(10)
		l.Att = [3]float32{f(11), f(12), f(13)}
		l.Radius = f(14)
		eff := pair(15).Value
		if eff != "" {
			eff = eff[:len(eff)-1]
		}
		if strings.EqualFold(eff, "RANDOM_ATTENUATION") {
			l.Mode = 1
		}
		return l
	}
	return ItemLight{}
}

// Light2d is the static glow of an object type (0x4A0160): HasLight2d
// (+0x1B1, atoi), the billboard size (+0x1B2, atoi) and the offset X, Y, Z
// (+0x1B6 / +0x1BA / +0x1BE, atof). The reader takes the four values after
// the HasLight2d key positionally, skipping their label tokens unread.
type Light2d struct {
	Has     bool
	Range   int
	X, Y, Z float32
}

// parseLight2d reads the HasLight2d block of a .pro document.
func parseLight2d(doc *text.KeyValueDoc) Light2d {
	for i, p := range doc.Pairs {
		if !strings.EqualFold(p.Key, "HasLight2d") {
			continue
		}
		val := func(k int) string {
			if i+k < len(doc.Pairs) {
				return doc.Pairs[i+k].Value
			}
			return ""
		}
		return Light2d{Has: byte(cAtoi(p.Value)) != 0, Range: cAtoi(val(1)),
			X: cAtof32(val(2)), Y: cAtof32(val(3)), Z: cAtof32(val(4))}
	}
	return Light2d{}
}

// ObjectTypes indexes the object table by code.
type ObjectTypes struct {
	Types  []ObjectType
	byCode map[string]int
}

// Lookup finds a type by Path+ObjectFile (case-insensitive, either slash).
func (o *ObjectTypes) Lookup(pathName, file string) (ObjectType, bool) {
	k := objectKey(pathName + file)
	i, ok := o.byCode[k]
	if !ok {
		return ObjectType{}, false
	}
	return o.Types[i], true
}

func objectKey(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "/", "\\"))
}

// itemResRows is the number of rows of item.res: the object table continues
// the type ids after them (goldTreasurebox = 289 = 250 + 39).
const itemResRows = 250

// LoadObjectTypes builds the object table from the `.pro` files under
// item\Object. The ids match the retail saves (M2: SQUBOX 283, Cylinder 261,
// goldTreasurebox 289, house01 379, french_flag 475, Bridge 731, Door 747): the
// files are enumerated depth first, every directory in case-insensitive name
// order, and numbered after the item.res rows [C on 13 of 13 retail ids].
func LoadObjectTypes(fsys *vfs.FS) (*ObjectTypes, error) {
	type ent struct {
		segs []string
		key  string
		e    vfs.Entry
	}
	var list []ent
	for _, e := range fsys.Glob(".pro") {
		p := strings.ReplaceAll(e.RelPath, "\\", "/")
		if !strings.HasPrefix(strings.ToLower(p), "item/object/") {
			continue
		}
		rel := p[len("item/"):]
		segs := strings.Split(strings.ToLower(rel), "/")
		list = append(list, ent{segs: segs, key: rel, e: e})
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i].segs, list[j].segs
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
	if len(list) == 0 {
		return nil, fmt.Errorf("resources: no item/Object .pro files")
	}
	ot := &ObjectTypes{byCode: map[string]int{}}
	// The ~800 small files are read concurrently (seek-bound on a spinning or
	// external disk); the table is still built in the sorted order.
	blobs := make([][]byte, len(list))
	errs := make([]error, len(list))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)
	for i := range list {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			blobs[i], errs[i] = fsys.ReadFile(list[i].e.RelPath)
			<-sem
		}(i)
	}
	wg.Wait()
	for i, l := range list {
		b, err := blobs[i], errs[i]
		if err != nil {
			return nil, err
		}
		doc, err := text.ParseKeyValue(b)
		if err != nil {
			return nil, fmt.Errorf("resources: %s: %w", l.e.RelPath, err)
		}
		code := strings.TrimSuffix(l.key, path.Ext(l.key))
		t := ObjectType{ID: itemResRows + 1 + i, Code: objectKey(code), ItemClass: kvStr(doc, "ItemClass"), ModelCode: kvStr(doc, "Code"),
			Damage: kvInt(doc, "Damage"), Defense: kvInt(doc, "Defense"), Duration: kvInt(doc, "Duration"),
			OpenWithInteract: kvBool(doc, "OpenWithInteract"), ModifyCamera: kvBool(doc, "ModifyCamera"),
			CanTransparent: kvBool(doc, "CanTransparent"), EnlargeSceneSector: kvBool(doc, "EnlargeSceneSector"),
			ItemType: kvStr(doc, "ItemType")}
		t.Proto = ParseObjectProto(doc, t.ItemClass)
		t.MiscAnim = parseMiscAnim(doc, t.ItemType)
		t.Light2d = parseLight2d(doc)
		t.Light = parseItemLight(doc)
		ot.byCode[t.Code] = len(ot.Types)
		ot.Types = append(ot.Types, t)
	}
	return ot, nil
}

// miscItemType is the STD.SET ITEMTYPE name of item type 0x25.
const miscItemType = "Miscellaneous Object"

// parseMiscAnim is the item type 0x25 branch of 0x4A0160: after the Name
// value the reader skips a key and reads the level count, skips a key and
// reads the animation name (ModelLevel and AnimName in the shipped files).
func parseMiscAnim(doc *text.KeyValueDoc, itemType string) string {
	if !strings.EqualFold(strings.TrimSpace(itemType), miscItemType) {
		return ""
	}
	for i, kv := range doc.Pairs {
		if strings.EqualFold(kv.Key, "Name") {
			if i+2 < len(doc.Pairs) {
				return strings.TrimSpace(doc.Pairs[i+2].Value)
			}
			return ""
		}
	}
	return ""
}
