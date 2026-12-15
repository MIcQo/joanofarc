// Package structure is the destructible-structure runtime of the original
// item classes GATE, OBSTACLE, HOUSE, WALL, BOX and KEG (docs/ghidra/i31
// sections 1 and 4, i30a top gaps 1, 2, 4, 7, i30b G1, i40 1.2): HP and damage
// levels with model swap, who may damage what, fades, tower fire, the gate
// open/close state machine, breakable containers and the explosive keg chain.
//
// The package is pure logic over an absolute millisecond clock: the engine
// feeds hit events and the clock, and reads the state back (model, clip,
// collision, blockers, sounds and effects through hooks).
package structure

import (
	"math"
	"strings"

	"joanofarc/internal/physics"
	"joanofarc/internal/resources"
)

// Item classes: the STD.SET ITEMCLASS index in the type word T+0 (factory
// 0x49EA90).
const (
	ClassGate     = 1
	ClassObstacle = 2
	ClassHouse    = 3
	ClassWall     = 4
	ClassBox      = 10
	ClassSwitch   = 13
	ClassKeg      = 18
)

// StructionType values (T+0x1C).
const (
	StructTower    = 1
	StructWall     = 2
	StructGate     = 3
	StructWoodGate = 4
	StructWoodDoor = 5
	StructTrunk    = 6
)

// StructionID maps a .pro StructionType name to its value (0 none).
func StructionID(name string) int {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "TOWER":
		return StructTower
	case "WALL":
		return StructWall
	case "GATE":
		return StructGate
	case "WOODGATE":
		return StructWoodGate
	case "WOODDOOR":
		return StructWoodDoor
	case "TRUNK":
		return StructTrunk
	}
	return 0
}

// Event kinds (event record [0], 0x485F20).
const (
	EvMelee     = 1
	EvGateOrder = 0x20
	EvArrow     = 0x40
	EvInteract  = 0x200
	EvFire      = 0x2000
	EvSiege     = 0x4000
)

// Fade rates (model +0x30) and the area radius of an exploding keg.
const (
	RateGate     float32 = -0.3 // 0xBE99999A: gate kind 2, wall ghost and add-model
	RateObstacle float32 = -0.2 // 0xBE4CCCCD: obstacle and house
	RateBox      float32 = -0.5 // 0xBF000000: opened box
	KegRadius    float32 = 200  // 0x43480000
)

// Constants of the gate rules (i31 4.1).
const (
	// InteractRangeSq is 0x9D3E24: an operator stands within 200 units.
	InteractRangeSq = 40000.0
	// BlockRangeSq is 0x9D3968: a gate cannot close on an engine, a mounted
	// unit or a horse within 300 units (planar).
	BlockRangeSq = 90000.0
	// BlockBox is the half size of the scene box scanned around the gate
	// (200.0 + 100.0).
	BlockBox = 300.0
	// DefaultClipMs is the length of a gate or break clip the host has no
	// animation for: the remaining-time helpers return 0.0 without a model
	// (+0x86), an animation (+4) or (boxes) a clip for the level, so the
	// transition happens on the next tick [C: 0x41D280, 0x48C890, 0x48A070;
	// i53].
	DefaultClipMs = 0
)

// FadeMs is the fade length 1000.0 / |rate| (0x9D0338 is the double 1000.0).
func FadeMs(rate float32) float64 {
	if rate == 0 {
		return 0
	}
	return 1000.0 / math.Abs(float64(rate))
}

// Fade is a model alpha fade (model +0x30 rate, +0x38 start stamp).
type Fade struct {
	Active bool
	Start  uint32
	Rate   float32
}

// Done is the fade-finished test clock - start > 1000/|rate| (rate 0 is done
// at once). An inactive fade is never done.
func (f Fade) Done(clock uint32) bool {
	if !f.Active {
		return false
	}
	if f.Rate == 0 {
		return true
	}
	return float64(clock-f.Start) > FadeMs(f.Rate)
}

