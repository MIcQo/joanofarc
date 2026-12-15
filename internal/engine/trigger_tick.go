package engine

import (
	"path"
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// The persistent trigger records of the stage files and their tick
// (docs/ghidra/i33 section 2). A stage CreateTrigger block of type
// TRIGGER_PLAY_ANIMATION (0x450EA0 l.94-108) looks its target_item up by
// name (0x49F420: the highest item recno whose name matches, stricmp) and,
// when that item exists, posts one record through 0x4EEF00: type 0x100,
// target kind 2 (items), the item as target, the point (x and y with the
// stage origin added, all three read with atoi) and the radius; start clock
// +0x26 = 1 and expiry +0x2A = 0, so the record is always due and never
// expires (0x43A530).
//
// The tick 0x4EF090 calls the target item's handler for such a record on
// every frame. The handler of a "Miscellaneous Object" is 0x433670: when the
// item's model has an animation library and its type an animation name
// (type +0x87), and the model's clip is either looping (model +0x50 != 0) or
// has run out (0x41D280 == 0), it looks for a unit within the radius of the
// trigger point (3D) whose action is not one of the standing actions of
// 0x508AB0, and on the first one starts the clip (0x5ABE30(library, name,
// clock, 0, 0, 0): stamp +0x4C = clock, loop +0x50 = 0) and plays the sound
// "<type>_<anim>" at the item (0x49B4D0: the last path part of the .pro Code,
// '_', the animation name; nothing when the sound table has no such code).
//
// The model starts in the looping state: the item model builder 0x42F210
// (and the level swap 0x4F1760) plays "default" with the loop flag 1 on every
// model that has an animation library (0x5ABE30(library, "default", clock, 1,
// 0, 0)), so the first unit in range starts the clip whatever the clock.
//
// The candidate units are those of the scene cells that contain the item's
// position (0x5EF610 -> 0x5EB370, scene_cells.go).
//
// Known gap: the clip is state only. The start stamp and the sound are kept,
// but the tent model is not animated on screen: the stage renderer draws the
// .stg models without item animation, as for the structures
// (destructible.go). Drawing the clip is render work that is not done.

// animTrigger is one TRIGGER_PLAY_ANIMATION record with its target item.
type animTrigger struct {
	pos    [3]float32 // record +0x13, world frame
	radius float32    // record +0x1F
	item   *trigItem
}

// trigItem is the animated item a PLAY_ANIMATION record drives.
type trigItem struct {
	name    string
	pos     [3]float32 // item +0x56, world frame
	anim    string     // type +0x87
	sound   string     // 0x49B4D0 code
	clipMs  uint32     // length of the clip in the model's library
	hasClip bool       // the model has a library and it holds the clip
	stamp   uint32     // model +0x4C: clock of the last start
	loop    bool       // model +0x50: 1 from the builder's "default", 0 after a start
	starts  int        // number of starts (tests, replays)
	cells   []int      // indices of the scene cells whose bounds hold pos
}

// remaining is 0x41D280 for a clip started without the loop flag: the ms the
// clip still has to run, 0 once it is over.
func (it *trigItem) remaining(clock uint32) uint32 {
	if el := clock - it.stamp; el < it.clipMs {
		return it.clipMs - el
	}
	return 0
}

// standingAction is 0x508AB0: IDLE 1, IDLE2 2, IDLE3 3, IDLE_BAT 4, IDLEUP 5,
// IDLEDN 6, JATTBI 8, H_IDLE 0x43, C_IDLE_A 0x59 and C_IDLE_B 0x5A.
func standingAction(a int) bool {
	switch a {
	case 1, 2, 3, 4, 5, 6, 8, 0x43, 0x59, 0x5A:
		return true
	}
	return false
}

// buildAnimTriggers reads the PLAY_ANIMATION triggers of every stage of the
// mission world in creation order: the objects of a stage exist when its
// trigger blocks are read, those of later stages do not.
func buildAnimTriggers(vf *vfs.FS, w *world.World) []*animTrigger {
	if vf == nil || w == nil {
		return nil
	}
	types, err := loadObjectTypes(vf)
	if err != nil {
		return nil
	}
	std, err := resources.LoadSTDSet(vf)
	if err != nil {
		return nil
	}
	cls := map[string]int{}
	for i, r := range std.ItemClas {
		cls[strings.ToUpper(r.Code)] = i + 1
	}
	clipMs := structClipFind(vf)
	items := map[string]*trigItem{} // by lower-case name: the last created wins
	var out []*animTrigger
	for _, st := range w.Stages {
		rel := path.Join("map", w.MapDir, st.Node.Name+".stg")
		objs, err := resources.LoadStageObjects(vf, rel)
		if err != nil {
			continue
		}
		ox, oy := float32(int32(st.Origin[0])), float32(int32(st.Origin[1]))
		for _, o := range objs {
			ty, ok := types.Lookup(o.Path, o.ObjectFile)
			if !ok {
				continue
			}
			class := cls[strings.ToUpper(ty.ItemClass)]
			if !gameplayCategory(class) {
				continue
			}
			it := &trigItem{name: o.ObjectName, pos: [3]float32{o.X + ox, o.Y + oy, o.Z}, anim: ty.MiscAnim, loop: true}
			if it.anim != "" {
				s := structure.New(0, structure.NewProto(ty, class), it.pos, 0, 0)
				it.clipMs, it.hasClip = clipMs(s, it.anim)
				code := ty.ModelCode
				if i := strings.LastIndexByte(code, '\\'); i >= 0 {
					code = code[i+1:]
				}
				it.sound = code + "_" + it.anim
			}
			items[strings.ToLower(o.ObjectName)] = it
		}
		trigs, err := resources.LoadStageTriggers(vf, rel)
		if err != nil {
			continue
		}
		for _, t := range trigs {
			if resources.StageTriggerBit(t.Type) != resources.TriggerPlayAnimation {
				continue
			}
			it := items[strings.ToLower(strings.TrimSpace(t.Target))]
			if it == nil {
				continue
			}
			// 0x450EA0 reads the four numbers with atoi.
			out = append(out, &animTrigger{
				pos:    [3]float32{float32(int32(t.Pos[0])) + ox, float32(int32(t.Pos[1])) + oy, float32(int32(t.Pos[2]))},
				radius: float32(int32(t.Radius)), item: it,
			})
		}
	}
	return out
}

// unitActionID is the unit's action +0x215 for the trigger handlers (the
// standing test 0x508AB0 reads that word): the combat sim's action while it
// owns one, else the AI order runner's, else, while the unit follows a path
// on foot, the walker's gait action (missionActor.walkAct, 0x52DAA0), else
// the action row of the clip the unit plays. ok is false when the port
// cannot tell (no clip or no row); such a unit is treated as standing, as
// the unit init 0x4F8550 l.52 leaves +0x215 = 1.
func (cb *combatSim) unitActionID(u *cunit) (int, bool) {
	if u.action != 0 {
		return u.action, true
	}
	if !u.hero && cb.ps != nil && cb.ps.ai != nil {
		if en := cb.ps.ai.ents[u.rec]; en != nil && en.action != 0 {
			return en.action, true
		}
	}
	if u.hero && cb.ps != nil && cb.ps.current != nil {
		return animation.ActionID(cb.ps.current.Row.Movement)
	}
	if a := u.act; a != nil && a.mover != nil && a.walkAct != 0 {
		return a.walkAct, true
	}
	var set *animation.ActionSet
	anim := u.anim
	switch {
	case u.char != nil:
		set = u.char.Actions
	case u.act != nil && u.act.char != nil:
		set, anim = u.act.char.Actions, u.act.anim
	}
	if set == nil || anim == nil {
		return 0, false
	}
	lib, clip, ok := anim.Clip()
	if !ok {
		return 0, false
	}
	for _, a := range set.Actions {
		if a.HasClip && a.Library == lib && a.Clip == clip {
			return animation.ActionID(a.Row.Movement)
		}
	}
	return 0, false
}

// tickTriggers is the PLAY_ANIMATION part of the trigger tick 0x4EF090: each
// record calls its target item's handler (0x433670). A clip of length 0 is
// not special there: 0x41D280 returns 0 as soon as the duration is not above
// the elapsed time, so such a clip counts as run out on every frame and is
// started again (with its sound) on each frame a moving unit is in range.
// An item without a library is skipped by the handler (model +0x86 -> +4 ==
// 0). An item whose library lacks the clip is skipped here too: the original
// then plays clip id 0 (0x5B4A60 finds nothing), whose record 0x5B5DD0 reads
// one slot before the clip table, which is not defined data.
func (cb *combatSim) tickTriggers() {
	// The sector links follow every position commit (0x4FEE60 -> 0x54A2C0),
	// with or without trigger records: the drawn units' point lights read
	// them too (unitSector).
	cb.linkSceneCells()
	// Script orders bypass manual interaction permissions. Keep the post
	// index stable for save ordering, but consume each due event only once.
	if cb.structs != nil && cb.ps != nil && cb.ps.mp != nil && cb.ps.mp.script != nil {
		m := cb.ps.mp.script
		posts := m.State().Triggers
		for i := range posts {
			ev := &posts[i]
			if ev.Kind != "GATE_TRIGGER" || ev.Clock > m.Clock() || len(ev.Args) == 0 {
				continue
			}
			if gate := cb.structs.Get(ev.Args[0]); gate != nil && gate.Proto.Class == structure.ClassGate {
				cb.structs.Order(gate)
			}
			ev.Kind = ""
		}
	}
	if len(cb.animTrigs) == 0 {
		return
	}
	for _, t := range cb.animTrigs {
		it := t.item
		if it.anim == "" || !it.hasClip || !it.loop && it.remaining(cb.clock) != 0 {
			continue
		}
		if it.cells == nil {
			it.cells = cb.scene.cellsAt(it.pos)
		}
		if len(it.cells) == 0 {
			continue
		}
		p := cb.structLocal(t.pos)
		r2 := t.radius * t.radius
		for _, rec := range cb.order {
			u := cb.units[rec]
			if u == nil || !intsHave(it.cells, cb.unitCell[rec]-1) {
				continue
			}
			q := cb.pos(u)
			dx, dy, dz := p[0]-q[0], p[1]-q[1], p[2]-q[2]
			if dx*dx+dy*dy+dz*dz > r2 {
				continue
			}
			if a, ok := cb.unitActionID(u); !ok || standingAction(a) {
				continue
			}
			it.stamp, it.loop = cb.clock, false
			it.starts++
			if cb.ps != nil {
				cb.ps.audio.playCodeAt(it.sound, cb.structLocal(it.pos))
			}
			break
		}
	}
}
