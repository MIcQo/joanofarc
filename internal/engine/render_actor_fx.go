package engine

import (
	"path"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

// Per-actor render effects of the play scene (i70): the stencil shadow
// casters (#S / #V meshes of the unit model, rendering/shadow_volume.go), the
// sector point lights of the unit's sector link, and the weapon slash trails
// (rendering/slash_trail.go).
//
// [PORT] Only units the frame's cull keeps are posed, so an off-screen unit
// whose 3x bounding sphere still reaches the view casts no shadow, and an
// off-screen unit's trail is not stepped while it is off screen (the original
// trail is its own actor with a radius-150 sphere).

// shadowAssets are the shadow meshes of one unit model: the #S silhouette
// (dynamic volume) and the #V volume, loaded next to the model by 0x5C0EF0.
type shadowAssets struct {
	sil *rendering.SilhouetteMesh
	vol []platform.MeshID
}

// shadow loads (once per model path) the #S.AM1 and #V.SMO of the unit model
// at modelPath; nil when the model has neither.
func (c *weaponCache) shadow(modelPath string) *shadowAssets {
	if c == nil || modelPath == "" || c.e == nil || c.e.FS == nil {
		return nil
	}
	key := strings.ToLower(modelPath)
	if c.sh == nil {
		c.sh = map[string]*shadowAssets{}
	}
	if sa, ok := c.sh[key]; ok {
		return sa
	}
	dir := path.Dir(modelPath)
	base := strings.TrimSuffix(path.Base(modelPath), path.Ext(modelPath))
	sa := &shadowAssets{}
	if m, err := resources.LoadSkinnedModel(c.e.FS, base+"#S", dir); err == nil {
		sa.sil = rendering.NewSilhouetteMesh(m.Mesh)
	}
	if smo, _, err := resources.LoadSMO(c.e.FS, base+"#V.SMO", dir); err == nil {
		sa.vol = rendering.UploadShadowVolume(c.ss.Scene.State.Device(), c.ss.Scene, smo)
	}
	if sa.sil == nil && len(sa.vol) == 0 {
		sa = nil
	}
	c.sh[key] = sa
	return sa
}

// shadowGate is the 0x5F1CC0 height gate of a body on polygon p: 100 without
// a polygon, 300 when the polygon's flag +4 is 0, 0 when it is set.
func shadowGate(p *world.NavPoly) float32 {
	switch {
	case p == nil:
		return rendering.ShadowHeightGate
	case p.Flag == 0:
		return rendering.ShadowHeightGateOpen
	}
	return 0
}

// fill writes the caster of an actor at model with world bound radius r.
func (sa *shadowAssets) fill(dst *rendering.ShadowCaster, model mgl32.Mat4, r float32, hero bool, gate float32) *rendering.ShadowCaster {
	if sa == nil {
		return nil
	}
	p := matPos(model)
	*dst = rendering.ShadowCaster{
		Silhouette: sa.sil, Volume: sa.vol,
		Sphere: [4]float32{p[0], p[1], p[2], r},
		Hero:   hero, HeightGate: gate,
	}
	return dst
}

// actorFX is the frame context of the actor effects: the game clock
// (DAT_00A500BA, the play session's clock) and whether this refresh steps
// the trails (once per rendered frame, from the frame's culled refresh).
type actorFX struct {
	now   uint32
	step  bool
	scene *rendering.Scene
	tex   func(name string) platform.TextureID
	// sector returns the scene sector of a unit's link (nil: none).
	sector func(rec int32) *rendering.Sector
}

// slashTex resolves a type's blur texture (empty: SLASH_02).
func (fx *actorFX) slashTex(name string) platform.TextureID {
	if fx == nil || fx.tex == nil {
		return 0
	}
	if name == "" {
		name = rendering.SlashTrailTexture
	}
	return fx.tex(name)
}

// syncActorFX prepares the frame's actor effect context and the scene's
// shadow frame state.
func (pv *stagePreview) syncActorFX(step bool) {
	pv.fx = actorFX{step: step}
	if pv.stage == nil {
		return
	}
	sc := pv.stage.Scene
	pv.fx.scene = sc
	if rt := pv.stage.ResolveTexture; rt != nil {
		pv.fx.tex = func(name string) platform.TextureID { return rt(name, "texture/misc", "TEXTURE") }
	}
	ps := pv.play
	if ps == nil {
		sc.ShadowFrame = rendering.ShadowFrame{}
		return
	}
	pv.fx.now = uint32(ps.mm.clock)
	pv.fx.sector = ps.unitSector
	// 0x5F1CC0: control mode 4 drops the height gate; mission 1 with a
	// cut-scene running lets every caster take the dynamic volume.
	sc.ShadowFrame = rendering.ShadowFrame{
		RTS:         ps.rts != nil && ps.rts.Active,
		CutOverride: ps.scenario == 1 && ps.cutActive(),
	}
}

// unitSector is the scene sector a unit is linked to (scene_cells.go) when it
// is a sector of the stage drawn; nil otherwise.
func (ps *playSession) unitSector(rec int32) *rendering.Sector {
	cb := ps.cb
	if cb == nil || cb.scene == nil || ps.pv == nil || ps.pv.stage == nil || ps.mp == nil {
		return nil
	}
	ci := cb.unitCell[int(rec)]
	if ci <= 0 || ci > len(cb.scene.cells) {
		return nil
	}
	c := &cb.scene.cells[ci-1]
	if c.name == "" || c.stage < 0 || c.stage >= len(cb.scene.stages) || cb.scene.stages[c.stage] != ps.mp.stage {
		return nil
	}
	return ps.pv.stage.Scene.SectorByName(c.name)
}

// slashStartIDs are the task ids whose 0x501190 start begins the unit's
// weapon trails (block at 0x502CC9..0x502D10, and 0x22 at 0x502F16).
var slashStartIDs = map[int]bool{
	0x1C: true, 0x1D: true, 0x08: true, 0x19: true, 0x1E: true, 0x1F: true,
	0x20: true, 0x21: true, 0x49: true, 0x53: true, 0x46: true, 0x44: true, 0x22: true,
}

// slashDuration is 0x504800 truncated by __ftol: the length of the action's
// clip in ms (0 when there is none, which 0x687500 turns into 1300).
func slashDuration(act *animation.Action) uint32 {
	if act == nil || !act.HasClip {
		return 0
	}
	d := act.Clip.DurationMs()
	if d <= 0 {
		return 0
	}
	return uint32(int32(d))
}

// startSlash is the trail start of 0x501190: each weapon trail of the unit
// (unit +0x32D slot A, +0x331 slot B) starts a swing of the clip's length.
func (ps *playSession) startSlash(rec int32, act *animation.Action) {
	if ps == nil || act == nil {
		return
	}
	id, ok := animation.ActionID(act.Row.Movement)
	if !ok || !slashStartIDs[id] {
		return
	}
	now, dur := uint32(ps.mm.clock), slashDuration(act)
	if rec == ps.recno && ps.hero != nil {
		ps.hero.trail.Start(now, dur)
		return
	}
	if ps.mp == nil {
		return
	}
	if a := ps.mp.actorByRecno(rec); a != nil {
		for _, t := range a.trails {
			t.Start(now, dur)
		}
	}
}

// newTrails makes the weapon trails of an actor's weapons (nil entries for
// weapons whose type has fewer than two blur points).
func newTrails(ws []unitWeapon) []*rendering.SlashTrail {
	var out []*rendering.SlashTrail
	for _, w := range ws {
		out = append(out, rendering.NewSlashTrail(w.blur))
	}
	return out
}

// trailPlane steps trail t with the weapon matrix (when the frame steps) and
// appends its ribbon.
func (fx *actorFX) trailPlane(out []rendering.RenderPlane, t *rendering.SlashTrail, weapon mgl32.Mat4, tex string) []rendering.RenderPlane {
	if fx == nil || t == nil || !t.Active() {
		return out
	}
	if fx.step {
		t.Step(fx.now, weapon)
	}
	return t.AppendPlane(out, fx.scene, fx.slashTex(tex))
}

// setSector gives the planes the unit's sector (its point lights).
func (fx *actorFX) setSector(planes []rendering.RenderPlane, rec int32) {
	if fx == nil || fx.sector == nil {
		return
	}
	sec := fx.sector(rec)
	for i := range planes {
		planes[i].Sector = sec
	}
}

// heroFX adds the main character's effects to its planes out[first:]: the
// shadow caster on the first plane, the sector, and the weapon trail.
func (pv *stagePreview) heroFX(out []rendering.RenderPlane, first int) []rendering.RenderPlane {
	ap := pv.actor
	if ap == nil || first >= len(out) {
		return out
	}
	rec := int32(-1)
	var gate float32 = rendering.ShadowHeightGate
	if ps := pv.play; ps != nil {
		rec = ps.recno
		p, _ := ps.heroBodyPoly()
		gate = shadowGate(p)
	}
	if ap.shadow != nil {
		if r, s, ok := ap.anim.Reach(); ok {
			out[first].Shadow = ap.shadow.fill(&ap.caster, ap.model, cullRadius(ap.mesh.Reach(r, s)*matScale(ap.model)), true, gate)
		}
	}
	pv.fx.setSector(out[first:], rec)
	if ap.weaponOK {
		out = pv.fx.trailPlane(out, ap.trail, ap.weaponMat, ap.trailTex)
	}
	return out
}