// Proto is the type record part the structures read.
type Proto struct {
	TypeID int
	// Dir is the VFS directory of the .pro (item\<dir of T+0x10>), where the
	// level models are loaded from (0x4A3F20).
	Dir           string
	Class         int
	Struction     int
	HP            int32 // T+0x5E
	NotBlock      bool
	NeedKey       int
	Levels        []resources.ObjectLevel // entry i = level i+1
	Model         string
	Width, Height int
	HasBox        bool // T+0x1C5 HasBoundingBox (gates: a nav box, no sight quads)
	// NavBox is the navigation box T+0x1C7 (min, max) and ItemUsage the
	// T+0x1E7 byte (BOTH 0, AI 1, MAIN 2) that picks the walk-mesh layer.
	NavBox    [6]float32
	ItemUsage int
	// NeedCollision is T+0x1C2 (the item owns a physics body); Shape the
	// CollisionType block T+0x1E9, HasShape false without one.
	NeedCollision    bool
	Shape            physics.Shape
	HasShape         bool
	Damage           int32 // item +0x72 (.pro Damage): the d of a keg blast
	OpenWithInteract bool  // T+0x25E (BOX)
	ModifyCamera     bool  // T+0x1E0: blocks the camera boom (0x424010)
	Sound            string
	Sound2           string
	Sound3           string
	// Effect1 / Effect2 are the effects T+0x17A / T+0x17E (emitter slots 2
	// and 3 of the .pro) [S].
	Effect1, Effect2 resources.ObjectEmitter
}

// NewProto builds the proto of an object type of a structure class.
func NewProto(t resources.ObjectType, class int) *Proto {
	p := &Proto{
		TypeID: t.ID, Dir: protoDir(t.Code), Class: class, Struction: StructionID(t.Proto.StructionType),
		HP: int32(t.Proto.HP), NotBlock: t.Proto.NotBlock != 0, NeedKey: t.Proto.NeedKey,
		Levels: t.Proto.Levels, Model: t.Proto.Model, Width: t.Proto.Width, Height: t.Proto.Height, HasBox: t.Proto.HasBoundingBox != 0,
		Damage: int32(t.Damage), OpenWithInteract: t.OpenWithInteract, ModifyCamera: t.ModifyCamera,
		Sound: t.Proto.Sound, Sound2: t.Proto.Sound2, Sound3: t.Proto.Sound3,
	}
	p.NavBox, p.ItemUsage, p.NeedCollision = t.Proto.NavBox, t.Proto.ItemUsage, t.Proto.NeedCollision
	if t.Proto.Collision != nil {
		p.Shape, p.HasShape = physics.ShapeFromRaw(t.Proto.Collision)
	}
	if len(t.Proto.Emitters) > 2 {
		p.Effect1 = t.Proto.Emitters[2]
	}
	if len(t.Proto.Emitters) > 3 {
		p.Effect2 = t.Proto.Emitters[3]
	}
	return p
}

// margin is LevelMargin[level-1] (T+0x67+4(level-1)).
func (p *Proto) margin(level int) int32 {
	if level < 1 || level > len(p.Levels) {
		return 0
	}
	return int32(p.Levels[level-1].Margin)
}

// kind is the transition kind byte T+0x97+(level-1).
func (p *Proto) kind(level int) int {
	if level < 1 || level > len(p.Levels) {
		return -1
	}
	return p.Levels[level-1].Kind
}

// GateState is gate +0xD1.
type GateState uint8

// Gate states.
const (
	GateClosed       GateState = 0
	GateOpen         GateState = 1
	GateClosing      GateState = 2
	GateOpening      GateState = 3
	GateClosePending GateState = 4
)

