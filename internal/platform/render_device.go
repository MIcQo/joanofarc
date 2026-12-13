package platform

// Resource handles issued by a RenderDevice. Zero means invalid / default.
type (
	ProgramID     uint32
	MeshID        uint32
	TextureID     uint32
	FramebufferID uint32
	// UniformBufferID names a uniform buffer object (std140 blocks such as
	// the skinning bone palette, S05 §3b).
	UniformBufferID uint32
)

// TextureFormat identifies pixel storage for CreateTexture2D.
type TextureFormat int

const (
	TexRGBA8 TextureFormat = iota
	TexDXT1
	TexDXT3
	TexDXT5
)

// TextureMip holds one mipmap level to upload to the GPU.
type TextureMip struct {
	Width  int
	Height int
	Data   []byte
}

// TextureUpload describes a 2D texture upload.
type TextureUpload struct {
	Width        int
	Height       int
	Format       TextureFormat
	Mips         []TextureMip
	ClampToEdge  bool
	Nearest      bool
	FallbackRGBA []byte // optional RGBA8 level-0 fallback if compressed upload is unavailable
}

// VertexAttr describes one float32 vertex attribute inside an interleaved VBO.
type VertexAttr struct {
	Location   uint32
	Components int32 // 1, 2, 3, or 4 float32s
	Offset     int   // byte offset inside vertex
}

// VertexLayout describes the stride and attributes of a mesh vertex buffer.
type VertexLayout struct {
	Stride int
	Attrs  []VertexAttr
}

// CullMode selects face culling.
type CullMode int

const (
	CullNone CullMode = iota
	CullBack
	CullFront
)

// CompareFunc selects depth or stencil comparison functions.
type CompareFunc int

const (
	CompareAlways CompareFunc = iota
	CompareLess
	CompareLessEqual
	CompareEqual
	CompareGreater
	CompareGreaterEqual
	CompareNotEqual
)

// BlendFactor selects standard alpha blending factors.
type BlendFactor int

const (
	BlendZero BlendFactor = iota
	BlendOne
	BlendSrcAlpha
	BlendOneMinusSrcAlpha
	BlendDstAlpha
	BlendOneMinusDstAlpha
	BlendDstColor
)

// StencilOp selects stencil buffer operations (used by z-pass shadow volumes, doc 06 §7).
type StencilOp int

const (
	StencilKeep StencilOp = iota
	StencilZero
	StencilReplace
	StencilIncr
	StencilDecr
	StencilIncrWrap
	StencilDecrWrap
)

// StencilState configures OpenGL stencil testing and operations.
type StencilState struct {
	Enabled   bool
	Func      CompareFunc
	Ref       int32
	FuncMask  uint32
	WriteMask uint32
	SFail     StencilOp
	DPFail    StencilOp
	DPPass    StencilOp
}

// RenderTarget pairs a FramebufferID with its color TextureID.
type RenderTarget struct {
	FBO    FramebufferID
	Color  TextureID
	Width  int
	Height int
}

// RenderDevice abstracts all OpenGL 3.3 GPU calls so internal/rendering remains
// pure Go with zero CGO dependencies (docs/07-go-architecture.md §3, §11).
type RenderDevice interface {
	// Shaders and uniforms
	CreateProgram(vertSrc, fragSrc string) (ProgramID, error)
	DeleteProgram(id ProgramID)
	UseProgram(id ProgramID)
	SetUniformInt(prog ProgramID, name string, v int32)
	SetUniformFloat(prog ProgramID, name string, v float32)
	SetUniformVec2(prog ProgramID, name string, v [2]float32)
	SetUniformVec3(prog ProgramID, name string, v [3]float32)
	SetUniformVec4(prog ProgramID, name string, v [4]float32)
	SetUniformMat4(prog ProgramID, name string, m [16]float32)
	SetUniformMat4Array(prog ProgramID, name string, mats [][16]float32)

	// Uniform buffers (GL 3.3 core UBOs; at least 16 KiB per block).
	CreateUniformBuffer(size int) UniformBufferID
	UpdateUniformBuffer(id UniformBufferID, data []byte)
	// BindUniformBlock attaches the program's uniform block to binding point
	// and binds buffer id there. A program without that block is ignored.
	BindUniformBlock(prog ProgramID, block string, binding uint32, id UniformBufferID)
	DeleteUniformBuffer(id UniformBufferID)

	// Meshes
	CreateMesh(verts []byte, layout VertexLayout, indices []uint32, dynamic bool) MeshID
	UpdateMesh(id MeshID, verts []byte, indices []uint32)
	DrawMesh(id MeshID)
	DrawMeshRange(id MeshID, firstIndex, indexCount int)
	DeleteMesh(id MeshID)

	// Textures
	CreateTexture2D(up TextureUpload) TextureID
	// UpdateTexture2D replaces level 0 of an RGBA8 texture created by
	// CreateTexture2D with width x height pixels (same size as the upload,
	// len(rgba) == width*height*4): the streaming path of the movie player.
	UpdateTexture2D(id TextureID, width, height int, rgba []byte)
	BindTexture(unit int, id TextureID)
	DeleteTexture(id TextureID)
	// SetMipFilter is the D3DTSS_MIPFILTER of every mipmapped, non-Nearest
	// texture (CONFIG +0x96 via 0x5FEC90): true = linear between levels
	// (trilinear), false = point (nearest level). Magnification and
	// minification stay linear. It applies to existing and later textures.
	SetMipFilter(linear bool)

	// Framebuffers and readback (water reflection, 512x256 save preview, captures)
	CreateRenderTarget(width, height int, withDepthStencil bool) (RenderTarget, error)
	BindFramebuffer(id FramebufferID)
	DeleteRenderTarget(rt RenderTarget)
	ReadPixelsRGBA(x, y, width, height int) []byte

	// Fixed-function / pipeline state
	SetViewport(x, y, width, height int)
	Clear(color, depth, stencil bool, rgba [4]float32)
	SetDepthState(test, write bool, fn CompareFunc)
	SetBlendState(enabled bool, src, dst BlendFactor)
	SetCullState(mode CullMode)
	SetColorMask(r, g, b, a bool)
	SetStencilState(st StencilState)
	// SetPolygonOffset enables GL_POLYGON_OFFSET_FILL with the given factor
	// (slope scale) and units (constant), the emulation of D3D8 ZBIAS
	// (ZBIAS 1 = factor -1, units -1; negative = toward the camera).
	// enabled=false restores the default (ghidra h7 section 4).
	SetPolygonOffset(enabled bool, factor, units float32)
	// SetClearDepthStencil sets the depth (default 1.0) and stencil (default
	// 0) values written by Clear (D3D8 Clear z 1.0 / stencil 0; the per-light
	// shadow pass clears stencil to 1, ghidra h7 section 1.1).
	SetClearDepthStencil(depth float32, stencil int32)
}
