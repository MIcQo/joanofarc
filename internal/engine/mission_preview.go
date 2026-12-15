package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/physics"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// maxMissionActors bounds how many placed units the preview animates.
const maxMissionActors = 400

// missionActor is one populated unit drawn with its idle animation.
type missionActor struct {
	recno   int32
	unit    resources.UnitDef
	nation  int16
	char    *animation.Character
	mesh    *rendering.SkinnedMesh
	anim    *animation.Animator
	model   mgl32.Mat4
	palette [][16]float32

	// Stage-local position and heading; mover is set while an RTS order runs.
	pos         [3]float32
	heading     float32
	mover       *physics.Mover
	idle, run   *animation.Action
	pathClip    *animation.Action // requested gait, restored after a hit or fall
	resumePath  bool
	blockedIdle bool // switched to IDLE while stationary on a blocked/waiting mover
	// walkAct mirrors the unit action +0x215 that the path walker 0x52DAA0
	// writes while the unit follows a path on foot: 0x0B run when (float)
	// WK_DIST < path length +0x40E, else 0x0A walk, through 0x501190(act, 0,
	// 1) [C dis 0x52EAA9-0x52EAE4, 0x52EB88-0x52EBC2]. 0 = not set (a rider,
	// whose gait goes through 0x466D50, or no gait data); read only while
	// mover != nil (unitActionID, trigger_tick.go).
	walkAct int

	// weapons are the rigid item meshes (item.res ModelName .SMO) attached to
	// bones of the rig, drawn with the bone pose.
	weapons []unitWeapon
	// trails are the weapon slash trails, one per weapons entry (nil when
	// the type has fewer than two blur points); shadow the model's #S / #V
	// meshes and caster this frame's shadow caster (render_actor_fx.go).
	trails []*rendering.SlashTrail
	shadow *shadowAssets
	caster rendering.ShadowCaster
	// hand is the shot arrow in the hand (slot A during a shot, 0x7C7AB0;
	// hero_shot_swap.go), nil when none.
	hand *unitWeapon
	// drawn: the last render cull kept the actor (its draw 0x5AD060 steps
	// the looping-clip emitters, particles.go).
	drawn bool
	// cartDriven / cartFreed: a CART had a driver (+0x1F9) and lost it, so
	// its body is type 6 from then on (0x51A8A0, body_radius.go).
	cartDriven, cartFreed bool
	// mats is the per-frame material colour scratch (MaterialColours).
	mats []animation.MaterialColour
	// fxBones is the actordef bone table of the AM2 clip effects
	// (animation.EffectBoneMap, built once: fxBonesSet).
	fxBones    []int
	fxBonesSet bool

	// Body polygon of the physics body: +0x20E (bodyPoly, nil = off-mesh),
	// the mesh it belongs to (+0x212, bodyNav) and the floor +0x218
	// (bodyFloor) [C i68 Q3]; bodyAt is the position of the last frame-end
	// relocation. missionPreview.bodyPolygon reads it, relocateBody keeps it
	// current.
	bodyPoly   *world.NavPoly
	bodyNav    *world.NavMesh
	bodyFloor  float32
	bodyAt     [3]float32
	bodySeeded bool
}

// bodyPolygon returns the stored body polygon of a (+0x20E, nil = off-mesh).
// An unseeded body (or one whose mesh is no longer the stage's: a stage
// switch, the unload clear 0x6AD450) is placed first like 0x6B0450: the
// global search 0x6AAE70 (NavMesh.GlobalPolygon) with r = 0, no same-record
// drop and no 30.0 test [C i69 Q1]. Otherwise the polygon is the one of the
// last frame-end relocation: an AI body on foot (type 1) is not relocated
// while it moves, only by 0x6ADFD0 at the end of the physics frame [C i69
// Q1], so mid-frame readers see the stored polygon like the original's
// readers of +0x20E.
//
// The mesh is the one under the body (navAt): a body that crossed into
// another loaded node is placed again on that node's mesh.
func (mp *missionPreview) bodyPolygon(a *missionActor) *world.NavPoly {
	nav, st := mp.navAt(a.pos)
	if nav == nil {
		return nil
	}
	if !a.bodySeeded || a.bodyNav != nav {
		a.bodyPoly, a.bodyFloor = nil, 0
		lx, ly := st.ToLocal(a.pos[0], a.pos[1])
		if p := nav.GlobalPolygon(lx, ly, a.pos[2]); p != nil {
			a.bodyPoly, a.bodyFloor = p, nav.PolyHeight(p, lx, ly)
		}
		a.bodySeeded, a.bodyNav, a.bodyAt = true, nav, a.pos
	}
	return a.bodyPoly
}

// navAt is the walk mesh under the play-frame point p with its node: the
// global polygon search 0x6AAE70 spans the mesh records of the loaded world
// nodes, and an unloaded node's record is removed (0x42AC40 -> 0x449780 ->
// 0x6AD450), so the mesh is the one of the node whose box holds p (first in
// node order) while that node is loaded (+0x43 != 0). The node comes as a
// stage whose origin is relative to the play frame: st.ToLocal(x, y) gives
// the mesh frame, st.Origin added back gives the play frame. nil, nil when p
// lies on no loaded node. Without a node stream (previews, tests) the stage
// in play, at origin 0, for every point.
func (mp *missionPreview) navAt(p [3]float32) (*world.NavMesh, *world.Stage) {
	if mp == nil || mp.stage == nil {
		return nil, nil
	}
	var st *world.Stage
	if mp.stream == nil {
		st = mp.localStage()
	} else if n := mp.stream.holding(mp.worldPoint(p)); n != nil && n.state != nodeUnloaded {
		st = mp.stream.relOf(n, mp.stage.Origin)
	}
	if st == nil || st.Nav == nil {
		return nil, nil
	}
	return st.Nav, st
}

