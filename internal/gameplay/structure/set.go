package structure

import (
	"math"
	"sort"

	"joanofarc/internal/world"
)

// Attacker is the source unit of a hit event as the handlers see it.
type Attacker struct {
	ID     int
	Nation int
	// Valid: the unit exists, is shown and no cut scene runs (the box melee
	// test; the reach test checks "shown" itself).
	Valid bool
	// Lahire: the unit type name is "LAHIRE" (0x42D0A0 +4).
	Lahire bool
	// BodyShape is unit type +0x118 (0xB = battering ram).
	BodyShape int
	// MeleePower / RangedPower are 0x5104F0 / 0x510BF0 before the x0.5.
	MeleePower, RangedPower float32
	// Main: the unit is the main character DAT_00A47C36.
	Main bool
	// Reach is ReachItem(attacker, item, mode) (0x49A010); nil = never.
	Reach func(s *Structure, mode int) bool
}

// BodyShapeRam is the battering-ram BodyShape (unit type +0x118).
const BodyShapeRam = 0xB

// Operator is the unit of a GATE_OPEN / interact event (0x428600 inputs).
type Operator struct {
	ID         int
	Shown      bool // +0x2ED
	InCutScene bool // 0x428B70
	Nation     int
	Pos        [3]float32 // same frame as the structure position
}

// Event is one item event record (0x485F20: [0] kind, +0xA sub-kind, +0xE
// source id, +0x13 hit position).
type Event struct {
	Kind, Sub int
	Att       *Attacker
	Op        *Operator // interact events
	// Source is the source item of a 0x4000 event (projectile or keg).
	Source int
	// ProjDamage is float(source item +0x72); ProjGone: the source no longer
	// exists (0x425D50) and the damage is 0.
	ProjDamage int32
	ProjGone   bool
	Pos        [3]float32
}

// Result reports what one event did.
type Result struct {
	Damage    float32
	Stepped   bool
	From, To  int // levels of the step
	Destroyed bool
	// Effects: bit 0 = effect T+0x17A, bit 1 = effect T+0x17E spawned.
	Effects     int
	Sounds      []string
	HUDTarget   bool
	FireStarted bool
	Explode     bool
	Dropped     bool
	Toggled     bool
	// Refused: an interact left the gate closed (unit +0x2E5 = gate id).
	Refused bool
}

// Set holds the live structures of a mission and runs their events.
type Set struct {
	// Clock is the game clock in ms (DAT_00A500BA).
	Clock uint32
	// MissionID is DAT_00A58FA7 (WALL fire damage and tower fire depend on 4).
	MissionID int
	// HeroNation is the main character's nation (BOX hit filter).
	HeroNation int

	items []*Structure // ascending ID
	byID  map[int]*Structure

	// GatewayBlocked is the occupied test of 0x48D4B0(1): an engine, a
	// mounted unit or a BodyShape-2 unit within BlockRangeSq of the gate.
	GatewayBlocked func(s *Structure) bool
	// ClipMs is the length of a clip on the structure's model (nil or 0 =
	// DefaultClipMs).
	ClipMs func(s *Structure, clip string) uint32
	// Sound plays a sound code at a position (0x4950A0).
	Sound func(code string, pos [3]float32)
	// Effect spawns a hit effect at a position (0x41BAF0, life 5000 ms).
	Effect func(e string, pos [3]float32, yawDeg float32)
	// Drop spawns a box's content (once).
	Drop func(s *Structure)
	// UnitBlast posts the unit half of a keg explosion (0x4000 sub 1, radius
	// KegRadius) at pos.
	UnitBlast func(pos [3]float32, radius float32, source int)
	// NavBox is the walk-mesh box writer 0x6AFB10 (world coordinates) and
	// NavPoint the point writer 0x6AF710, both on the stage mesh with the
	// unit bodies as the occupied test; NavBox also returns the polygon ids
	// it changed and NavPoint the polygon id (0 = none or refused). nil: no
	// mesh is attached (blockers.go).
	NavBox   func(b world.NavBox, layer int, blocked, allVerts bool) (bool, []int32)
	NavPoint func(pos [3]float32, layer int, blocked bool) int32
	// Generation counts the save loads (Reshow); the host keys its body
	// placement to it.
	Generation uint32
	// Changed reports a model, clip, collision or blocker change.
	Changed func(s *Structure)
}

