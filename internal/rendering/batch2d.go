package rendering

import (
	"joanofarc/internal/platform"
)

const (
	// VirtualWidth and VirtualHeight define the original 1024x768 UI coordinate
	// space (doc 06 §8, S11).
	VirtualWidth  = 1024
	VirtualHeight = 768
)

// ViewportRect describes an OpenGL viewport rectangle in framebuffer pixels.
type ViewportRect struct {
	X, Y, W, H int
}

// VirtualViewport computes the viewport for the 1024x768 2D UI canvas.
//
// In parity mode (!widescreen), a 4:3 letterboxed/pillarboxed rectangle is
// centered inside (winW, winH). When widescreen is true, the full window is used.
func VirtualViewport(winW, winH int, widescreen bool) ViewportRect {
	if winW <= 0 || winH <= 0 {
		return ViewportRect{0, 0, VirtualWidth, VirtualHeight}
	}
	if widescreen {
		return ViewportRect{0, 0, winW, winH}
	}
	const targetAspect = float64(VirtualWidth) / float64(VirtualHeight)
	winAspect := float64(winW) / float64(winH)
	if winAspect > targetAspect {
		// Pillarbox left/right.
		h := winH
		w := int(float64(h)*targetAspect + 0.5)
		if w > winW {
			w = winW
		}
		return ViewportRect{X: (winW - w) / 2, Y: 0, W: w, H: h}
	}
	// Letterbox top/bottom.
	w := winW
	h := int(float64(w)/targetAspect + 0.5)
	if h > winH {
		h = winH
	}
	return ViewportRect{X: 0, Y: (winH - h) / 2, W: w, H: h}
}

var ui2DVertexLayout = platform.VertexLayout{
	Stride: 32, // pos(2) + uv(2) + rgba(4) = 8 float32s
	Attrs: []platform.VertexAttr{
		{Location: 0, Components: 2, Offset: 0},
		{Location: 1, Components: 2, Offset: 8},
		{Location: 2, Components: 4, Offset: 16},
	},
}

type quadRun struct {
	tex        platform.TextureID
	firstIndex int
	indexCount int
}

// Batch2D batches 2D sprites and colored rectangles in 1024x768 virtual canvas
// coordinates (doc 06 §3 "view2d render", §8).
type Batch2D struct {
	whiteTex platform.TextureID
	mesh     platform.MeshID

	verts   []float32
	indices []uint32
	runs    []quadRun
	vbytes  []byte // reused vertex upload buffer (the device copies it)
	// under is the index count queued before MarkUnderlay (-1: no mark);
	// underDone is set once FlushUnderlay drew those quads.
	under     int
	underDone bool
}

// NewBatch2D constructs a Batch2D with its own dynamic GPU mesh and 1x1 white texture.
func NewBatch2D(dev platform.RenderDevice) *Batch2D {
	return &Batch2D{
		whiteTex: CreateSolidTexture(dev, 255, 255, 255, 255),
		mesh:     dev.CreateMesh(nil, ui2DVertexLayout, nil, true),
		under:    -1,
	}
}

// Reset clears queued 2D quads for the next frame.
func (b *Batch2D) Reset() {
	b.verts = b.verts[:0]
	b.indices = b.indices[:0]
	b.runs = b.runs[:0]
	b.under, b.underDone = -1, false
}

// MarkUnderlay ends the 2-D underlay of the frame: the quads queued so far
// are the first 2-D pass, which the scene draws ahead of its sub views (the
// menus that render a camera between two 2-D passes, as the commanders page
// renders camera +0x155 between 0x725870 and 0x727740). Later quads start a
// new run and draw over the sub views.
func (b *Batch2D) MarkUnderlay() { b.under = len(b.indices) }

// HasUnderlay reports a MarkUnderlay this frame.
func (b *Batch2D) HasUnderlay() bool { return b.under >= 0 }