// unitNav is the mesh of the unit's world node (+0x339, the node mesh
// 0x5600C0 the planners use) with the node as a play-frame-relative stage:
// the node the unit is linked to (nodeStream.nodeAt, no relink) while it is
// loaded. nil, nil on an unloaded node or without one. Without a node
// stream the stage in play.
func (mp *missionPreview) unitNav(recno int32, pos [3]float32) (*world.NavMesh, *world.Stage) {
	if mp == nil || mp.stage == nil {
		return nil, nil
	}
	var st *world.Stage
	if mp.stream == nil {
		st = mp.localStage()
	} else if n := mp.stream.nodeAt(recno, mp.worldPoint(pos)); n != nil && n.state != nodeUnloaded {
		st = mp.stream.relOf(n, mp.stage.Origin)
	}
	if st == nil || st.Nav == nil {
		return nil, nil
	}
	return st.Nav, st
}

// groundFunc is the ground height under a play-frame point on the mesh of
// the loaded node there (navAt); ok false where no loaded node is.
func (mp *missionPreview) groundFunc() physics.GroundFunc {
	return func(x, y, z float32) (float32, bool) {
		nav, st := mp.navAt([3]float32{x, y, z})
		if nav == nil {
			return 0, false
		}
		lx, ly := st.ToLocal(x, y)
		return nav.GroundHeight(lx, ly, z), true
	}
}

// gridHeightAt is the node height grid under a play-frame point (the
// terrain height of the loaded node there); 0, false without one.
func (mp *missionPreview) gridHeightAt(x, y float32) (float32, bool) {
	nav, st := mp.navAt([3]float32{x, y, 0})
	if nav == nil || nav.Grid == nil {
		return 0, false
	}
	lx, ly := st.ToLocal(x, y)
	return nav.GridHeight(lx, ly), true
}

// localStage is the stage in play at origin 0 (the play frame), built once.
func (mp *missionPreview) localStage() *world.Stage {
	if mp.local == nil || mp.local.Nav != mp.stage.Nav {
		mp.local = localStage(mp.stage)
	}
	return mp.local
}

// playWorld is the world of the loaded nodes in the play frame (each node at
// its relative origin, node order) for the physics drive, which looks the
// mesh up per point (StageAt); empty while no node is loaded. Without a node
// stream the stage in play alone.
func (mp *missionPreview) playWorld() *world.World {
	if mp == nil || mp.stage == nil {
		return nil // no stage: physics.Displace moves freely
	}
	w := &world.World{}
	if mp.stream == nil {
		w.Stages = append(w.Stages, mp.localStage())
	} else {
		for _, n := range mp.stream.nodes {
			if n.state != nodeUnloaded {
				w.Stages = append(w.Stages, mp.stream.relOf(n, mp.stage.Origin))
			}
		}
	}
	for _, st := range w.Stages {
		if st.Nav != nil {
			return w
		}
	}
	return nil // no walk mesh: physics.Displace moves freely
}

// worldPoint converts a point of the stage in play to world coordinates.
func (mp *missionPreview) worldPoint(p [3]float32) [3]float32 {
	return [3]float32{p[0] + mp.stage.Origin[0], p[1] + mp.stage.Origin[1], p[2]}
}

// clearBodiesOn is 0x6AD450 for the mesh nav on the actors: every body
// whose mesh record (+0x212) is nav loses it and its polygon (+0x20E); the
// next read places it again (bodyPolygon, 0x6ADFD0 with poly == 0).
func (mp *missionPreview) clearBodiesOn(nav *world.NavMesh) {
	if mp == nil || nav == nil {
		return
	}
	for _, a := range mp.actors {
		if a.bodyNav == nav {
			a.bodyPoly, a.bodyNav, a.bodyFloor, a.bodySeeded = nil, nil, 0, false
		}
	}
}

// setPosGate is the body side of a position set 0x4FEDF0 -> 0x6AEE40 at the
// world point (x, y, z) for the mission actor recno [C i69 Q1]:
//   - a sleeping body (+0x2AE == 0) takes the position and keeps its polygon;
//   - an awake body relocates from its stored polygon (rings 0..3, the
//     same-record global result dropped, so with one mesh a set more than
//     three rings away fails) and then runs the collision test 0x68DE40; the
//     position is stored only when both pass, else the polygon is cleared and
//     the unit stays where it was.
//
// [H] Awake is taken as "walking an RTS route" (a.mover != nil): 0x52C490
// (l.305-350) wakes the body in its state 1 and puts it to sleep in states
// 2..4 unless the action is a move / fight action, and the state field
// (+0x22) is not identified. [PORT] 0x68DE40 (building collision) is not
// ported and passes. Units without an actor (not on the stage) and the
// played hero (its polygon lives in its combat unit, playSession.heroBody)
// are not gated.
//
// The target's mesh is the one under it (navAt); when that is another
// loaded node's mesh the stored polygon is of no use there and the
// relocation starts from the global search of that mesh (the original's
// global step 0x6AAE70 finds it in the other record).
func (mp *missionPreview) setPosGate(recno int32, x, y, z float32) bool {
	px, py := mp.stage.ToLocal(x, y) // play frame
	nav, st := mp.navAt([3]float32{px, py, z})
	if nav == nil {
		return true
	}
	a := mp.actorByRecno(recno)
	if a == nil || a.mover == nil {
		return true
	}
	from := mp.bodyPolygon(a) // seed
	if a.bodyNav != nav {
		from = nil
	}
	lx, ly := st.ToLocal(px, py)
	p, floor := nav.Relocate(from, lx, ly, z)
	if p == nil {
		a.bodyPoly = nil // the floor is left unchanged
		return false
	}
	a.bodyPoly, a.bodyNav, a.bodyFloor, a.bodyAt = p, nav, floor, [3]float32{px, py, z}
	return true
}