// NewSet makes an empty set.
func NewSet() *Set { return &Set{byID: map[int]*Structure{}} }

// Add registers a structure (ascending IDs keep the event order fixed).
func (st *Set) Add(s *Structure) {
	st.byID[s.ID] = s
	st.items = append(st.items, s)
	sort.SliceStable(st.items, func(i, j int) bool { return st.items[i].ID < st.items[j].ID })
	if s.Proto.Class == ClassWall {
		st.fireTest(s, nil) // model creation 0x490110
	}
}

// Get returns the structure with the item recno id, nil when there is none.
func (st *Set) Get(id int) *Structure {
	if st == nil {
		return nil
	}
	return st.byID[id]
}

// All lists the structures in ascending ID order.
func (st *Set) All() []*Structure { return st.items }

// ByName finds a structure by object name, highest ID first (the descending
// walk of 0x49F420).
func (st *Set) ByName(name string) *Structure {
	for i := len(st.items) - 1; i >= 0; i-- {
		if s := st.items[i]; !s.Removed && equalFold(s.Name, name) {
			return s
		}
	}
	return nil
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

func (st *Set) clipLen(s *Structure, clip string) uint32 {
	if st.ClipMs != nil {
		if ms := st.ClipMs(s, clip); ms > 0 {
			return ms
		}
	}
	return DefaultClipMs
}

func (st *Set) play(s *Structure, clip string) {
	s.Clip, s.ClipStart, s.ClipMs = clip, st.Clock, st.clipLen(s, clip)
	st.changed(s)
}

func (st *Set) changed(s *Structure) {
	if st.Changed != nil {
		st.Changed(s)
	}
}

func (st *Set) sound(r *Result, code string, pos [3]float32) {
	if code == "" {
		return
	}
	r.Sounds = append(r.Sounds, code)
	if st.Sound != nil {
		st.Sound(code, pos)
	}
}

// effects spawns the hit effects of mask (bit 0 T+0x17A, bit 1 T+0x17E) at
// the item position plus the slot offsets [S].
func (st *Set) effects(r *Result, s *Structure, mask int, yawAdd float32) {
	for _, e := range [2]struct {
		bit int
		em  string
		off [3]float32
		dir float32
	}{
		{1, s.Proto.Effect1.Name, [3]float32{s.Proto.Effect1.X, s.Proto.Effect1.Y, s.Proto.Effect1.Z}, s.Proto.Effect1.Dir},
		{2, s.Proto.Effect2.Name, [3]float32{s.Proto.Effect2.X, s.Proto.Effect2.Y, s.Proto.Effect2.Z}, s.Proto.Effect2.Dir},
	} {
		if mask&e.bit == 0 || e.em == "" || equalFold(e.em, "none") {
			continue
		}
		r.Effects |= e.bit
		if st.Effect != nil {
			p := s.Pos
			st.Effect(e.em, [3]float32{p[0] + e.off[0], p[1] + e.off[1], p[2] + e.off[2]}, e.dir+yawAdd)
		}
	}
}

// Post runs one event on a structure and then every keg explosion it set off,
// in the same pass (a worklist in posting order; structures in each radius
// ascending ID).
func (st *Set) Post(s *Structure, ev Event) Result {
	if s == nil || s.Removed {
		return Result{}
	}
	r := st.handle(s, ev)
	if r.Explode {
		st.blastFrom(s)
	}
	return r
}

// Area posts an area event (0x4EEF00) to every structure within radius of pos,
// e.g. a siege projectile impact; kegs it sets off chain in the same pass.
func (st *Set) Area(pos [3]float32, radius float32, ev Event) {
	queue := []blast{{pos: pos, radius: radius, ev: ev}}
	st.runBlasts(queue)
}

type blast struct {
	pos    [3]float32
	radius float32
	ev     Event
	keg    bool // a keg explosion: the unit half is posted too
}

// blastFrom posts the two KegRadius events of an exploding keg: 0x4000 sub 2
// to the structures (d = float(keg +0x72)) and sub 1 to the units.
func (st *Set) blastFrom(k *Structure) {
	st.runBlasts([]blast{st.kegBlast(k)})
}

func (st *Set) kegBlast(k *Structure) blast {
	return blast{pos: k.Pos, radius: KegRadius, keg: true, ev: Event{Kind: EvSiege, Sub: 2, Source: k.ID, ProjDamage: k.Proto.Damage, Pos: k.Pos}}
}

func (st *Set) runBlasts(queue []blast) {
	for len(queue) > 0 {
		b := queue[0]
		queue = queue[1:]
		if b.keg && st.UnitBlast != nil {
			st.UnitBlast(b.pos, b.radius, b.ev.Source)
		}
		// 0x4EF090 l.97-112 (dis 0x4EF48E-0x4EF4C4): each item is tested
		// with 0x41C5E0(event x, y, z, r = __ftol(event radius +0x1F)), the
		// planar footprint W/2 x L/2 (type +0x24/+0x26, integer halves) in
		// the item's frame grown by r; z is never read [C: i52].
		r := int(b.radius)
		for _, s := range st.items {
			if s.Removed || !s.InFootprint(b.pos, r) {
				continue
			}
			if res := st.handle(s, b.ev); res.Explode {
				queue = append(queue, st.kegBlast(s))
			}
		}
	}
}

// InFootprint is 0x41C5E0 on the structure: world point p lies in its
// footprint rectangle grown by r (planar, rotated by the item yaw).
func (s *Structure) InFootprint(p [3]float32, r int) bool { return footprint(s, s.Pos, p, r) }

// applyHP is the damage writer of every class: HP = ftol(max(float(HP) - d,
// 0)) with d a float32 and the subtraction in x87 precision (0x48C8C0,
// 0x48C990, 0x48CA30, 0x451F20, 0x492B10, 0x492BB0).
func applyHP(hp int32, d float32) int32 {
	v := float64(hp) - float64(d)
	if v < 0 {
		return 0
	}
	return int32(math.Trunc(v))
}

// meleeD is 0x5104F0(att) * 0.5 (x3.0 for LAHIRE on a gate).
func meleeD(a *Attacker, lahireX3 bool) float32 {
	d := a.MeleePower * 0.5
	if lahireX3 && a.Lahire {
		d *= 3.0
	}
	return d
}

func rangedD(a *Attacker) float32 {
	if a == nil {
		return 0
	}
	return a.RangedPower * 0.5
}

func projD(ev Event) float32 {
	if ev.ProjGone {
		return 0
	}
	return float32(ev.ProjDamage)
}

func reach(a *Attacker, s *Structure, mode int) bool {
	return a != nil && a.Reach != nil && a.Reach(s, mode)
}

func (st *Set) handle(s *Structure, ev Event) Result {
	var r Result
	switch s.Proto.Class {
	case ClassGate:
		st.gateEvent(s, ev, &r)
	case ClassObstacle:
		st.obstacleEvent(s, ev, &r)
	case ClassHouse:
		st.houseEvent(s, ev, &r)
	case ClassWall:
		st.wallEvent(s, ev, &r)
		st.fireTest(s, &r) // after every event, rejected ones included
	case ClassBox:
		st.boxEvent(s, ev, &r)
	case ClassKeg:
		st.kegEvent(s, ev, &r)
	case ClassSwitch:
		st.switchEvent(s, ev, &r)
	}
	return r
}

// ---- SWITCH (0x479270) ------------------------------------------------------

// switchEvent is the one real method of item class 13. On any event the
// pending TriggerItemName is resolved (0x49F420: the highest live item whose
// name matches, 0 when none) and cleared. An interact event (0x200) from a
// unit (record +0x0A == 1) that may operate the switch (0x428600) is then
// forwarded when the switch has a trigger type (+0x7E != 0) and the target is
// live: 0x4EEF00(type = +0x7E, items, target, source kind 2 = the switch
// itself, at the switch position, radius 1.0). The target's own handler sees
// an item source, so a gate ignores a forwarded 0x200 (0x48CAF0 wants a unit)
// and takes a forwarded 0x20.
func (st *Set) switchEvent(s *Structure, ev Event, r *Result) {
	if s.TargetName != "" {
		s.Target = 0
		if t := st.ByName(s.TargetName); t != nil {
			s.Target = t.ID
		}
		s.TargetName = ""
	}
	if ev.Kind != EvInteract || s.Trigger == 0 {
		return
	}
	t := st.Get(s.Target)
	if t == nil || t.Removed || ev.Sub != 1 || ev.Op == nil || !CanOperate(s, *ev.Op) {
		return
	}
	// Post, not handle: a keg the forwarded event sets off explodes from its
	// own position.
	r.Toggled = st.Post(t, Event{Kind: int(s.Trigger), Sub: 2, Source: s.ID, ProjDamage: s.Proto.Damage, Pos: s.Pos}).Toggled
}

// setLevel is vtbl+0x18 (0x4F1760): the model of the new level replaces the
// old one; collision stays as it was.
func (st *Set) setLevel(s *Structure, level int, r *Result) {
	if level == s.Level {
		return
	}
	r.Stepped, r.From, r.To = true, s.Level, level
	s.Level = level
	st.changed(s)
}

// stepLevel is the one-step level transition shared by GATE (0x48E430),
// OBSTACLE and HOUSE (inlined): when HP <= LevelMargin[L-1] the kind byte
// selects 0 SetLevel+clip, 1 SetLevel, 2 SetLevel+clip, with a fade of rate
// on the kinds in fadeKinds. Any other kind returns false (the handler stops).
func (st *Set) stepLevel(s *Structure, r *Result, rate float32, fade0 bool) bool {
	L := s.Level
	if s.HP > s.Proto.margin(L) {
		return true
	}
	k := s.Proto.kind(L)
	anim := s.Proto.Levels[L-1].Anim
	switch k {
	case 0, 2:
		st.setLevel(s, L-1, r)
		if anim != "" {
			st.play(s, anim)
		}
		if k == 2 || fade0 {
			s.Fade = Fade{Active: true, Start: st.Clock, Rate: rate}
		}
	case 1:
		st.setLevel(s, L-1, r)
	default:
		return false
	}
	return true
}

// ---- GATE (0x48CAF0) --------------------------------------------------------

func (st *Set) gateEvent(s *Structure, ev Event, r *Result) {
	p := s.Proto
	switch ev.Kind {
	case EvInteract:
		// 0x48CAF0 l.30: a gate whose +0x7E is 0 ignores the event (the
		// constructor sets 0x200, a .stg TriggerType key replaces it).
		if s.Trigger == 0 || ev.Sub != 1 || ev.Op == nil || !CanOperate(s, *ev.Op) {
			return
		}
		if s.NeedKey == 0 {
			st.toggle(s, r)
		}
		if s.State == GateClosed {
			r.Refused = true
		}
	case EvGateOrder:
		st.toggle(s, r)
	case EvMelee, EvArrow, EvFire, EvSiege:
		s.Attacked = true
		wantSub := 1
		if ev.Kind == EvSiege {
			wantSub = 2
		}
		if s.Invulnerable || ev.Sub != wantSub || s.State != GateClosed {
			return
		}
		a := ev.Att
		var d float32
		switch ev.Kind {
		case EvMelee:
			if !reach(a, s, 1) || !a.Lahire && a.BodyShape != BodyShapeRam {
				return
			}
			d = meleeD(a, true)
		case EvArrow, EvFire:
			d = rangedD(a)
		case EvSiege:
			d = projD(ev)
		}
		s.HP = applyHP(s.HP, d)
		r.Damage = d
		if s.Level == 0 || d == 0 {
			return
		}
		if !st.stepLevel(s, r, RateGate, false) {
			return
		}
		if s.Destroyed() {
			r.Destroyed = true
			st.sound(r, p.Sound3, s.Pos)
			st.gateBlock(s, false)
		}
		if ev.Kind != EvSiege && a != nil && a.Main {
			r.HUDTarget = true
		}
		if ev.Kind == EvMelee && a.Lahire {
			st.sound(r, p.Sound2, s.Pos)
			st.effects(r, s, 2, 0) // [C: 0x48CAF0 l.102-129, 0x41A740] rotated by the attacker heading in the original
		}
	}
}

// toggle is events 0x20 / 0x200 on a gate (0x48D2B0): closed -> opening,
// open -> closing (or close pending while the gateway is occupied); other
// states ignore it.
func (st *Set) toggle(s *Structure, r *Result) {
	switch s.State {
	case GateClosed:
		st.play(s, "f_open")
		st.sound(r, s.Proto.Sound, s.Pos)
		s.State = GateOpening
		r.Toggled = true
	case GateOpen:
		r.Toggled = true
		st.tryClose(s, r)
	}
}

// tryClose is 0x48D4B0(1) then the close clip: blocked -> state 4.
func (st *Set) tryClose(s *Structure, r *Result) {
	if !s.Proto.NotBlock && st.GatewayBlocked != nil && st.GatewayBlocked(s) {
		s.State = GateClosePending
		return
	}
	if !st.gateBlock(s, true) && !s.Proto.NotBlock {
		s.State = GateClosePending // 0x48D4B0(1) == 0: the tick 0x48C4D0 retries
		return
	}
	st.play(s, "f_close")
	st.sound(r, s.Proto.Sound, s.Pos)
	s.State = GateClosing
}

// ---- OBSTACLE (0x493680) ----------------------------------------------------

func (st *Set) obstacleEvent(s *Structure, ev Event, r *Result) {
	a := ev.Att
	var d float32
	switch ev.Kind {
	case EvMelee:
		if ev.Sub != 1 || !reach(a, s, 0) || !a.Lahire {
			return
		}
		d = meleeD(a, false)
	case EvArrow, EvFire:
		if ev.Sub != 1 {
			return
		}
		d = rangedD(a)
	case EvSiege:
		if ev.Sub != 2 {
			return
		}
		d = projD(ev)
	default:
		return
	}
	s.HP = applyHP(s.HP, d)
	r.Damage = d
	if s.Level == 0 || d == 0 {
		return
	}
	if ev.Kind == EvMelee {
		st.effects(r, s, 3, 0)
	}
	if !st.stepLevel(s, r, RateObstacle, true) {
		return
	}
	if s.Destroyed() {
		r.Destroyed = true
		st.obstacleBlock(s, false) // 0x493060(0)
	}
	if ev.Kind != EvSiege && a != nil && a.Main {
		r.HUDTarget = true
	}
}

// ---- HOUSE (0x48EF50) -------------------------------------------------------

func (st *Set) houseEvent(s *Structure, ev Event, r *Result) {
	if ev.Kind != EvSiege || ev.Sub != 2 {
		return
	}
	d := projD(ev)
	s.HP = applyHP(s.HP, d)
	r.Damage = d
	if s.Level == 0 || d == 0 {
		return
	}
	if !st.stepLevel(s, r, RateObstacle, true) {
		return
	}
	if r.Stepped {
		st.effects(r, s, 3, 0)
	}
	if s.Destroyed() {
		r.Destroyed = true // 0x48F360(0) is an empty stub
	}
}

// ---- WALL (0x54FFD0) --------------------------------------------------------

func (st *Set) wallEvent(s *Structure, ev Event, r *Result) {
	if s.Invulnerable {
		return
	}
	a := ev.Att
	var d float32
	switch ev.Kind {
	case EvMelee:
		if ev.Sub != 1 || a == nil || !reach(a, s, 0) || a.BodyShape != BodyShapeRam {
			return // LAHIRE cannot break walls
		}
		d = meleeD(a, false)
	case EvFire, EvArrow:
		if ev.Kind == EvFire && st.MissionID != 4 {
			return
		}
		if ev.Sub != 1 {
			return
		}
		d = rangedD(a)
		if a != nil && a.Main {
			r.HUDTarget = true
		}
	case EvSiege:
		if ev.Sub != 2 {
			return
		}
		d = projD(ev)
	default:
		return
	}
	s.HP = applyHP(s.HP, d)
	r.Damage = d
	if s.Level != 0 && d != 0 && s.HP <= s.Proto.margin(s.Level) {
		L := s.Level
		lv := s.Proto.Levels[L-1]
		switch lv.Kind {
		case 0, 2:
			st.setLevel(s, L-1, r)
			if lv.Anim != "" {
				st.play(s, lv.Anim)
			}
		case 1:
			s.Ghost, s.GhostLevel = Fade{Active: true, Start: st.Clock, Rate: RateGate}, L
			st.setLevel(s, L-1, r)
		case 3:
			s.AddLevel, s.AddStart, s.AddFade = L-1, st.Clock, Fade{}
			st.setLevel(s, L-1, r)
		case 4:
			st.setLevel(s, L-1, r)
		}
	}
	if s.Destroyed() && r.Stepped {
		r.Destroyed = true
		st.effects(r, s, 3, 0)
		st.sound(r, s.Proto.Sound3, s.Pos)
	}
}

// fireTest is the tower fire of 0x490110: a TOWER below 50 % HP (integer
// percent, HP not 0) outside mission 4 gets the fire emitters once; nothing
// removes them.
func (st *Set) fireTest(s *Structure, r *Result) {
	if s.Fire || st.MissionID == 4 || s.HP == 0 || s.MaxHP == 0 || s.Proto.Struction != StructTower {
		return
	}
	if s.HP*100/s.MaxHP < 50 {
		s.Fire = true
		if r != nil {
			r.FireStarted = true
		}
		st.changed(s)
	}
}

// ---- BOX (0x48A1F0) ---------------------------------------------------------

func (st *Set) boxEvent(s *Structure, ev Event, r *Result) {
	a := ev.Att
	hero := a != nil && a.Nation == st.HeroNation
	ok := false
	switch ev.Kind {
	case EvMelee:
		ok = !s.Proto.OpenWithInteract && ev.Sub == 1 && reach(a, s, 0) && a.Valid && hero
	case EvInteract:
		// 0x48A1F0 l.210-218 -> 0x48BA00: type +0x25E (OpenWithInteract),
		// level +0x52 >= 1 (tested below) and box byte +0xC8 == 0. +0xC8 is
		// the .pro NeedKey (T+0x66), copied by the box init 0x489FB0 and
		// written nowhere else (the script setter 0x6525F0 writes gate
		// +0xCE only): a NeedKey box never opens by interaction.
		ok = s.Proto.OpenWithInteract && ev.Sub == 1 && s.NeedKey == 0
	case EvArrow, EvFire:
		ok = !s.Proto.OpenWithInteract && ev.Sub == 1 && hero
	case EvSiege:
		ok = ev.Sub == 2
	}
	if !ok || s.Level == 0 {
		return
	}
	if s.Proto.OpenWithInteract {
		s.Opening = true // 0x48A1F0 l.216: +0xC9 = 0
	}
	L := s.Level
	lv := s.Proto.Levels[L-1]
	switch lv.Kind {
	case 0, 2:
		st.setLevel(s, L-1, r)
		if lv.Anim != "" {
			st.play(s, lv.Anim)
		}
	case 1:
		st.setLevel(s, L-1, r)
	default:
		return
	}
	if s.Proto.OpenWithInteract {
		// 0x48A1F0 l.241-249: the interact path plays the sound on every
		// level; content and removal wait for the per-frame 0x48BA70.
		st.sound(r, s.Proto.Sound, s.Pos)
		st.changed(s)
		return
	}
	if s.Level == 0 {
		st.openBox(s, r)
	}
}

// openBox is the level-0 tail of a box broken by an attack (0x48A1F0
// l.99-147): content spawned once, collision off and sound T+0x231. Such a
// box never fades: the item loop deletes it once its level clip is done
// (0x48B900 with +0xC9 still 1 from init 0x489FB0) [C: i53, 0x4AFB20].
func (st *Set) openBox(s *Structure, r *Result) {
	st.dropContent(s, r)
	s.CollisionOff = true
	st.sound(r, s.Proto.Sound, s.Pos)
	st.changed(s)
}

func (st *Set) dropContent(s *Structure, r *Result) {
	if s.Content != 0 && !s.Dropped {
		s.Dropped = true
		if r != nil {
			r.Dropped = true
		}
		if st.Drop != nil {
			st.Drop(s)
		}
	}
}

// boxTick is the item-loop pass of a box [C: 0x4AFB20 -> 0x48B900, else
// 0x48BA70; i53]:
//   - delete when +0xC9 != 0, level 0, the type has levels and the level
//     clip is done (level-1 kind 1: at once);
//   - else, for OpenWithInteract boxes at level 0 whose clip is done: the
//     first pass spawns the content and starts the RateBox fade (-0.5,
//     2000 ms); once now - stamp > 2000 the box is marked +0xC9 = 1.
//
// [PORT] the original deletes on the item-loop pass after the one that set
// +0xC9; the port deletes in the same pass (a threshold on the clock, so
// the outcome does not depend on the frame length).
func (st *Set) boxTick(s *Structure) {
	if s.Level != 0 || len(s.Proto.Levels) == 0 {
		return
	}
	done := s.clipDone(st.Clock) || s.Proto.Levels[0].Kind == 1
	if !s.Opening {
		if done {
			s.Removed = true
			st.changed(s)
		}
		return
	}
	if !s.clipDone(st.Clock) {
		return
	}
	if !s.Fade.Active {
		st.dropContent(s, nil)
		s.Fade = Fade{Active: true, Start: st.Clock, Rate: RateBox}
		st.changed(s)
		return
	}
	if s.Fade.Done(st.Clock) {
		s.Opening = false
		if done {
			s.Removed = true
		}
		st.changed(s)
	}
}

// ---- KEG (0x48FA50) ---------------------------------------------------------

func (st *Set) kegEvent(s *Structure, ev Event, r *Result) {
	if !(ev.Kind == EvFire && ev.Sub == 1 || ev.Kind == EvSiege && ev.Sub == 2) || s.Level == 0 {
		return
	}
	L := s.Level
	lv := s.Proto.Levels[L-1]
	switch lv.Kind {
	case 0, 2:
		st.setLevel(s, L-1, r)
		if lv.Anim != "" {
			st.play(s, lv.Anim)
		}
	case 1:
		st.setLevel(s, L-1, r)
	default:
		return
	}
	if lv.Kind == 0 || lv.Kind == 1 {
		r.Explode = true
		st.effects(r, s, 3, 0)
	}
}

// ---- per frame --------------------------------------------------------------

// Tick advances the clock to clock and runs the per-frame methods: the gate
// state machine (0x48C4D0), the wall ghost and add-model fades (0x4A9180) and
// the box removal (0x48BA70). Every rule is a predicate on clock - stamp, so
// the outcome does not depend on the frame length beyond the frame in which a
// threshold is crossed.
func (st *Set) Tick(clock uint32) {
	st.Clock = clock
	for _, s := range st.items {
		if s.Removed {
			continue
		}
		switch s.Proto.Class {
		case ClassGate:
			st.gateTick(s)
		case ClassWall:
			if s.GhostLevel >= 0 && s.Ghost.Done(clock) {
				s.Ghost, s.GhostLevel = Fade{}, -1
				st.changed(s)
			}
			if s.AddLevel >= 0 {
				if !s.AddFade.Active && clock-s.AddStart >= st.clipLen(s, "default") {
					s.AddFade = Fade{Active: true, Start: clock, Rate: RateGate} // clip "f_idle" then fade
				} else if s.AddFade.Done(clock) {
					s.AddLevel, s.AddFade = -1, Fade{}
					st.wallBlock(s, false) // 0x4A9180: 0x478B40(0), +0xE4 = 0
					s.NavApplied = false
					st.changed(s)
				}
			}
			st.wallNavTick(s)
		case ClassBox:
			st.boxTick(s)
		}
	}
}

func (st *Set) gateTick(s *Structure) {
	var r Result
	switch s.State {
	case GateOpening:
		if s.clipDone(st.Clock) {
			st.gateBlock(s, false) // 0x48C4D0 state 3: 0x48D4B0(0), result unused
			s.State = GateOpen
		}
	case GateClosing:
		if s.clipDone(st.Clock) {
			s.State = GateClosed
		}
	case GateClosePending:
		st.tryClose(s, &r)
	}
}

// Order posts GATE_OPEN (event 0x20) to a gate.
func (st *Set) Order(s *Structure) Result { return st.Post(s, Event{Kind: EvGateOrder}) }

// PostLoad applies the class fix-up the section 10 reader runs right after an
// item's tail (vtbl+0x78). Gate 0x481540: closing loads closed and opening
// loads open (state 4, close pending, is kept) and the blocker cache
// (+0xD3 / +0xD7) is cleared. Wall 0x481B40: the ghost (+0xD2) and add-model
// (+0xDA) pointers are dropped. Other classes have no state fix-up here.
//
// Call site [C i65 5]: the gate reader 0x4814D0 (vtable 0x9D388C +0x74) calls
// the fix-up on the same object right after the 0x19-byte tail at +0xC2,
// inside the section 10 reader 0x4820D0, so per item before sections 11+
// and the first tick; the port calls it from the section 10 restore
// (engine/snapshot_entities.go). The gate clip and blocker refresh here are
// the show / tick path's work [H i65 5].
func PostLoad(s *Structure) {
	switch s.Proto.Class {
	case ClassGate:
		switch s.State {
		case GateClosing:
			s.State = GateClosed
		case GateOpening:
			s.State = GateOpen
		}
		switch s.State {
		case GateOpen:
			s.Clip, s.Blockers = "f_opened", false
		case GateClosed:
			s.Clip, s.Blockers = "f_closed", !s.Proto.NotBlock
		}
	case ClassWall:
		s.Ghost, s.GhostLevel, s.AddLevel, s.AddFade = Fade{}, -1, -1, Fade{}
	}
}