// FlushUnderlay draws the quads queued before MarkUnderlay; the next Flush
// draws only the rest.
func (b *Batch2D) FlushUnderlay(state *StateCache, shaders *ShaderCache, winW, winH int, widescreen bool) (int, error) {
	if b.under < 0 || b.underDone {
		return 0, nil
	}
	n, err := b.flushRuns(state, shaders, winW, winH, widescreen, 0, b.under)
	b.underDone = true
	return n, err
}

// DrawQuad queues a textured or solid rectangle in virtual 1024x768 pixel space
// (origin at top-left). Passing tex == 0 draws using the built-in 1x1 white texture.
func (b *Batch2D) DrawQuad(x, y, w, h, u0, v0, u1, v1 float32, color [4]float32, tex platform.TextureID) {
	if w <= 0 || h <= 0 {
		return
	}
	if tex == 0 {
		tex = b.whiteTex
	}
	firstIdx := len(b.indices)
	baseV := uint32(len(b.verts) / 8)
	b.verts = append(b.verts,
		x, y, u0, v0, color[0], color[1], color[2], color[3],
		x+w, y, u1, v0, color[0], color[1], color[2], color[3],
		x+w, y+h, u1, v1, color[0], color[1], color[2], color[3],
		x, y+h, u0, v1, color[0], color[1], color[2], color[3],
	)
	b.indices = append(b.indices, baseV, baseV+1, baseV+2, baseV, baseV+2, baseV+3)

	if n := len(b.runs); n > 0 && b.runs[n-1].tex == tex && firstIdx != b.under {
		b.runs[n-1].indexCount += 6
	} else {
		b.runs = append(b.runs, quadRun{
			tex:        tex,
			firstIndex: firstIdx,
			indexCount: 6,
		})
	}
}

// DrawQuadRot is DrawQuad with the source rectangle (u0,v0)-(u1,v1) turned
// rot90 quarter turns clockwise before it is mapped to the destination, so a
// sprite stored sideways in its atlas (INTERFAC.SET ROTATION = 1) can be drawn
// upright. rot90 is taken modulo 4.
func (b *Batch2D) DrawQuadRot(x, y, w, h, u0, v0, u1, v1 float32, rot90 int, color [4]float32, tex platform.TextureID) {
	rot90 = ((rot90 % 4) + 4) % 4
	if rot90 == 0 {
		b.DrawQuad(x, y, w, h, u0, v0, u1, v1, color, tex)
		return
	}
	if w <= 0 || h <= 0 {
		return
	}
	if tex == 0 {
		tex = b.whiteTex
	}
	// Source corners clockwise from top-left: TL, TR, BR, BL.
	c := [4][2]float32{{u0, v0}, {u1, v0}, {u1, v1}, {u0, v1}}
	// Rotating the image clockwise by one quarter moves the source's BL corner
	// to the destination's TL corner.
	d := [4][2]float32{}
	for i := range d {
		d[i] = c[(i+4-rot90)%4]
	}
	firstIdx := len(b.indices)
	baseV := uint32(len(b.verts) / 8)
	b.verts = append(b.verts,
		x, y, d[0][0], d[0][1], color[0], color[1], color[2], color[3],
		x+w, y, d[1][0], d[1][1], color[0], color[1], color[2], color[3],
		x+w, y+h, d[2][0], d[2][1], color[0], color[1], color[2], color[3],
		x, y+h, d[3][0], d[3][1], color[0], color[1], color[2], color[3],
	)
	b.indices = append(b.indices, baseV, baseV+1, baseV+2, baseV, baseV+2, baseV+3)
	if n := len(b.runs); n > 0 && b.runs[n-1].tex == tex && firstIdx != b.under {
		b.runs[n-1].indexCount += 6
	} else {
		b.runs = append(b.runs, quadRun{tex: tex, firstIndex: firstIdx, indexCount: 6})
	}
}

// DrawRect queues a solid-colored rectangle in virtual 1024x768 space.
func (b *Batch2D) DrawRect(x, y, w, h float32, color [4]float32) {
	b.DrawQuad(x, y, w, h, 0, 0, 1, 1, color, 0)
}