// relocateBody is the end-of-frame body update of 0x6A45A0 (l.569-580) for an
// AI body on foot: when the truncated int position changed since the last
// relocation (+0x2AC, set per substep l.1147-1152) or the polygon is nil,
// 0x6ADFD0 relocates from the stored polygon at the final position (rings
// 0..3, else off-mesh; from nil the global search) and stores polygon and
// floor [C i69 Q1]. [S] The port compares against the position of the last
// frame-end call instead of per substep; the two differ only for a body that
// leaves and re-enters its int cell within one frame. [PORT] Mounted and
// vehicle bodies (types 6/7, 9-0x11, 0x13), which the original checks every
// substep, take the same frame-end cadence here.
func (mp *missionPreview) relocateBody(a *missionActor) {
	nav, st := mp.navAt(a.pos)
	if nav == nil {
		return
	}
	mp.bodyPolygon(a) // seed (again on a node change)
	moved := int32(a.pos[0]) != int32(a.bodyAt[0]) || int32(a.pos[1]) != int32(a.bodyAt[1]) || int32(a.pos[2]) != int32(a.bodyAt[2])
	if moved || a.bodyPoly == nil {
		lx, ly := st.ToLocal(a.pos[0], a.pos[1])
		a.bodyPoly, a.bodyFloor = nav.Relocate(a.bodyPoly, lx, ly, a.pos[2])
	}
	a.bodyAt = a.pos
}

// applyMaterialColours writes the evaluated material colours onto the body
// planes, material i onto object i [H: the AM1 object to material record
// mapping, model +0x6C + i*0x54, is taken as one to one]. An alpha track
// switches the plane to alpha blending (mat +0x40 = 2) [C i65 3].
func applyMaterialColours(planes []rendering.RenderPlane, mats []animation.MaterialColour) {
	for i := range planes {
		if i >= len(mats) {
			return
		}
		m := mats[i]
		planes[i].Diffuse = [4]float32{float32(m.R) / 255, float32(m.G) / 255, float32(m.B) / 255, float32(m.A) / 255}
		if m.Blend {
			planes[i].Transparent = true
		}
	}
}

// unitWeapon is one attached item model (rigid .SMO or skinned .AM1).
type unitWeapon struct {
	mesh *weaponModel
	bone string
	// slotB: the item sits in hand slot B (+0x1BF: shield or bow), else in
	// slot A (+0x1BD: the primary weapon) [C i43].
	slotB bool
	// blur / blurTex are the item type's slash trail points and texture
	// (BlurVertexCtr points, BlurTextureName).
	blur    [][3]float32
	blurTex string
}

// loadUnitWeapons uploads the default equipment of def: primary weapon and
// secondary (shield). Skinned .AM1 items (bows, swords) are drawn in the rest
// pose at the attach bone [H] (i57 r33).
func loadUnitWeapons(e *Engine, ss *rendering.StaticStage, items *resources.ItemCatalogue, def resources.UnitDef) []unitWeapon {
	if items == nil {
		return nil
	}
	cache := e.weaponsFor(ss)
	var out []unitWeapon
	for _, key := range drawnWeaponKeys(items, def) { // weaponwarm.go: melee set or bow
		it, ok := items.ByCode(def.Raw[key])
		if !ok {
			continue
		}
		bone, name, ok := attachedModel(it)
		if !ok {
			continue
		}
		if wm := cache.load(name); wm != nil {
			out = append(out, unitWeapon{mesh: wm, bone: bone, slotB: key != "pweaponid", blur: it.BlurVertices, blurTex: it.BlurTexture})
		}
	}
	return out
}

// loadEquipmentWeapons builds the live hand-slot weapon meshes for eq (0x50C4F0
// / 0x50C430 -> 0x50A480): melee set (mode != 2) draws slot A (eqSlot0) and
// slot B (eqSlot1); ranged set (mode == 2) draws the bow in slot B (eqBow).
func loadEquipmentWeapons(e *Engine, ss *rendering.StaticStage, items *resources.ItemCatalogue, eq *entities.Equipment) []unitWeapon {
	if e == nil || ss == nil || items == nil || eq == nil {
		return nil
	}
	cache := e.weaponsFor(ss)
	type slotSpec struct {
		eqSlot int
		slotB  bool
	}
	slots := []slotSpec{{eqSlot0, false}, {eqSlot1, true}}
	if weaponKind(eq) == 2 {
		slots = []slotSpec{{eqBow, true}}
	}
	var out []unitWeapon
	for _, s := range slots {
		id := slotType(eq, s.eqSlot)
		if id <= 0 {
			continue
		}
		it, ok := items.ByID(id)
		if !ok {
			continue
		}
		bone, name, ok := attachedModel(it)
		if !ok {
			continue
		}
		if wm := cache.load(name); wm != nil {
			out = append(out, unitWeapon{mesh: wm, bone: bone, slotB: s.slotB, blur: it.BlurVertices, blurTex: it.BlurTexture})
		}
	}
	return out
}

// place rebuilds the model matrix from pos and heading.
func (a *missionActor) place() {
	a.model = mgl32.Translate3D(a.pos[0], a.pos[1], a.pos[2]).Mul4(mgl32.HomogRotate3DZ(mgl32.DegToRad(a.heading)))
}

