package resources

import (
	"strings"

	"joanofarc/internal/format/text"
)

// ObjectLevel is one damage level entry of an object .pro (type record
// T+0x67/+0x77/+0x87/+0x97 + 4*i, docs/ghidra/i31 1.2). Entry i belongs to
// level i+1: the item uses Model at that level and steps down to level i when
// its HP falls to Margin or below.
type ObjectLevel struct {
	Margin int    // LevelMargin (GATE, OBSTACLE, HOUSE, Castle Wall only)
	Kind   int    // transition kind byte: 0 AnimName, 1 ModelName, 2 ModelName+AnimName, 3 AddModelName, 4 ModelName2
	Model  string // ModelName / AddModelName / ModelName2 ("" = base Model)
	Anim   string // AnimName
}

// ObjectEmitter is one EmitterName block of an object .pro (type record
// T+0x172.. names, T+0x132.. offsets, T+0x162.. yaws; slot 2 is the effect
// T+0x17A and slot 3 the effect T+0x17E the structure handlers spawn [S]).
type ObjectEmitter struct {
	Name    string
	X, Y, Z float32
	Dir     float32
}

// ObjectProto is the part of an object type record the destructible
// structures read (parser 0x4A0160).
type ObjectProto struct {
	ItemType      string // ItemType (STD.SET ITEMTYPE name, "Castle Wall" is index 4)
	StructionType string // T+0x1C name (Tower, Wall, Gate, WoodGate, WoodDoor, Trunk)
	Model         string // base model (level 0)
	HP            int    // T+0x5E
	NotBlock      int    // T+0x3E (GATE only)
	NeedKey       int    // T+0x66 (GATE, BOX, KEG)
	Levels        []ObjectLevel
	Width, Height int // T+0x24 / T+0x26 (footprint of the gate reach rays)
	// HasBoundingBox is T+0x1C5: a gate with it gets a navigation box
	// (0x6AFB10) instead of the line-of-sight quads of 0x48D4B0.
	HasBoundingBox int
	// NavBox is the navigation box T+0x1C7 (min x, y, z, max x, y, z): the
	// six values that follow a non-zero HasBoundingBox, read by position
	// with their key tokens skipped (0x4A0160 l.648-673; BoxX1 .. BoxZ2 in
	// the shipped files).
	NavBox [6]float32
	// ItemUsage is T+0x1E7 (BOTH 0, AI 1, MAIN 2): the walk-mesh layer the
	// navigation box is written to (0x478B40, 0x493060, 0x48D4B0).
	ItemUsage int
	// NeedCollision is T+0x1C2: the shown item owns a physics body
	// (0x4227C0 -> 0x6ADBF0).
	NeedCollision bool
	// Collision holds the CollisionType block (T+0x1E9) as lower-case keys
	// for physics.ShapeFromRaw; nil without a CollisionType key.
	Collision map[string]string
	// Sound, Sound2, Sound3 are T+0x231 (open/close, box break), T+0x235
	// (LAHIRE hit) and T+0x239 (destroyed).
	Sound, Sound2, Sound3 string
	Emitters              []ObjectEmitter
}

