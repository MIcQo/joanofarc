package engine

import (
	"fmt"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// actorPreview is the M5 visual check: one character from unit.res placed in
// the static stage preview, playing a chain of actions back to back with
// each row's BLEND_TIME (e.g. "ATTACK/A,ATTACK/AA,ATTACK/AAA" for a combo).
type actorPreview struct {
	unit    resources.UnitDef
	char    *animation.Character
	mesh    *rendering.SkinnedMesh
	anim    *animation.Animator
	chain   []*animation.Action
	current int
	loop    bool // loop the single cyclic action instead of chaining

	weapon  *weaponModel
	weaponB *weaponModel // slot B (shield or bow, 0x50C4F0 / 0x50A480)
	// hand / handBone: the shot arrow in the hand (hero_shot_swap.go), nil
	// when none.
	hand        *weaponModel
	handBone    string
	weaponBone  string
	weaponBBone string

	model   mgl32.Mat4
	groundZ float32
	palette [][16]float32
	// hidden skips the draw: the hero's render node +0x10A = 0 in the bow
	// range mode (0x42CF20(0), first person) [C i45 sec 4].
	hidden bool

	// Render effects (render_actor_fx.go): the #S / #V shadow meshes and
	// the frame's caster, the slot A weapon trail with its type's blur
	// points and texture, and the weapon matrix of the last planes call.
	shadow     *shadowAssets
	caster     rendering.ShadowCaster
	trail      *rendering.SlashTrail
	weaponBlur [][3]float32
	trailTex   string
	weaponMat  mgl32.Mat4
	weaponOK   bool
}

// parseActionChain splits "MOVEMENT[/COMBO]" or "POSITION/MOVEMENT/COMBO"
// items separated by commas into action keys (POSITION defaults to STAND).
func parseActionChain(s string) []animation.ActionKey {
	var keys []animation.ActionKey
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.Split(item, "/")
		k := animation.ActionKey{Position: "STAND"}
		switch len(parts) {
		case 1:
			k.Movement = parts[0]
		case 2:
			k.Movement, k.Combo = parts[0], parts[1]
		default:
			k.Position, k.Movement, k.Combo = parts[0], parts[1], parts[2]
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		keys = append(keys, animation.ActionKey{Position: "STAND", Movement: "IDLE"})
	}
	return keys
}

func (e *Engine) loadActorPreview(ss *rendering.StaticStage, opts BootOptions, pose rendering.Pose) (*actorPreview, error) {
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
	unit, ok := units.ByCode(opts.Actor)
	if !ok {
		return nil, fmt.Errorf("engine: -actor %q not in unit.res", opts.Actor)
	}
	assets := animation.NewAssets(e.FS, std, scripts)
	ch, err := assets.LoadCharacter(unit, opts.ActorModel)
	if err != nil {
		return nil, err
	}
	if ch.Actions == nil {
		return nil, fmt.Errorf("engine: unit %s has no action table", unit.Code)
	}
	groundZ := terrainHeight(ss.GRI, pose.PivotX, pose.PivotY)
	ap := &actorPreview{
		unit:    unit,
		char:    ch,
		mesh:    rendering.UploadSkinnedModel(ss.Scene.State.Device(), ss.Scene, ch.Model, ss.ResolveTexture),
		anim:    animation.NewAnimator(ch.Rig),
		model:   mgl32.Translate3D(pose.PivotX, pose.PivotY, groundZ).Mul4(mgl32.HomogRotate3DZ(mgl32.DegToRad(opts.ActorHeading))),
		groundZ: groundZ,
	}
	for _, k := range parseActionChain(opts.Action) {
		a, ok := ch.Actions.Find(k)
		if !ok || !a.HasClip {
			return nil, fmt.Errorf("engine: unit %s has no playable action %s/%s/%s", unit.Code, k.Position, k.Movement, k.Combo)
		}
		ap.chain = append(ap.chain, a)
	}
	ap.shadow = e.weaponsFor(ss).shadow(ch.Model)
	ap.loop = len(ap.chain) == 1 && animation.LoopsForMovement(ap.chain[0].Row.Movement)
	ap.start(0)

	// Primary weapon (item.res ModelName .SMO or .AM1) attached by bone name.
	if items, err := resources.LoadItems(e.FS); err == nil {
		if it, ok := items.ByCode(unit.Raw["pweaponid"]); ok {
			if bone, name, ok := attachedModel(it); ok {
				if ap.weapon = e.weaponsFor(ss).load(name); ap.weapon != nil {
					ap.weaponBone = bone
					ap.weaponBlur, ap.trailTex = it.BlurVertices, it.BlurTexture
					ap.trail = rendering.NewSlashTrail(it.BlurVertices)
				}
			}
		}
	}

	// Warm-up: advance to -anim-ms on the tick cadence (33/33/34 ms).
	for tick, elapsed := uint64(0), 0; elapsed < opts.AnimMs; tick++ {
		dt := int(TickDeltaMS(tick))
		ap.advance(dt)
		elapsed += dt
	}
	ss.Scene.Actors = ap.planes(nil)

	e.Logger.Info("loaded M5 actor preview",
		"unit", unit.Code,
		"model", ch.Model.Path,
		"bones", ch.Rig.Bones(),
		"gpu_parts", len(ap.mesh.Parts),
		"reduced_influences", ap.mesh.Reduced,
		"repaired_normals", ch.Model.RepairedNormals,
		"actions", len(ch.Actions.Actions),
		"unresolved_rows", len(ch.Problems),
		"chain", opts.Action,
		"weapon_bone", ap.weaponBone,
	)
	return ap, nil
}

// terrainHeight bilinearly interpolates the .gri vertex heights at world
// (x, y). Preview placement only: gameplay ground height comes from the nav
// polygons (M7, S07).
func terrainHeight(g *resources.GRI, x, y float32) float32 {
	if g == nil || g.W <= 0 || g.H <= 0 {
		return 0
	}
	gx := min(max(x/resources.GridCellSize, 0), float32(g.W))
	gy := min(max(y/resources.GridCellSize, 0), float32(g.H))
	x0, y0 := min(int(gx), g.W-1), min(int(gy), g.H-1)
	fx, fy := gx-float32(x0), gy-float32(y0)
	h := func(ix, iy int) float32 { return float32(g.Height(ix, iy)) }
	top := h(x0, y0) + float32((h(x0+1, y0)-h(x0, y0))*fx)
	bot := h(x0, y0+1) + float32((h(x0+1, y0+1)-h(x0, y0+1))*fx)
	return top + float32((bot-top)*fy)
}

func (ap *actorPreview) start(i int) {
	ap.current = i
	a := ap.chain[i]
	blend := a.BlendMs()
	ap.anim.Play(a.Library, a.Clip, animation.PlayOptions{Loop: ap.loop, BlendMs: blend})
}

// advance moves the chain forward by dtMs: when an action ends, the next one
// starts with its BLEND_TIME; after the last, the chain starts over.
func (ap *actorPreview) advance(dtMs int) {
	ap.anim.Advance(dtMs)
	if !ap.loop && ap.anim.Finished() {
		ap.start((ap.current + 1) % len(ap.chain))
	}
}

// planes evaluates the pose and appends the actor's draw planes to out.
func (ap *actorPreview) planes(out []rendering.RenderPlane) []rendering.RenderPlane {
	if ap.hidden {
		return out
	}
	pose := ap.anim.Pose()
	ap.palette = animation.Palette(pose, ap.palette)
	out = append(out, ap.mesh.Planes("actor", ap.model, ap.palette)...)
	ap.weaponOK = false
	if ap.weapon != nil {
		if m, ok := animation.Attachment(ap.char.Rig, pose, ap.weaponBone); ok {
			ap.weaponMat, ap.weaponOK = ap.model.Mul4(mgl32.Mat4(m.Mat4())), true
			out = append(out, ap.weapon.planes("weapon", ap.weaponMat)...)
		}
	}
	if ap.weaponB != nil {
		if m, ok := animation.Attachment(ap.char.Rig, pose, ap.weaponBBone); ok {
			out = ap.weaponB.appendPlanes(out, "weapon", ap.model.Mul4(mgl32.Mat4(m.Mat4())))
		}
	}
	if ap.hand != nil {
		if m, ok := animation.Attachment(ap.char.Rig, pose, ap.handBone); ok {
			out = ap.hand.appendPlanes(out, "weapon", ap.model.Mul4(mgl32.Mat4(m.Mat4())))
		}
	}
	return out
}