// missionPreview is the M7 visual check: the units of a campaign step placed
// from their .uni files on the rendered stage, plus an optional -actor that
// walks a path-found route (-walk-to).
type missionPreview struct {
	// fx is the frame's actor effect context (render_actor_fx.go), nil
	// outside a stage preview refresh.
	fx *actorFX
	// music is the STD.SET MUSIC table (the headless directors read it,
	// audio_play.go).
	music []resources.MusicRow
	world *world.World
	stage *world.Stage
	// stream is the node stream state of the world (node_stream.go); nil
	// without a play session, where the stage in play counts as the only
	// loaded node.
	stream *nodeStream
	// local is the stage in play at origin 0 (navAt without a stream).
	local  *world.Stage
	ents   *entities.WorldEntities
	actors []*missionActor
	env    *world.Environment

	walker   *walker
	script   *missionScript
	newActor func(recno int32, code string) *missionActor
	// nodeActor builds the actor of unit recno when its node loads
	// (showByNode, node_stream.go): the script's unit code, or the
	// placement's unit file of a script-less population; nil when none.
	nodeActor func(recno int32) *missionActor
	// unitAssets loads (once per code) a unit type's character and mesh; the
	// objective menu's siege preview shares the cache with newActor.
	unitAssets func(code string) *unitAssets
	// unitLevelAssets loads model variant level of a unit type (0x511060;
	// level 0 = unitAssets).
	unitLevelAssets func(code string, level int) *unitAssets
	// corpseAlpha is the combat sim's fade of a dead unit (0..255, 255 =
	// opaque); nil draws every actor opaque.
	corpseAlpha func(rec int) int
	// ghost is the combat sim's translucent mode of a unit (unit_ghost.go).
	ghost func(rec int) (on, ghosted bool)
	// shadowHero is the level-2 shadow caster test of 0x5F1CC0 for a unit
	// (render_actor_fx.go); nil: no unit is the hero.
	shadowHero func(rec int32) bool
	// modelHidden is the RTS fog gate 0x7190B0 (minimap_play.go); nil hides
	// nothing.
	modelHidden func(rec int) bool
	// paths runs the blocked-path rules around each mover step
	// (path_block.go); nil moves freely.
	paths pathHooks
	// onAction runs when a mover starts (RUN) or ends (IDLE) a unit's clip:
	// the set-action hook 0x459970 (ai_play.go mirrorAction); nil = none.
	onAction func(a *missionActor, act *animation.Action)
	// simRand / isMain feed the clip starter 0x4FF9F0 (clipStart): the
	// gameplay generator and the main-character test; nil = no draw.
	simRand func(int) int
	isMain  func(rec int32) bool
	// walkGait is the 0x52DAA0 gait choice for a fresh path of length
	// pathLen: true requests WALK (0x0A), false RUN (0x0B); nil always runs.
	walkGait func(a *missionActor, pathLen float32) bool
	// trackRoute routes a cart or ram over its unit track (stage-local
	// points); use false leaves the unit on the nav mesh, a nil route with
	// use true fails the move (unit_track.go).
	trackRoute func(a *missionActor, goal [3]float32) (pts [][3]float32, use bool)
}

// pathHooks wraps a mover step: beforeStep reports a unit that holds (waits)
// this step; afterStep observes the step's contact flag.
type pathHooks interface {
	reactionOwnsClip(*missionActor) bool
	beforeStep(a *missionActor, dtMs int) (hold bool)
	afterStep(a *missionActor, dtMs int)
	// planShape is the search radius and the smoothing pair (offset,
	// width) of the node plan of 0x505DD0 for a (path_coarse.go).
	planShape(a *missionActor) (radius, offset, width float32)
}

// walker moves the -actor along a route.
type walker struct {
	ap           *actorPreview
	mover        physics.Mover
	run, idle    *animation.Action
	moving       bool
	ground       physics.GroundFunc
	route        *world.Route
	unitsPerTick float32
}

type unitAssets struct {
	weapons []unitWeapon
	shadow  *shadowAssets
	def     resources.UnitDef
	char    *animation.Character
	mesh    *rendering.SkinnedMesh
	err     error
}

// loadMissionWorld resolves -mission: loads the step's world and picks the
// stage to render (-stage, or the first world node).
func (e *Engine) loadMissionWorld(opts *BootOptions) (*world.World, *world.Stage, error) {
	w, err := world.LoadMission(e.FS, opts.Mission)
	if err != nil {
		return nil, nil, err
	}
	// A mission with a script runs script-driven by default: the .UNI pass
	// (recnos 1..N) and then the script's init{} (hero and companions), as the
	// original loader does (i8 Q1). The map-object path remains for
	// -no-mission-script and when the script does not spawn the -actor.
	if opts.Play && opts.MissionScript == "" && !opts.NoMissionScript && w.Step != nil && w.Step.ScriptFileName != "" {
		code := opts.Actor
		if code == "" {
			code = "JOAN_OF_ARC"
		}
		path := gscript.ScenarioPath(w.Step.ScriptFileName)
		if _, err := e.FS.ReadFile(path); err == nil {
			if _, _, ok := vmStart(e.FS, w.Step.ScriptFileName, code); ok {
				opts.MissionScript = path
			}
		}
	}
	var st *world.Stage
	if opts.Stage != "" {
		st = w.StageByName(opts.Stage)
		if st == nil {
			return nil, nil, fmt.Errorf("engine: stage %q is not part of mission %d (%s)", opts.Stage, opts.Mission, w.Step.Code)
		}
	} else if len(w.Stages) > 0 {
		st = w.Stages[0]
		// Play: render the stage the main character starts on.
		if opts.Play && opts.MissionScript == "" {
			code := opts.Actor
			if code == "" {
				code = "JOAN_OF_ARC"
			}
			if p, _, ok := scriptStart(e.FS, w, code); ok {
				if s := w.StageAt(p[0], p[1]); s != nil {
					st = s
				}
			}
		}
		opts.Stage = st.Node.Name
	}
	if st == nil {
		return nil, nil, fmt.Errorf("engine: mission %d has no stages", opts.Mission)
	}
	return w, st, nil
}