// ParseObjectProto reads the level block of an object .pro in key order
// (0x4A0160): the keys are consumed by position, as the original does.
//
//	GATE:                         HP, [notBlock], [NeedKey], ModelLevel, per level: LevelMargin, AnimName | ModelName [AnimName]
//	OBSTACLE, HOUSE, Castle Wall: HP, ModelLevel, per level: LevelMargin, AnimName | ModelName [AnimName] | AddModelName | ModelName2
//	BOX, KEG:                     [NeedKey], ModelLevel, per level: AnimName | ModelName [AnimName]
func ParseObjectProto(doc *text.KeyValueDoc, itemClass string) ObjectProto {
	p := ObjectProto{
		ItemType: kvStr(doc, "ItemType"), StructionType: kvStr(doc, "StructionType"), Model: kvStr(doc, "Model"),
		Width: kvInt(doc, "Width"), Height: kvInt(doc, "Height"), HasBoundingBox: kvInt(doc, "HasBoundingBox"),
		Sound: kvStr(doc, "Sound"), Sound2: kvStr(doc, "Sound2"), Sound3: kvStr(doc, "Sound3"),
	}
	p.ItemUsage, p.NeedCollision = itemUsageID(kvStr(doc, "ItemUsage")), kvBool(doc, "NeedCollision")
	pairs := doc.Pairs
	for i, kv := range pairs {
		switch {
		case strings.EqualFold(kv.Key, "HasBoundingBox") && cAtoi(kv.Value) != 0:
			for j := 0; j < 6 && i+1+j < len(pairs); j++ {
				p.NavBox[j] = cAtof32(pairs[i+1+j].Value)
			}
		case strings.EqualFold(kv.Key, "CollisionType"):
			p.Collision = map[string]string{"collisiontype": kv.Value}
			for j := i + 1; j < len(pairs) && j <= i+6; j++ {
				p.Collision[strings.ToLower(pairs[j].Key)] = pairs[j].Value
			}
		}
	}
	for i, kv := range pairs {
		if !strings.EqualFold(kv.Key, "EmitterName") {
			continue
		}
		e := ObjectEmitter{Name: strings.TrimSpace(kv.Value)}
		for j := i + 1; j < len(pairs) && j <= i+5; j++ {
			v := float32(cAtoi(pairs[j].Value))
			switch strings.ToLower(pairs[j].Key) {
			case "emitterx":
				e.X = v
			case "emittery":
				e.Y = v
			case "emitterz":
				e.Z = v
			case "emitterdirection":
				e.Dir = v
			}
		}
		p.Emitters = append(p.Emitters, e)
	}
	find := func(key string) int {
		for i, kv := range pairs {
			if strings.EqualFold(kv.Key, key) {
				return i
			}
		}
		return -1
	}
	is := func(i int, key string) bool { return i < len(pairs) && strings.EqualFold(pairs[i].Key, key) }
	val := func(i int) int {
		if i < len(pairs) {
			return cAtoi(pairs[i].Value)
		}
		return 0
	}
	cls := strings.ToUpper(strings.TrimSpace(itemClass))
	wallType := strings.EqualFold(strings.TrimSpace(p.ItemType), "Castle Wall")
	// tail reads the per-level model/anim keys of entry l starting at i and
	// returns the next index.
	tail := func(i int, lv *ObjectLevel, extra bool) int {
		switch {
		case is(i, "AnimName"):
			lv.Kind, lv.Anim = 0, pairs[i].Value
			return i + 1
		case is(i, "ModelName"):
			lv.Kind, lv.Model = 1, pairs[i].Value
			i++
			if is(i, "AnimName") {
				lv.Kind, lv.Anim = 2, pairs[i].Value
				i++
			}
			return i
		case extra && is(i, "AddModelName"):
			lv.Kind, lv.Model = 3, pairs[i].Value
			return i + 1
		case extra && is(i, "ModelName2"):
			lv.Kind, lv.Model = 4, pairs[i].Value
			return i + 1
		}
		return i
	}
	switch {
	case cls == "GATE" || cls == "OBSTACLE" || cls == "HOUSE" || wallType:
		i := find("HP")
		if i < 0 {
			return p
		}
		gate := cls == "GATE"
		p.HP = val(i)
		i++
		if gate && is(i, "notBlock") {
			p.NotBlock = val(i)
			i++
		}
		if gate && is(i, "NeedKey") {
			p.NeedKey = val(i)
			i++
		}
		n := val(i) // ModelLevel
		i++
		for l := 0; l < n && l < 4; l++ {
			lv := ObjectLevel{Margin: val(i)}
			i = tail(i+1, &lv, !gate)
			p.Levels = append(p.Levels, lv)
		}
	case cls == "BOX" || cls == "KEG":
		i := find("NeedKey")
		if i >= 0 {
			p.NeedKey = val(i)
			i++
		} else if i = find("ModelLevel"); i < 0 {
			return p
		}
		n := val(i)
		i++
		for l := 0; l < n && l < 4; l++ {
			var lv ObjectLevel
			i = tail(i, &lv, false)
			p.Levels = append(p.Levels, lv)
		}
	}
	return p
}