// Structure is one live structure item.
type Structure struct {
	ID    int // item recno
	Name  string
	Proto *Proto
	Pos   [3]float32 // item +0x56 (world)
	Yaw   float32    // item +0x62, radians
	// Scale is item +0x6E (.stg Scale), the model scale +0x28.
	Scale float32
	// HitShape is the item model's collision shape (+0xB8) fixed at the
	// first show 0x4227C0: the .pro CollisionType when set, else the
	// default sphere of 0x41E850 (the shown model's geometry sphere); the
	// level swap 0x4F1760 keeps it [C: i71 Q1]. Kind 0 without a model.
	HitShape physics.Shape
	// Nation is item +8 (0 none).
	Nation int
	// Trigger is item +0x7E: 0x200 from the class constructors (every gate
	// 0x48C360, a box whose type has OpenWithInteract 0x489FB0), replaced by
	// the .stg TriggerType key when the object has one (0x4F3DF0). The
	// interact search 0x4D6320 and the gate handler 0x48CAF0 read it.
	Trigger uint32
	// TargetName / Target are switch +0xC2 / +0x103 (class 13): the .stg
	// TriggerItemName and the item it resolves to on the switch's first
	// event (0x479270); the name is cleared once resolved.
	TargetName string
	Target     int

	HP, MaxHP int32 // gate/obstacle/house +0xC2/+0xC6, wall +0xC6/+0xCA
	Level     int   // +0x52: ModelLevel at start, 0 = base model

	Invulnerable bool      // gate +0xCF, wall +0xE6
	NeedKey      int       // gate +0xCE (locked when != 0)
	Attacked     bool      // gate +0xD0
	State        GateState // gate +0xD1
	// FinalState is gate +0xD2, the .stg FinalState byte (0x4F3DF0); the RTS
	// hover 0x44AC60 offers a gate as an attack target only while +0xD2 == 1
	// and +0xD1 != +0xD2 [C i63 Q6.5].
	FinalState GateState
	// Blockers: the gate's navigation blockers are inserted (0x48D4B0).
	Blockers bool

	// Fade is the model fade (+0x30/+0x38).
	Fade Fade
	// Ghost is the wall's old model kept fading after a kind-1 step (+0xD2,
	// its level +0xD6); GhostLevel is -1 when there is none.
	Ghost      Fade
	GhostLevel int
	// AddLevel is the wall add-model level (+0xDE, kind 3), -1 none; AddFade
	// its fade once its clip ended.
	AddLevel int
	AddStart uint32
	AddFade  Fade
	// Fire: the tower fire emitters are attached (+0x96/+0x98).
	Fire bool

	// CollisionOff: model collision kind 0 and body disabled.
	CollisionOff bool
	// NavRemoved: the obstacle's navigation box was removed (0x493060(0)).
	NavRemoved bool
	// NavApplied is wall +0xE4: the navigation box was requested (0x4A9180).
	NavApplied bool
	// NavPolys are the walk polygons this structure holds blocked [PORT
	// bookkeeping for BlocksMoveAt; the original keeps only the polygon
	// state].
	NavPolys []int32

	// Content / ContentLevel are the BOX content type and level (+0xC2/+0xC4).
	Content, ContentLevel int
	Dropped               bool
	// Opening is BOX +0xC9 == 0: an interact cleared it (0x48A1F0 l.165);
	// init 0x489FB0 writes 1 and 0x48BA70 writes 1 again when the open fade
	// ends. The item loop 0x4AFB20 deletes a box whose 0x48B900 holds:
	// +0xC9 != 0, level 0, levels present and the level clip done.
	Opening bool
	// Removed: the item was deleted (0x49F370).
	Removed bool

	// Clip is the last clip played on the model and ClipStart/ClipMs its
	// start stamp and length.
	Clip      string
	ClipStart uint32
	ClipMs    uint32
}

// New makes a structure in its initial state (init methods 0x48C360,
// 0x43D730, 0x48EB80, 0x449A30, 0x489FB0): full HP, level ModelLevel, gate
// closed with its blockers in place (model creation 0x48C670).
func New(id int, p *Proto, pos [3]float32, yawRad float32, nation int) *Structure {
	s := &Structure{ID: id, Proto: p, Pos: pos, Yaw: yawRad, Scale: 1, Nation: nation, Level: len(p.Levels), GhostLevel: -1, AddLevel: -1}
	switch p.Class {
	case ClassGate, ClassObstacle, ClassHouse, ClassWall:
		s.HP, s.MaxHP = p.HP, p.HP
	}
	if p.Class == ClassGate || p.Class == ClassBox || p.Class == ClassKeg {
		s.NeedKey = p.NeedKey
	}
	if p.Class == ClassGate || p.Class == ClassBox && p.OpenWithInteract {
		s.Trigger = EvInteract
	}
	if p.Class == ClassGate {
		s.Clip = "f_closed"
		s.Blockers = !p.NotBlock // notBlock gates never insert blockers (0x48D4B0) [C i53]
	}
	return s
}

// Model is the model of the current level: level 0 is the base Model, level L
// is ModelName[L-1], falling back to the base when empty (0x4A3F20).
func (s *Structure) Model() string {
	if s.Level >= 1 && s.Level <= len(s.Proto.Levels) {
		if m := s.Proto.Levels[s.Level-1].Model; m != "" {
			return m
		}
	}
	return s.Proto.Model
}

// Destroyed is level 0, a type with levels and HP 0 (the destruction test of
// every class handler).
func (s *Structure) Destroyed() bool {
	return s.Level == 0 && len(s.Proto.Levels) != 0 && s.HP == 0
}

// Finished is the vtbl+0x44 predicate the save code uses to drop dead items:
// destroyed and, by the first kind byte, 0/2 = fade done and clip finished, 1 =
// at once.
func (s *Structure) Finished(clock uint32) bool {
	if !s.Destroyed() {
		return false
	}
	switch s.Proto.kind(1) {
	case 1:
		return true
	case 0, 2:
		return s.Fade.Done(clock) && s.clipDone(clock)
	}
	return false
}

func (s *Structure) clipDone(clock uint32) bool { return clock-s.ClipStart >= s.ClipMs }