func (e *Engine) loadMissionPreview(ss *rendering.StaticStage, w *world.World, st *world.Stage, opts BootOptions, scenario *missionScript) (*missionPreview, error) {
	std, err := resources.LoadSTDSet(e.FS)
	if err != nil {
		return nil, err
	}
	scripts, err := resources.LoadAnimScripts(e.FS)
	if err != nil {
		return nil, err
	}
	units, err := resources.LoadUnits(e.FS)
	if err != nil {
		return nil, err
	}
	assets := animation.NewAssets(e.FS, std, scripts)
	mp := &missionPreview{world: w, stage: st, script: scenario, music: std.Music}
	if scenario != nil {
		mp.ents = scenario.ents
		scenario.posGate = mp.setPosGate
		scenario.bodyFloor = mp.bodyFloorOf
	} else {
		mp.ents = entities.NewWorldEntities()
	}

	// The original's mission environment is the world's .day only (0x4A5020
	// -> 0x4A7450); a stage's own .day is a fallback for worlds without one.
	day := w.Day
	if day == nil {
		day = st.Day
	}
	// The environment's weather roll is kept so the Sim stream keeps its
	// order; with a mission script the live weather is the schedule of
	// weather_sched.go (i63 Q2) and env.Weather is only the script-less
	// preview fallback.
	mp.env = world.NewEnvironment(day, e.RNG.Sim)

	cache := map[string]*unitAssets{}
	items, _ := resources.LoadItems(e.FS)
	skipped := map[string]int{}
	idleKey := animation.ActionKey{Position: "STAND", Movement: "IDLE"}
	mp.unitLevelAssets = func(code string, level int) *unitAssets {
		code = strings.ToUpper(code)
		key := code
		if level > 0 {
			key = fmt.Sprintf("%s#%d", code, level)
		}
		ua, ok := cache[key]
		if !ok {
			ua = &unitAssets{}
			cache[key] = ua
			def, found := units.ByCode(code)
			ua.def = def
			// Model variant v of the type (0x511060): ModelName / AnimationName
			// pair v of unit.res (type +0x84[v] / +0x90[v]); variant 0 is
			// Model / Animation.
			load := def
			if found && level > 0 {
				if level > len(def.ModelLevels) {
					found = false
				} else {
					ml := def.ModelLevels[level-1]
					load.Model = ml.Model
					if ml.Animation != "" {
						load.ActionTable = ml.Animation
					}
				}
			}
			if !found {
				ua.err = fmt.Errorf("not in unit.res")
			} else if ua.char, ua.err = assets.LoadCharacter(load, ""); ua.err == nil {
				if ua.char.Actions == nil {
					ua.err = fmt.Errorf("no action table")
				} else {
					ua.mesh = rendering.UploadSkinnedModel(ss.Scene.State.Device(), ss.Scene, ua.char.Model, ss.ResolveTexture)
					ua.weapons = loadUnitWeapons(e, ss, items, def)
					ua.shadow = e.weaponsFor(ss).shadow(ua.char.Model)
				}
			}
		}
		return ua
	}
	mp.unitAssets = func(code string) *unitAssets { return mp.unitLevelAssets(code, 0) }
	mp.newActor = func(recno int32, code string) *missionActor {
		code = strings.ToUpper(code)
		ua := mp.unitAssets(code)
		if ua.err != nil {
			skipped[code+": "+ua.err.Error()]++
			return nil
		}
		idle, ok := ua.char.Actions.Find(idleKey)
		if !ok || !idle.HasClip {
			skipped[code+": no STAND/IDLE"]++
			return nil
		}
		u, _ := mp.ents.Units.Get(recno)
		lx, ly := st.ToLocal(u.X, u.Y)
		ma := &missionActor{
			recno:   recno,
			unit:    ua.def,
			nation:  u.NationID,
			char:    ua.char,
			mesh:    ua.mesh,
			weapons: ua.weapons,
			trails:  newTrails(ua.weapons),
			shadow:  ua.shadow,
			anim:    animation.NewAnimator(ua.char.Rig),
			pos:     [3]float32{lx, ly, u.Z},
			heading: u.Heading,
			idle:    idle,
		}
		if run, ok := ua.char.Actions.Find(animation.ActionKey{Position: "STAND", Movement: "RUN"}); ok && run.HasClip {
			ma.run = run
		}
		ma.place()
		ma.anim.Play(idle.Library, idle.Clip, animation.PlayOptions{Loop: true})
		// Desynchronise the idles deterministically by slot number.
		ma.anim.Advance(int(recno*137) % 2000)
		return ma
	}
	if scenario != nil {
		mp.ents.Units.ForEachLive(func(recno int32, u *entities.Unit) {
			if int(recno) != scenario.main && st.Contains(u.X, u.Y) && len(mp.actors) < maxMissionActors {
				if a := mp.newActor(recno, unitCode(scenario, u)); a != nil {
					mp.actors = append(mp.actors, a)
				}
			}
		})
		clear(scenario.changes)
		mp.nodeActor = func(recno int32) *missionActor {
			u, ok := mp.ents.Units.Get(recno)
			if !ok || mp.newActor == nil {
				return nil
			}
			return mp.newActor(recno, unitCode(scenario, u))
		}
	} else {
		codes := map[int32]string{}
		for _, sp := range w.Populate(mp.ents, entities.BuildUnitTypeTable(units, std)) {
			codes[sp.Recno] = sp.Placement.UnitFile
			if sp.Stage == st && len(mp.actors) < maxMissionActors {
				if a := mp.newActor(sp.Recno, sp.Placement.UnitFile); a != nil {
					mp.actors = append(mp.actors, a)
				}
			}
		}
		build := mp.newActor
		mp.nodeActor = func(recno int32) *missionActor {
			if code, ok := codes[recno]; ok {
				return build(recno, code)
			}
			return nil
		}
		mp.newActor = nil
	}
	e.Logger.Info("loaded M7 mission population",
		"mission", opts.Mission,
		"scenario", w.Step.Code,
		"stages", len(w.Stages),
		"stage", st.Node.Name,
		"origin", fmt.Sprintf("%.0f,%.0f", st.Origin[0], st.Origin[1]),
		"units_total", mp.ents.Units.LiveCount(),
		"units_drawn", len(mp.actors),
		"unit_types", len(cache),
		"skipped", len(skipped),
		"nav_polygons", len(st.Nav.Polys),
		"day_stage", mp.env.Day.StageName(),
	)
	for why, n := range skipped {
		e.Logger.Warn("mission unit not drawn", "reason", why, "count", n)
	}
	return mp, nil
}

