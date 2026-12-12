package engine

import (
	"encoding/binary"
	"math"
	"os"
	"path"
	"strconv"
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/format/mesh"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// Morph-animated class 6 decorations (i39 2.4 / 2.7, i47 section 8): a
// decoration model with a sibling .MDA (morph targets, loader 0x5C6820) and
// an anim\<model>.MA (weight curves, loader 0x5CAE80) is merged into its
// sector's morph actor, whose morph object is stepped on every draw
// (0x5C8960) with the .MA weights applied by the instant weighted set
// (0x5C9120, through 0x5CB3D0 with looping). The port keeps one morph and one
// dynamic mesh per model object, shared by every instance of the model: all
// instances run on the same clock [H: the original's per-sector merge starts
// each sector's .MA at the sector actor's creation; all are created at the
// stage load, so the phases agree].

// Stage objects of any other class get the morphs of the STD.SET MORPH
// table (i49 2): the model resource loader 0x4B18D0 lists the rows whose
// MODEL_NAME is the model's name, 0x4B0F40 loads <model dir>\<MORPH_FILE>.MDA
// (0x5C6820) and ANIM\<MORPH_ANIM>.MA (0x5CAE80) into the row, and the item
// actor builder 0x42F210 copies each into the actor (0x5AE0C0 -> 0x5C7370:
// the .MA restarts at the actor's creation, looping). Shipped rows:
// english_flag -> eng_flag, french_flag -> Fre_flag (the stage flags of S2,
// S3, S4, S5 and S6). [C: 0x4B18D0 l.90-113] The row is matched on the SMO file name (the
// model code of a stage object is its file name in the shipped data).

// decorMorph is one morphing SMO object.
type decorMorph struct {
	m     *animation.Morph
	verts []float32 // SMO object vertices, StandardVertexLayout floats
	vmap  []int     // morph vertex -> SMO vertex
	idx   []uint32
	mesh  platform.MeshID
	buf   []byte
}

// setupDecorMorphs swaps the static meshes of morph-animated decoration
// props for shared dynamic meshes (once, after the stage bake).
func (wo *worldObjects) setupDecorMorphs() {
	ss := wo.pv.stage
	if ss == nil || ss.Scene == nil || ss.Stage == nil || wo.e == nil || wo.e.FS == nil {
		return
	}
	model := wo.e.stagePropModel()
	rows := wo.e.morphRows()
	byKey := map[string][]*decorMorph{}
	dev := ss.Scene.State.Device()
	for _, sec := range ss.Scene.Sectors {
		for i := 0; i < len(sec.Planes); {
			p := &sec.Planes[i]
			if p.Prop <= 0 || int(p.Prop) > len(ss.Stage.Props) {
				i++
				continue
			}
			decor := p.Decor
			// The planes of one prop are consecutive, one per non-empty object.
			j := i
			for j < len(sec.Planes) && sec.Planes[j].Prop == p.Prop {
				j++
			}
			prop := ss.Stage.Props[p.Prop-1]
			file, dir := prop.ObjectFile, path.Join("item", strings.ReplaceAll(prop.Path, "\\", "/"))
			if model != nil {
				if f, d := model(prop); f != "" {
					file, dir = f, d
				}
			}
			row, hasRow := rows[strings.ToLower(strings.TrimSuffix(path.Base(strings.ReplaceAll(file, "\\", "/")), path.Ext(file)))]
			if !decor && !hasRow {
				i = j
				continue
			}
			key := strings.ToLower(dir + "|" + file)
			objs, ok := byKey[key]
			if !ok {
				src := morphSource{}
				if !decor {
					src = morphSource{mda: row.MorphFile, ma: row.MorphAnim}
				}
				objs = wo.loadDecorMorph(file, dir, src, dev)
				byKey[key] = objs
				for _, o := range objs {
					if o != nil {
						wo.morphs = append(wo.morphs, o)
					}
				}
			}
			for k := i; k < j && k-i < len(objs); k++ {
				if o := objs[k-i]; o != nil {
					sec.Planes[k].Mesh = o.mesh
				}
			}
			i = j
		}
	}
	// Developer hook (no original counterpart): JOA_MORPH_MS starts the
	// preview's morph clock there, so -capture frames show other poses.
	if v, err := strconv.Atoi(os.Getenv("JOA_MORPH_MS")); err == nil && v > 0 {
		wo.morphMs = float64(v)
	}
	if len(wo.morphs) > 0 && wo.e.Logger != nil {
		wo.e.Logger.Debug("decoration morphs", "objects", len(wo.morphs), "models", len(byKey))
	}
}

// morphSource names the .MDA and .MA of a morph model; empty names are the
// model's own (class 6 decorations: <model>.MDA, anim\<model>.MA).
type morphSource struct{ mda, ma string }

// morphRows indexes the STD.SET MORPH rows by lower-case model name (nil
// without data). 0x4B18D0 keeps every matching row; one row per model is
// the same for the shipped data, where no model has two (resources
// TestMorphRowsOnePerModel).
func (e *Engine) morphRows() map[string]resources.MorphRow {
	if e == nil || e.FS == nil {
		return nil
	}
	std, err := resources.LoadSTDSet(e.FS)
	if err != nil {
		return nil
	}
	out := map[string]resources.MorphRow{}
	for _, r := range std.Morph {
		k := strings.ToLower(strings.TrimSpace(r.ModelName))
		if _, dup := out[k]; !dup && k != "" {
			out[k] = r
		}
	}
	return out
}

// loadDecorMorph returns, per non-empty SMO object of file, its morph (nil
// for an object without morph vertices); nil when the model has no .MDA or
// .MA.
func (wo *worldObjects) loadDecorMorph(file, dir string, src morphSource, dev platform.RenderDevice) []*decorMorph {
	fs := wo.e.FS
	smo, smoPath, err := resources.LoadSMO(fs, file, dir)
	if err != nil {
		return nil
	}
	base := strings.TrimSuffix(smoPath, path.Ext(smoPath))
	mdaPath := base + ".MDA"
	maPath := path.Join(path.Dir(smoPath), "anim", path.Base(base)+".MA")
	if src.mda != "" {
		mdaPath = path.Join(path.Dir(smoPath), strings.TrimSpace(src.mda)+".MDA")
	}
	if src.ma != "" {
		maPath = path.Join(path.Dir(smoPath), "anim", strings.TrimSpace(src.ma)+".MA")
	}
	mb, err := fs.ReadFile(mdaPath)
	if err != nil {
		return nil
	}
	mda, err := mesh.ParseMDA(mb)
	if err != nil {
		return nil
	}
	ab, err := fs.ReadFile(maPath)
	if err != nil {
		return nil
	}
	ma, err := mesh.ParseMA(ab, mda)
	if err != nil {
		return nil
	}
	anim := decorMorphAnim(mda, ma)
	var out []*decorMorph
	for oi, obj := range smo.Objects {
		if len(obj.Vertices) == 0 || len(obj.Triangles) == 0 {
			continue
		}
		if oi >= len(mda.Objects) || len(mda.Objects[oi].Base) == 0 {
			out = append(out, nil)
			continue
		}
		dm := &decorMorph{}
		for _, v := range obj.Vertices {
			dm.verts = append(dm.verts, v.Position[0], v.Position[1], v.Position[2],
				v.Normal[0], v.Normal[1], v.Normal[2], v.UV[0], v.UV[1], 1, 1, 1, 1)
		}
		for _, x := range obj.Triangles {
			dm.idx = append(dm.idx, uint32(x))
		}
		dm.m, dm.vmap = decorObjectMorph(mda, oi, len(obj.Vertices))
		dm.m.MA = anim
		dm.mesh = dev.CreateMesh(nil, rendering.StandardVertexLayout, nil, true)
		wo.pv.stage.Scene.TrackMesh(dm.mesh)
		dm.write(dev)
		out = append(out, dm)
	}
	return out
}

// decorObjectMorph builds the morph of MDA object oi: the morph vertices are
// the object's base list (+0x14 index into the SMO vertices); each frame's
// vertices are matched to them by that index (absent ones keep the base and
// a zero delta).
func decorObjectMorph(mda *mesh.MDA, oi, nVerts int) (*animation.Morph, []int) {
	o := mda.Objects[oi]
	at := map[int32]int{}
	var vmap []int
	base := make([][3]float32, len(o.Base))
	baseN := make([][3]float32, len(o.Base))
	for k, v := range o.Base {
		at[v.Index] = k
		base[k], baseN[k] = v.Pos, v.Normal
		vmap = append(vmap, int(v.Index))
	}
	frames := make([]animation.MorphFrame, len(mda.Frames))
	for f := range mda.Frames {
		fr := &frames[f]
		fr.Pos = append([][3]float32(nil), base...)
		fr.Normal = append([][3]float32(nil), baseN...)
		fr.DPos = make([][3]float32, len(base))
		fr.DNormal = make([][3]float32, len(base))
		if oi >= len(mda.Frames[f].Objects) {
			continue
		}
		for _, v := range mda.Frames[f].Objects[oi] {
			if k, ok := at[v.Index]; ok {
				fr.Pos[k], fr.Normal[k], fr.DPos[k], fr.DNormal[k] = v.Pos, v.Normal, v.V3, v.V4
			}
		}
	}
	for i, v := range vmap {
		if v < 0 || v >= nVerts {
			vmap[i] = -1
		}
	}
	return animation.NewMorph(base, baseN, frames), vmap
}

// decorMorphAnim converts the .MA tracks to the morph weight curves: track
// of frame name n goes to MDA frame index n - 1 (0x5CAE80).
func decorMorphAnim(mda *mesh.MDA, ma *mesh.MA) *animation.MorphAnim {
	a := &animation.MorphAnim{Duration: ma.DurationMs, Tracks: make([][]animation.MorphKey, len(mda.Frames))}
	for _, tr := range ma.Tracks {
		f := mda.FrameIndex(tr.Frame) - 1
		if f < 0 {
			continue
		}
		for _, k := range tr.Keys {
			a.Tracks[f] = append(a.Tracks[f], animation.MorphKey{T: k.TimeMs, W: k.Weight})
		}
	}
	return a
}

// write copies the morph's current positions and normals into the vertex
// array (unskinned write-out: normalized normal) and uploads it.
func (dm *decorMorph) write(dev platform.RenderDevice) {
	for k, v := range dm.vmap {
		if v < 0 {
			continue
		}
		o := v * 12
		n := animation.MorphNormal(dm.m.CurN[k])
		copy(dm.verts[o:o+3], dm.m.Cur[k][:])
		copy(dm.verts[o+3:o+6], n[:])
	}
	dm.buf = dm.buf[:0]
	for _, f := range dm.verts {
		dm.buf = binary.LittleEndian.AppendUint32(dm.buf, math.Float32bits(f))
	}
	dev.UpdateMesh(dm.mesh, dm.buf, dm.idx)
}

// stepDecorMorphs is the per-draw stepper 0x5C8960 of every decoration
// morph at game clock now; meshes are rewritten only when the morph changed.
func (wo *worldObjects) stepDecorMorphs(now uint32) {
	if len(wo.morphs) == 0 {
		return
	}
	dev := wo.pv.stage.Scene.State.Device()
	for _, dm := range wo.morphs {
		if dm.m.Step(now) {
			dm.write(dev)
		}
	}
}
