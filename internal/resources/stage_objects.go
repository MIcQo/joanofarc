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
	ObjectName    string
	ObjectFile    string // type name, looked up as Path+ObjectFile
	Path          string // e.g. Object\Models_Items\Accessories\Treasurebox\
	X, Y, Z       float32
	HD            float64 // degrees, full precision (the original parses doubles)
	Scale         float32
	Kingdom       string
	Treasure      string // container content item code ("" = none)
	TreasureLevel int    // -1 = item default
	InitState     int
	// FinalState is the gate's FinalState key (0x4F3DF0 -> gate +0xD2,
	// atoi to a byte) [C i63 Q6.5].
	FinalState int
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
	// ItemType is the .pro ItemType name (STD.SET ITEMTYPE row, type +0x02):
	// "Grass Terrain Object" is class 6, the sector decorations (i39 2.7).
	ItemType string
	// Proto is the destructible level block and footprint (0x4A0160).
	Proto ObjectProto
	// Light2d is the HasLight2d block (0x4A0160, type +0x1B1..+0x1C1).
	Light2d Light2d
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
			CanTransparent: kvBool(doc, "CanTransparent"), ItemType: kvStr(doc, "ItemType")}
		t.Proto = ParseObjectProto(doc, t.ItemClass)
		t.Light2d = parseLight2d(doc)
		ot.byCode[t.Code] = len(ot.Types)
		ot.Types = append(ot.Types, t)
	}
	return ot, nil
}