// parseWalkTo parses "x,y" (stage-local).
func parseWalkTo(s string) ([2]float32, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return [2]float32{}, fmt.Errorf("engine: -walk-to wants x,y, got %q", s)
	}
	var out [2]float32
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 32)
		if err != nil {
			return out, fmt.Errorf("engine: -walk-to %q: %w", s, err)
		}
		out[i] = float32(v)
	}
	return out, nil
}

// startWalk plans a route for the -actor from its position to goal on the
// stage's navigation mesh and switches it to running.
func (mp *missionPreview) startWalk(ap *actorPreview, unit resources.UnitDef, goal [2]float32, e *Engine) error {
	nav := mp.stage.Nav
	pos := ap.model.Col(3)
	from := [3]float32{pos[0], pos[1], pos[2]}
	start := nav.FindPolygon(from[0], from[1], from[2], 0)
	if start == nil {
		start = nav.NearestPolygon(from[0], from[1])
	}
	gz := nav.GroundHeight(goal[0], goal[1], from[2])
	r := nav.FindPath(start, from[0], from[1], from[2], goal[0], goal[1], gz, world.DefaultSearch)
	r.Smooth(0, 0, 0) // the -walk-to preview: no unit record, search radius 0
	run, okRun := ap.char.Actions.Find(animation.ActionKey{Position: "STAND", Movement: "RUN"})
	idle, okIdle := ap.char.Actions.Find(animation.ActionKey{Position: "STAND", Movement: "IDLE"})
	if !okRun || !okIdle || !run.HasClip || !idle.HasClip {
		return fmt.Errorf("engine: %s has no STAND/RUN and STAND/IDLE actions", unit.Code)
	}
	wk := &walker{
		ap: ap, run: run, idle: idle, route: r,
		ground: func(x, y, z float32) (float32, bool) { return nav.GroundHeight(x, y, z), true },
	}
	wk.mover = physics.Mover{Pos: from, Speed: physics.Speed(unit, physics.Run)}
	wk.mover.FollowRoute(r)
	wk.moving = !wk.mover.Arrived()
	ap.loop = true
	ap.chain = []*animation.Action{run}
	ap.anim.Play(run.Library, run.Clip, animation.PlayOptions{Loop: true, BlendMs: run.BlendMs()})
	mp.walker = wk
	if e == nil {
		return nil
	}
	e.Logger.Info("M7 walk route",
		"from", fmt.Sprintf("%.0f,%.0f,%.0f", from[0], from[1], from[2]),
		"to", fmt.Sprintf("%.0f,%.0f,%.0f", goal[0], goal[1], gz),
		"reached", r.Reached,
		"points", len(r.Points),
		"polygons", len(r.Polys),
		"expanded", r.Expanded,
		"length", physics.PathLength(r.Walk()),
	)
	return nil
}

// advance runs dtMs of preview time: idles and the walker.
func (mp *missionPreview) advance(dtMs int) {
	mp.advanceUnits(dtMs)
	wk := mp.walker
	if wk == nil {
		return
	}
	if wk.moving && wk.mover.StepDT(wk.ground, dtMs) {
		wk.moving = false
		wk.ap.chain = []*animation.Action{wk.idle}
		wk.ap.anim.Play(wk.idle.Library, wk.idle.Clip, animation.PlayOptions{Loop: true, BlendMs: wk.idle.BlendMs()})
	}
	p := wk.mover.Pos
	wk.ap.model = mgl32.Translate3D(p[0], p[1], p[2]).Mul4(mgl32.HomogRotate3DZ(mgl32.DegToRad(wk.mover.Heading)))
	wk.ap.groundZ = p[2]
}

// culledPlanes is planes without the units cull reports off screen.
func (mp *missionPreview) culledPlanes(out []rendering.RenderPlane, cull *viewCull) []rendering.RenderPlane {
	for _, a := range mp.actors {
		a.drawn = false
		if mp.modelHidden != nil && mp.modelHidden(int(a.recno)) {
			continue
		}
		a.drawn = cull.unit(a)
		if !a.drawn {
			continue // off screen: not posed (nothing in play reads the pose)
		}
		pose := a.anim.Pose() // sampled once per frame for the skin and the weapons
		a.palette = animation.Palette(pose, a.palette)
		first := len(out)
		out = a.mesh.AppendPlanes(out, "unit", a.model, a.palette)
		body := len(out) - first
		a.mats = a.anim.MaterialColours(a.mats) // 0x5B5E40 material tracks [C i65 3]
		applyMaterialColours(out[first:first+body], a.mats)
		if a.shadow != nil && body > 0 {
			if rad, ok := a.actorRadius(); ok {
				hero := mp.shadowHero != nil && mp.shadowHero(a.recno)
				out[first].Shadow = a.shadow.fill(&a.caster, a.model, rad, hero, shadowGate(mp.bodyPolygon(a)))
			}
		}
		out = a.appendWeapons(out, pose, ownHandAHidden(mp.ents, a.recno), mp.fx)
		mp.fx.setSector(out[first:], a.recno)
		if mp.ghost != nil {
			if on, ghosted := mp.ghost(int(a.recno)); ghosted {
				applyGhost(out[first:], body, on)
			}
		}
		if mp.corpseAlpha != nil {
			if al := mp.corpseAlpha(int(a.recno)); al < 255 {
				// Fading corpse: vertex alpha scales the diffuse; the alpha test
				// uses the soft reference so the fade is not cut at 0x80
				// (material flags |= 0x100 -> ALPHAREF 4) [S i56 row 16].
				for i := first; i < len(out); i++ {
					d := out[i].Diffuse
					if d == ([4]float32{}) {
						d = [4]float32{1, 1, 1, 1}
					}
					d[3] *= float32(al) / 255
					out[i].Diffuse, out[i].Transparent = d, true
					out[i].AlphaRef = rendering.AlphaRef(rendering.FlagSoftAlpha)
				}
			}
		}
	}
	return out
}

