package platform

// NullRenderDevice is an in-memory, CGO-free RenderDevice used by unit tests
// and headless runs without a GPU. It tracks resource handles, draw calls, and
// state transitions deterministically.
type NullRenderDevice struct {
	nextID     uint32
	ActiveProg ProgramID
	ActiveFBO  FramebufferID
	BoundTex   [8]TextureID
	DrawCalls  int
	// Triangles is the running count of triangles drawn (TriangleCounter).
	Triangles    uint64
	ClearCalls   int
	LastClear    [4]float32
	StateChanges int
	// TextureUpdates counts UpdateTexture2D calls.
	TextureUpdates int
	// UploadBytes sums the vertex, index and level-0 texel bytes handed to
	// CreateMesh, UpdateMesh, CreateTexture2D and UpdateTexture2D (per-frame
	// GPU traffic in the play benchmarks); MeshUpdates counts UpdateMesh calls.
	UploadBytes int64
	MeshUpdates int
	// DrawTex records the texture bound on unit 0 at every DrawMeshRange.
	DrawTex []TextureID
	// UnbindOnUpload emulates the pre-fix GL device, whose Create/UpdateTexture2D
	// left unit 0 unbound behind a state cache that still believed otherwise.
	UnbindOnUpload bool
	LastStencil    StencilState
	// PolygonOffset records the last SetPolygonOffset call.
	PolygonOffsetOn     bool
	PolygonOffsetFactor float32
	PolygonOffsetUnits  float32
	// ClearDepth / ClearStencil are the values configured for Clear (reset
	// to 1.0 / 0 by NewNullRenderDevice); LastClearDepth/Stencil are the ones
	// in effect at the last Clear call that cleared them.
	ClearDepth       float32
	ClearStencil     int32
	LastClearDepth   float32
	LastClearStencil int32
	LastBlend        bool
	LastCull         CullMode
	LastDepthTst     bool
	LastDepthWrt     bool
	LastViewport     [4]int
	Programs         map[ProgramID][2]string
	Meshes           map[MeshID]int // mesh -> index count
	Textures         map[TextureID]TextureUpload
	// UniformBuffers holds the latest contents of each uniform buffer, and
	// BlockBindings the buffer bound to each (program, block) pair.
	UniformBuffers map[UniformBufferID][]byte
	BlockBindings  map[NullBlockKey]UniformBufferID
	// MipPoint records the last SetMipFilter(false) (zero value: linear).
	MipPoint bool
}

// NullBlockKey identifies a program's uniform block in NullRenderDevice.
type NullBlockKey struct {
	Prog  ProgramID
	Block string
}

// NewNullRenderDevice constructs a NullRenderDevice.
func NewNullRenderDevice() *NullRenderDevice {
	return &NullRenderDevice{
		ClearDepth: 1,
		Programs:   make(map[ProgramID][2]string),
		Meshes:     make(map[MeshID]int),
		Textures:   make(map[TextureID]TextureUpload),

		UniformBuffers: make(map[UniformBufferID][]byte),
		BlockBindings:  make(map[NullBlockKey]UniformBufferID),
	}
}

// Created is the cumulative number of GPU objects (programs, buffers, meshes,
// textures, targets) ever created; first-frame lazy loads show up as growth.
func (n *NullRenderDevice) Created() uint32 { return n.nextID }

func (n *NullRenderDevice) allocID() uint32 {
	n.nextID++
	return n.nextID
}

func (n *NullRenderDevice) CreateProgram(vertSrc, fragSrc string) (ProgramID, error) {
	id := ProgramID(n.allocID())
	n.Programs[id] = [2]string{vertSrc, fragSrc}
	return id, nil
}

func (n *NullRenderDevice) DeleteProgram(id ProgramID) {
	delete(n.Programs, id)
}

func (n *NullRenderDevice) UseProgram(id ProgramID) {
	n.ActiveProg = id
	n.StateChanges++
}

func (n *NullRenderDevice) SetUniformInt(ProgramID, string, int32)               {}
func (n *NullRenderDevice) SetUniformFloat(ProgramID, string, float32)           {}
func (n *NullRenderDevice) SetUniformVec2(ProgramID, string, [2]float32)         {}
func (n *NullRenderDevice) SetUniformVec3(ProgramID, string, [3]float32)         {}
func (n *NullRenderDevice) SetUniformVec4(ProgramID, string, [4]float32)         {}
func (n *NullRenderDevice) SetUniformMat4(ProgramID, string, [16]float32)        {}
func (n *NullRenderDevice) SetUniformMat4Array(ProgramID, string, [][16]float32) {}

func (n *NullRenderDevice) CreateUniformBuffer(size int) UniformBufferID {
	id := UniformBufferID(n.allocID())
	n.UniformBuffers[id] = make([]byte, size)
	return id
}

func (n *NullRenderDevice) UpdateUniformBuffer(id UniformBufferID, data []byte) {
	if buf, ok := n.UniformBuffers[id]; ok {
		copy(buf, data)
	}
}

func (n *NullRenderDevice) BindUniformBlock(prog ProgramID, block string, _ uint32, id UniformBufferID) {
	n.BlockBindings[NullBlockKey{Prog: prog, Block: block}] = id
}

func (n *NullRenderDevice) DeleteUniformBuffer(id UniformBufferID) {
	delete(n.UniformBuffers, id)
}

func (n *NullRenderDevice) CreateMesh(verts []byte, _ VertexLayout, indices []uint32, _ bool) MeshID {
	n.UploadBytes += int64(len(verts) + 4*len(indices))
	id := MeshID(n.allocID())
	n.Meshes[id] = len(indices)
	return id
}

