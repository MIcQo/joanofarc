package engine

import (
	"path"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"joanofarc/internal/animation"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// unitWeaponKeys are the unit.res equipment ids drawn on the body: melee
// weapon and shield, then the ranged weapon (the bow of archers; the arrow in
// SRangeWeaponId is not drawn [H] (i57 r41): the original shows it only while shooting,
// not derived).
var unitWeaponKeys = []string{"pweaponid", "sweaponid", "prangeweaponid"}

// drawnWeaponKeys is the equipment shown on a unit's body: the equipment mode
// set at spawn (0x4F8550: a melee weapon makes mode 1, a bow alone mode 2)
// picks the model slots of 0x52B970 [C i43]. Mode 1 draws the primary weapon
// (+0x1BD) and the secondary (+0x1BF, the shield); mode 2 draws only the bow
// (+0x1BF). A sword unit that also carries a bow therefore never shows the
// bow. [H: the shot swap of 0x7C7AB0 (the arrow into the hand while
// shooting) is not drawn.]
func drawnWeaponKeys(items *resources.ItemCatalogue, def resources.UnitDef) []string {
	if items != nil {
		if _, ok := items.ByCode(def.Raw["pweaponid"]); ok {
			return unitWeaponKeys[:2]
		}
	}
	return unitWeaponKeys[2:]
}

// weaponModel is one uploaded item model: a rigid .SMO or a skinned .AM1
// (bows, and most swords: item.res ModelName).
type weaponModel struct {
	rigid   *rendering.RigidMesh
	skinned *rendering.SkinnedMesh
	// palette is the rest pose of a skinned item: identity per bone [PORT]. The
	// shipped weapon .AM3 files carry names only and the unit clip libraries
	// have no tracks for the item bones (single-bone swords are exact; the
	// 3/7-bone bows show their bind data, with only sub-unit seams).
	palette [][16]float32
}

// planes returns the draw planes at model (the unit matrix times the
// attachment bone matrix).
func (w *weaponModel) planes(name string, model mgl32.Mat4) []rendering.RenderPlane {
	if w == nil {
		return nil
	}
	if w.rigid != nil {
		return w.rigid.Planes(name, model)
	}
	return w.skinned.Planes(name, model, w.palette)
}

// appendPlanes is planes appended to out.
func (w *weaponModel) appendPlanes(out []rendering.RenderPlane, name string, model mgl32.Mat4) []rendering.RenderPlane {
	if w == nil {
		return out
	}
	if w.rigid != nil {
		return w.rigid.AppendPlanes(out, name, model)
	}
	return w.skinned.AppendPlanes(out, name, model, w.palette)
}

// weaponCache uploads each item model once per stage.
type weaponCache struct {
	e  *Engine
	ss *rendering.StaticStage
	m  map[string]*weaponModel
	// sh caches the #S / #V shadow meshes by unit model path
	// (render_actor_fx.go).
	sh map[string]*shadowAssets
}

// weaponsFor returns the weapon cache of the stage (replaced when the stage
// changes).
func (e *Engine) weaponsFor(ss *rendering.StaticStage) *weaponCache {
	if e.weapons == nil || e.weapons.ss != ss {
		e.weapons = &weaponCache{e: e, ss: ss, m: map[string]*weaponModel{}}
	}
	return e.weapons
}

// load returns the model of an item ModelName (.SMO or .AM1), nil if absent.
func (c *weaponCache) load(name string) *weaponModel {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "none") {
		return nil
	}
	key := strings.ToLower(name)
	if w, ok := c.m[key]; ok {
		return w
	}
	var w *weaponModel
	dev := c.ss.Scene.State.Device()
	switch strings.ToLower(path.Ext(name)) {
	case ".smo":
		if smo, _, err := resources.LoadSMO(c.e.FS, name); err == nil {
			w = &weaponModel{rigid: rendering.UploadRigidModel(dev, c.ss.Scene, smo, c.ss.ResolveTexture)}
		}
	case ".am1":
		if m, err := resources.LoadSkinnedModel(c.e.FS, name); err == nil {
			sm := rendering.UploadSkinnedModel(dev, c.ss.Scene, m, c.ss.ResolveTexture)
			pal := make([][16]float32, m.Mesh.Bones)
			for i := range pal {
				pal[i] = animation.Identity.Mat4()
			}
			w = &weaponModel{skinned: sm, palette: pal}
		}
	}
	c.m[key] = w
	return w
}

// attachedModel reports the attach bone and model name of an item, false if it
// is not drawn on a bone.
func attachedModel(it resources.ItemDef) (bone, model string, ok bool) {
	b, ok := itemAttachBone(it.AttachBoneName)
	if !ok {
		return "", "", false
	}
	name := strings.TrimSpace(it.Raw["modelname"])
	if name == "" {
		name = strings.TrimSpace(it.Raw["model"])
	}
	if name == "" || strings.EqualFold(name, "none") {
		return "", "", false
	}
	return b, name, true
}

// itemAttachBone resolves an item's AttachBoneName through the 10-entry bone
// table 0x9F7488 the item record stores the id of (0x5BA570, g7 Q2.17): a
// case-insensitive match, first entry wins; a name outside the table (NONE,
// "box04") is id 0 and never attached. The draw uses the table name of the id.
func itemAttachBone(name string) (string, bool) {
	return animation.AttachBoneNameByID(animation.AttachBoneID(name))
}

// prewarmWeaponModels uploads the weapon and shield models of every unit the
// mission can place (the scenario's unit codes plus the actor), so the first
// archer or swordsman does not decode and upload a mesh mid-game. The loader
// calls it in the 'gpu' step.
func (e *Engine) prewarmWeaponModels() error {
	pv := e.preview
	if pv == nil || pv.stage == nil {
		return nil
	}
	items, err := resources.LoadItems(e.FS)
	if err != nil || items == nil {
		return nil
	}
	units, err := resources.LoadUnits(e.FS)
	if err != nil {
		return nil
	}
	c := e.weaponsFor(pv.stage)
	seen := map[string]bool{}
	warm := func(code string) {
		def, ok := units.ByCode(strings.ToUpper(code))
		if !ok || seen[strings.ToUpper(code)] {
			return
		}
		seen[strings.ToUpper(code)] = true
		if it, ok := items.ByCode(def.Raw["srangeweaponid"]); ok { // the shot in flight, siege ammo included (shot_draw.go)
			c.load(shotFlightModel(it))
		}
		for _, key := range unitWeaponKeys {
			if it, ok := items.ByCode(def.Raw[key]); ok {
				if _, model, ok := attachedModel(it); ok {
					c.load(model)
				}
			}
		}
	}
	if pv.mission != nil {
		for _, a := range pv.mission.actors {
			warm(a.unit.Code)
		}
	}
	if pv.actor != nil {
		warm(pv.actor.unit.Code)
	}
	// Ammunition: the shot arrow drawn in the hand (hero_shot_swap.go) is
	// the ammo slot item's level 1 model (level 3 when loaded on a crossbow), and any ammo item can reach that slot
	// (spawn srangeweaponid, pick-ups, the inventory), so all of them load
	// here rather than on the first shot.
	for _, it := range items.Items {
		if !ui.IsAmmo(ui.ItemTypeID(it.ItemType)) {
			continue
		}
		for _, loaded := range [...]bool{false, true} { // nock and crossbow load models
			if model, _, ok := shotHandModel(it, loaded); ok {
				c.load(model)
			}
		}
		c.load(shotFlightModel(it)) // the projectile in flight (shot_draw.go)
	}
	return nil
}