// appendWeapons adds the attached weapon planes at the bone pose (the
// actor's current Animator.Pose). hideA leaves out the unit's own slot A
// weapon (crew_weapons.go ownHandAHidden).
func (a *missionActor) appendWeapons(out []rendering.RenderPlane, pose []animation.Affine, hideA bool, fx *actorFX) []rendering.RenderPlane {
	ws := a.weapons
	if a.hand != nil {
		ws = append(ws[:len(ws):len(ws)], *a.hand)
	}
	if len(ws) == 0 {
		return out
	}
	for i, w := range ws {
		if hideA && !w.slotB && i < len(a.weapons) {
			continue
		}
		if m, ok := animation.Attachment(a.char.Rig, pose, w.bone); ok {
			wm := a.model.Mul4(mgl32.Mat4(m.Mat4()))
			out = w.mesh.appendPlanes(out, "weapon", wm)
			if i < len(a.trails) {
				out = fx.trailPlane(out, a.trails[i], wm, w.blurTex)
			}
		}
	}
	return out
}

// advanceUnits animates the populated units and runs their RTS orders.
func (mp *missionPreview) advanceUnits(dtMs int) {
	for _, a := range mp.actors {
		a.anim.Advance(dtMs)
	}
	mp.stepOrders(dtMs)
}

// stepOrders moves units with running RTS orders by dtMs of game time.
func (mp *missionPreview) stepOrders(dtMs int) {
	var ground physics.GroundFunc
	if mp.stage != nil && mp.stage.Nav != nil {
		ground = mp.groundFunc() // the mesh of the loaded node under each step
	}
	for _, a := range mp.actors {
		if a.mover == nil {
			continue
		}
		if mp.paths != nil && mp.paths.reactionOwnsClip(a) {
			a.resumePath = true
			continue
		}
		if a.resumePath {
			a.resumePath = false
			mp.playPathClip(a)
		}
		if mp.bodyOff(a) { // +0x3B8: the body-less walk of 0x4F0B50 (body_off.go)
			if mp.bodyOffStep(a, dtMs) {
				a.mover = nil
				a.anim.Play(a.idle.Library, a.idle.Clip, clipStart(a.anim, a.idle, true, false, mp.simRand, mp.main(a.recno)))
				if mp.onAction != nil {
					mp.onAction(a, a.idle)
				}
			}
			a.place()
			continue
		}
		if mp.paths != nil && mp.paths.beforeStep(a, dtMs) {
			continue // waiting out a block (0x52DAA0)
		}
		if a.mover == nil {
			continue
		}
		prev := a.pos
		if a.mover.StepDT(ground, dtMs) {
			a.mover = nil
			a.blockedIdle = false
			a.walkAct = 0
			a.anim.Play(a.idle.Library, a.idle.Clip, clipStart(a.anim, a.idle, true, false, mp.simRand, mp.main(a.recno)))
			if mp.onAction != nil {
				mp.onAction(a, a.idle)
			}
		} else {
			a.heading = a.mover.Heading
		}
		if a.mover != nil {
			a.pos = a.mover.Pos
			moved := a.pos[0] != prev[0] || a.pos[1] != prev[1]
			if moved && a.blockedIdle {
				a.blockedIdle = false
				mp.playPathClip(a)
			} else if !moved && a.mover.Blocked && !a.blockedIdle && a.idle != nil && a.anim != nil &&
				(mp.paths == nil || !mp.paths.reactionOwnsClip(a)) {
				a.blockedIdle = true
				a.anim.Play(a.idle.Library, a.idle.Clip, clipStart(a.anim, a.idle, true, false, mp.simRand, mp.main(a.recno)))
				if mp.onAction != nil {
					mp.onAction(a, a.idle)
				}
			}
			if mp.paths != nil {
				mp.paths.afterStep(a, dtMs)
			}
		}
		a.place()
	}
	for _, a := range mp.actors { // end of the physics frame: 0x6ADFD0 for moved bodies
		if !mp.bodyOff(a) { // a sleeping body (+0x3B8) is not relocated
			mp.relocateBody(a)
		}
	}
}

// orderMove plans a route for actor a to the stage-local goal and starts it,
// with the default expansion cap (callers outside 0x505DD0).
func (mp *missionPreview) orderMove(a *missionActor, goal [3]float32) bool {
	return mp.orderMoveBudget(a, goal, 0)
}