func (n *NullRenderDevice) UpdateMesh(id MeshID, verts []byte, indices []uint32) {
	n.UploadBytes += int64(len(verts) + 4*len(indices))
	n.MeshUpdates++
	n.Meshes[id] = len(indices)
}

func (n *NullRenderDevice) DrawMesh(id MeshID) {
	if n.Meshes[id] > 0 {
		n.Triangles += uint64(n.Meshes[id] / 3)
		n.DrawCalls++
	}
}

func (n *NullRenderDevice) DrawMeshRange(_ MeshID, _, indexCount int) {
	if indexCount > 0 {
		n.Triangles += uint64(indexCount / 3)
		n.DrawCalls++
		n.DrawTex = append(n.DrawTex, n.BoundTex[0])
	}
}

func (n *NullRenderDevice) DeleteMesh(id MeshID) {
	delete(n.Meshes, id)
}

func (n *NullRenderDevice) CreateTexture2D(up TextureUpload) TextureID {
	if len(up.Mips) > 0 {
		n.UploadBytes += int64(len(up.Mips[0].Data))
	}
	id := TextureID(n.allocID())
	n.Textures[id] = up
	return id
}

// SupportsS3TC reports that the null device accepts compressed DXT uploads
// directly without needing a CPU-decompressed RGBA fallback.
func (n *NullRenderDevice) SupportsS3TC() bool { return true }

// UpdateTexture2D records the streamed level-0 pixels (TextureUpdates counts
// calls, Textures[id].Mips[0] holds the latest data).
func (n *NullRenderDevice) UpdateTexture2D(id TextureID, width, height int, rgba []byte) {
	up, ok := n.Textures[id]
	if !ok || width <= 0 || height <= 0 || len(rgba) < width*height*4 {
		return
	}
	up.Width, up.Height = width, height
	up.Mips = []TextureMip{{Width: width, Height: height, Data: append([]byte(nil), rgba[:width*height*4]...)}}
	n.Textures[id] = up
	n.TextureUpdates++
	n.UploadBytes += int64(width * height * 4)
	if n.UnbindOnUpload {
		n.BoundTex[0] = 0
	}
}

func (n *NullRenderDevice) BindTexture(unit int, id TextureID) {
	if unit >= 0 && unit < len(n.BoundTex) {
		n.BoundTex[unit] = id
		n.StateChanges++
	}
}

func (n *NullRenderDevice) DeleteTexture(id TextureID) {
	delete(n.Textures, id)
}

// SetMipFilter records the mip filter (MipPoint = !linear).
func (n *NullRenderDevice) SetMipFilter(linear bool) { n.MipPoint = !linear }

func (n *NullRenderDevice) CreateRenderTarget(width, height int, _ bool) (RenderTarget, error) {
	return RenderTarget{
		FBO:    FramebufferID(n.allocID()),
		Color:  TextureID(n.allocID()),
		Width:  width,
		Height: height,
	}, nil
}

func (n *NullRenderDevice) BindFramebuffer(id FramebufferID) {
	n.ActiveFBO = id
	n.StateChanges++
}

func (n *NullRenderDevice) DeleteRenderTarget(RenderTarget) {}

func (n *NullRenderDevice) ReadPixelsRGBA(_, _, width, height int) []byte {
	if width <= 0 || height <= 0 {
		return nil
	}
	out := make([]byte, width*height*4)
	r := byte(n.LastClear[0] * 255)
	g := byte(n.LastClear[1] * 255)
	b := byte(n.LastClear[2] * 255)
	a := byte(n.LastClear[3] * 255)
	for i := 0; i < width*height; i++ {
		out[i*4] = r
		out[i*4+1] = g
		out[i*4+2] = b
		out[i*4+3] = a
	}
	return out
}

func (n *NullRenderDevice) SetViewport(x, y, w, h int) {
	n.LastViewport = [4]int{x, y, w, h}
	n.StateChanges++
}

func (n *NullRenderDevice) Clear(color, depth, stencil bool, rgba [4]float32) {
	n.ClearCalls++
	if depth {
		n.LastClearDepth = n.ClearDepth
	}
	if stencil {
		n.LastClearStencil = n.ClearStencil
	}
	if color {
		n.LastClear = rgba
	}
}

func (n *NullRenderDevice) SetDepthState(test, write bool, _ CompareFunc) {
	n.LastDepthTst = test
	n.LastDepthWrt = write
	n.StateChanges++
}

func (n *NullRenderDevice) SetBlendState(enabled bool, _, _ BlendFactor) {
	n.LastBlend = enabled
	n.StateChanges++
}

func (n *NullRenderDevice) SetCullState(mode CullMode) {
	n.LastCull = mode
	n.StateChanges++
}

func (n *NullRenderDevice) SetColorMask(_, _, _, _ bool) {
	n.StateChanges++
}

func (n *NullRenderDevice) SetStencilState(st StencilState) {
	n.LastStencil = st
	n.StateChanges++
}

func (n *NullRenderDevice) SetPolygonOffset(enabled bool, factor, units float32) {
	n.PolygonOffsetOn = enabled
	n.PolygonOffsetFactor = factor
	n.PolygonOffsetUnits = units
	n.StateChanges++
}

func (n *NullRenderDevice) SetClearDepthStencil(depth float32, stencil int32) {
	n.ClearDepth = depth
	n.ClearStencil = stencil
}

// TrianglesDrawn is the running count of triangles drawn (TriangleCounter).
func (n *NullRenderDevice) TrianglesDrawn() uint64 { return n.Triangles }

// TriangleCounter is implemented by render devices that count the triangles
// they draw; the debug overlay's "Polygons Count:" is the per-frame delta
// (DAT_00A526BF, "Triangle per frame", 0x45D330).
type TriangleCounter interface {
	TrianglesDrawn() uint64
}