// QuadCount returns the number of queued quads waiting to flush.
func (b *Batch2D) QuadCount() int {
	return len(b.indices) / 6
}

// Flush uploads queued quads and draws them into the virtual 1024x768 viewport.
func (b *Batch2D) Flush(state *StateCache, shaders *ShaderCache, winW, winH int, widescreen bool) (int, error) {
	from := 0
	if b.underDone {
		from = b.under
	}
	n, err := b.flushRuns(state, shaders, winW, winH, widescreen, from, len(b.indices))
	if err == nil {
		b.Reset()
	}
	return n, err
}

// flushRuns uploads the queue and draws the runs that start in [from, to).
func (b *Batch2D) flushRuns(state *StateCache, shaders *ShaderCache, winW, winH int, widescreen bool, from, to int) (int, error) {
	if len(b.indices) == 0 || from >= to {
		return 0, nil
	}
	prog, err := shaders.Get(ShaderKey{Kind: ShaderUI2D})
	if err != nil {
		return 0, err
	}
	dev := state.Device()
	vp := VirtualViewport(winW, winH, widescreen)
	state.SetViewport(vp.X, vp.Y, vp.W, vp.H)
	state.SetDepthState(false, false, platform.CompareAlways)
	state.SetCullState(platform.CullNone)
	state.SetBlendState(true, platform.BlendSrcAlpha, platform.BlendOneMinusSrcAlpha)
	state.SetColorMask(true, true, true, true)
	state.SetStencilState(platform.StencilState{Enabled: false})
	state.UseProgram(prog)
	dev.SetUniformVec2(prog, "uCanvasSize", [2]float32{VirtualWidth, VirtualHeight})
	dev.SetUniformInt(prog, "uTex0", 0)

	b.vbytes = appendFloatBytes(b.vbytes[:0], b.verts)
	dev.UpdateMesh(b.mesh, b.vbytes, b.indices)
	draws := 0
	for _, run := range b.runs {
		if run.firstIndex < from || run.firstIndex >= to {
			continue
		}
		state.BindTexture(0, run.tex)
		dev.DrawMeshRange(b.mesh, run.firstIndex, run.indexCount)
		draws++
	}
	return draws, nil
}

// flushCanvas draws the queued quads into the viewport vp with a canvas of
// the given size, program key and blend factors (the lens flare pass).
func (b *Batch2D) flushCanvas(state *StateCache, shaders *ShaderCache, vp ViewportRect, canvas [2]float32, key ShaderKey, src, dst platform.BlendFactor) (int, error) {
	if len(b.indices) == 0 {
		return 0, nil
	}
	prog, err := shaders.Get(key)
	if err != nil {
		return 0, err
	}
	dev := state.Device()
	state.SetViewport(vp.X, vp.Y, vp.W, vp.H)
	state.SetDepthState(false, false, platform.CompareAlways)
	state.SetCullState(platform.CullNone)
	state.SetBlendState(true, src, dst)
	state.SetColorMask(true, true, true, true)
	state.SetStencilState(platform.StencilState{Enabled: false})
	state.UseProgram(prog)
	dev.SetUniformVec2(prog, "uCanvasSize", canvas)
	dev.SetUniformInt(prog, "uTex0", 0)
	b.vbytes = appendFloatBytes(b.vbytes[:0], b.verts)
	dev.UpdateMesh(b.mesh, b.vbytes, b.indices)
	draws := 0
	for _, run := range b.runs {
		state.BindTexture(0, run.tex)
		dev.DrawMeshRange(b.mesh, run.firstIndex, run.indexCount)
		draws++
	}
	b.Reset()
	return draws, nil
}

// Destroy releases GPU resources owned by Batch2D.
func (b *Batch2D) Destroy(dev platform.RenderDevice) {
	if b == nil {
		return
	}
	if b.mesh != 0 {
		dev.DeleteMesh(b.mesh)
		b.mesh = 0
	}
	if b.whiteTex != 0 {
		dev.DeleteTexture(b.whiteTex)
		b.whiteTex = 0
	}
}