// orderMoveBudget is orderMove with the planner's node-expansion cap budget:
// 0x505DD0 passes its param_5 to every 0x66CB40 call, which hands it to the
// A* loop 0x66CE30 as the per-call expansion count; on exhaustion the
// partial path goes to the node of minimum h + g/16 [C i72 7d]. budget <= 0
// takes world.DefaultMaxIterations.
func (mp *missionPreview) orderMoveBudget(a *missionActor, goal [3]float32, budget int) bool {
	if mp.bodyOff(a) {
		// 0x505DD0 with +0x3B8 set (l.661-670): no path, the goal goes to
		// +0x3CD and the walk heads straight for it (body_off.go).
		mp.setBodyGoal(a, goal)
		return mp.orderPath(a, [][3]float32{goal})
	}
	var pts [][3]float32
	if mp.trackRoute != nil { // carts and rams on a unit track (0x505DD0 -> 0x4EB810)
		if p, use := mp.trackRoute(a, goal); use {
			if p == nil {
				return false
			}
			pts = p
		}
	}
	var nd *world.Stage // the unit's node, play-frame relative
	if pts == nil {
		// The plan runs on the mesh of the unit's node (+0x339, 0x5600C0) in
		// the node frame: start and goal minus the node origin +0x44 / +0x48,
		// the nodes shifted back after (0x66FA00) [C i68 Q1].
		var nav *world.NavMesh
		nav, nd = mp.unitNav(a.recno, a.pos)
		if nav == nil {
			return false // the node is not loaded: no mesh
		}
		sx, sy := nd.ToLocal(a.pos[0], a.pos[1])
		gx, gy := nd.ToLocal(goal[0], goal[1])
		// 0x505DD0 l.302-312 passes the stored body polygon +0x20E when the
		// body's mesh +0x212 is the node mesh; 0x66CB40 falls back to
		// 0x66C020 (FindPolygon) and then 0x66C710 (NearestPolygon) [C i69 Q2].
		var start *world.NavPoly
		if p := mp.bodyPolygon(a); p != nil && a.bodyNav == nav {
			start = p
		}
		if start == nil {
			start = nav.FindPolygon(sx, sy, a.pos[2], 0)
		}
		if start == nil {
			start = nav.NearestPolygon(sx, sy)
		}
		// 0x505DD0 l.313-373: radius 10 * extent or 2 * BODY_R, the unit's
		// +0x426 / +0x41E smoothing pair (0x66ECE0); none without the AI
		// path rules (previews).
		opt := world.DefaultSearch
		opt.MaxIterations = budget
		var radius, offset, width float32
		if mp.paths != nil {
			radius, offset, width = mp.paths.planShape(a)
			opt.Radius = radius
		}
		r := nav.FindPath(start, sx, sy, a.pos[2], gx, gy, goal[2], opt)
		r.Smooth(radius, offset, width)
		pts = r.Walk()
		for i := range pts {
			pts[i] = nodeFrame(nd, pts[i], 1)
		}
	}
	start := a.pos
	if !mp.orderPath(a, pts) {
		return false
	}
	// The planner (0x66CB40) and the track router (0x4D3790) write the list
	// start through 0x66E640 with int arguments: the plan-time position
	// truncated in the node frame, trunc(x - origin) + origin [C i68 Q1].
	// The origin is the unit node's, relative to the play frame (0 on the
	// stage in play).
	var o [2]float32
	if nd != nil {
		o = nd.Origin
	} else if _, un := mp.unitNav(a.recno, a.pos); un != nil {
		o = un.Origin
	}
	a.mover.SetPlanStart([3]float32{float32(int32(start[0]-o[0])) + o[0], float32(int32(start[1]-o[1])) + o[1], float32(int32(start[2]))})
	return true
}

// orderPath starts actor a on the node list pts (the tail of orderMove, also
// the issue of a share-mode path copy, 0x6AC050).
func (mp *missionPreview) orderPath(a *missionActor, pts [][3]float32) bool {
	return mp.startPath(a, pts, physics.PathLength3D(pts))
}

// orderList starts actor a on a planned list: start is the list header
// (index 0, +0x1D) and nodes are indices 1..count in walk order. The mover
// walks the nodes from the unit's position and records start as the list
// start; the walk length that picks the gait (+0x40E) sums |node(i-1) -
// node(i)| for i = 1..count from the header, as 0x505DD0 does [C i56].
func (mp *missionPreview) orderList(a *missionActor, start [3]float32, nodes [][3]float32) bool {
	if len(nodes) == 0 {
		return false
	}
	length := physics.PathLength3D(append([][3]float32{start}, nodes...))
	if !mp.startPath(a, append([][3]float32{a.pos}, nodes...), length) {
		return false
	}
	a.mover.SetPlanStart(start)
	return true
}

// startPath is orderPath with the walk length that picks the gait.
func (mp *missionPreview) startPath(a *missionActor, pts [][3]float32, length float32) bool {
	gait, clip := physics.Run, a.run
	if mp.walkGait != nil && mp.walkGait(a, length) {
		if w := clipFor(a, animation.ActionKey{Movement: "WALK"}); w != nil {
			gait, clip = physics.Walk, w
		}
	}
	speed := physics.Speed(a.unit, gait)
	if speed <= 0 {
		speed = 5
	}
	a.mover = &physics.Mover{Pos: a.pos, Heading: a.heading, Speed: speed}
	a.mover.Follow(pts)
	if a.mover.Arrived() {
		a.mover = nil
		return false
	}
	a.pathClip = clip
	a.blockedIdle = false
	a.resumePath = mp.paths != nil && mp.paths.reactionOwnsClip(a)
	if !a.resumePath {
		mp.playPathClip(a)
	}
	return true
}

func (mp *missionPreview) playPathClip(a *missionActor) {
	if clip := a.pathClip; clip != nil {
		a.anim.Play(clip.Library, clip.Clip, clipStart(a.anim, clip, true, false, mp.simRand, mp.main(a.recno)))
		if mp.onAction != nil {
			mp.onAction(a, clip)
		}
	}
}

// bodyFloorOf is the body floor +0x218 of the mission actor rec when its body
// has a stored polygon (+0x20E != 0, bodyPolygon).
func (mp *missionPreview) bodyFloorOf(rec int32) (float32, bool) {
	a := mp.actorByRecno(rec)
	if a == nil || mp.bodyPolygon(a) == nil {
		return 0, false
	}
	return a.bodyFloor, true
}

// actorByRecno finds a drawn unit.
func (mp *missionPreview) actorByRecno(rec int32) *missionActor {
	for _, a := range mp.actors {
		if a.recno == rec {
			return a
		}
	}
	return nil
}
