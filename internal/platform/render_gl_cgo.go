//go:build cgo

package platform

import (
	"fmt"
	"math"
	"strings"
	"unsafe"

	"github.com/go-gl/gl/v3.3-core/gl"
)

// OpenGL S3TC compressed texture format constants (GL_EXT_texture_compression_s3tc).
const (
	glCompressedRGBAS3TCDXT1 uint32 = 0x83F1
	glCompressedRGBAS3TCDXT3 uint32 = 0x83F2
	glCompressedRGBAS3TCDXT5 uint32 = 0x83F3
)

type glMesh struct {
	vao        uint32
	vbo        uint32
	ebo        uint32
	indexCount int32
	dynamic    bool
}

type glRenderTarget struct {
	fbo   uint32
	color uint32
	rbo   uint32
}

type glDevice struct {
	tris     uint64 // TrianglesDrawn: running count of drawn triangles
	hasS3TC  bool
	meshes   map[MeshID]*glMesh
	targets  map[FramebufferID]*glRenderTarget
	uniforms map[ProgramID]map[string]*glUniform
	curProg  ProgramID                       // the program of the last UseProgram
	blocks   map[ProgramID]map[string]uint32 // uniform block index, or gl.INVALID_INDEX
	uboSize  map[UniformBufferID]int         // CreateUniformBuffer sizes (orphaning)

	clearSet     bool
	clearDepth   float32
	clearStencil int32

	// mipPoint is SetMipFilter(false); mipTex lists the textures whose
	// minification filter follows it (mipmapped, not Nearest).
	mipPoint bool
	mipTex   map[TextureID]struct{}
}

// glMinFilter is the minification filter of a mipmapped texture for the
// D3D mip filter: point -> nearest level, linear -> blend of two levels.
func glMinFilter(mipPoint bool) int32 {
	if mipPoint {
		return gl.LINEAR_MIPMAP_NEAREST
	}
	return gl.LINEAR_MIPMAP_LINEAR
}

func newGLDevice() *glDevice {
	d := &glDevice{
		meshes:   make(map[MeshID]*glMesh),
		targets:  make(map[FramebufferID]*glRenderTarget),
		uniforms: make(map[ProgramID]map[string]*glUniform),
		blocks:   make(map[ProgramID]map[string]uint32),
		uboSize:  make(map[UniformBufferID]int),
		mipTex:   make(map[TextureID]struct{}),
	}
	var numExt int32
	gl.GetIntegerv(gl.NUM_EXTENSIONS, &numExt)
	for i := int32(0); i < numExt; i++ {
		ext := gl.GoStr(gl.GetStringi(gl.EXTENSIONS, uint32(i)))
		if strings.Contains(ext, "texture_compression_s3tc") {
			d.hasS3TC = true
			break
		}
	}
	return d
}

func compileGLShader(src string, shaderType uint32) (uint32, error) {
	sh := gl.CreateShader(shaderType)
	csrc, free := gl.Strs(src + "\x00")
	gl.ShaderSource(sh, 1, csrc, nil)
	free()
	gl.CompileShader(sh)

	var status int32
	gl.GetShaderiv(sh, gl.COMPILE_STATUS, &status)
	if status == gl.FALSE {
		var logLen int32
		gl.GetShaderiv(sh, gl.INFO_LOG_LENGTH, &logLen)
		msg := strings.Repeat("\x00", int(logLen+1))
		gl.GetShaderInfoLog(sh, logLen, nil, gl.Str(msg))
		gl.DeleteShader(sh)
		return 0, fmt.Errorf("platform/gl: compile shader: %s", strings.TrimRight(msg, "\x00"))
	}
	return sh, nil
}

func (d *glDevice) CreateProgram(vertSrc, fragSrc string) (ProgramID, error) {
	vs, err := compileGLShader(vertSrc, gl.VERTEX_SHADER)
	if err != nil {
		return 0, err
	}
	defer gl.DeleteShader(vs)

	fs, err := compileGLShader(fragSrc, gl.FRAGMENT_SHADER)
	if err != nil {
		return 0, err
	}
	defer gl.DeleteShader(fs)

	prog := gl.CreateProgram()
	gl.AttachShader(prog, vs)
	gl.AttachShader(prog, fs)
	gl.LinkProgram(prog)

	var status int32
	gl.GetProgramiv(prog, gl.LINK_STATUS, &status)
	if status == gl.FALSE {
		var logLen int32
		gl.GetProgramiv(prog, gl.INFO_LOG_LENGTH, &logLen)
		msg := strings.Repeat("\x00", int(logLen+1))
		gl.GetProgramInfoLog(prog, logLen, nil, gl.Str(msg))
		gl.DeleteProgram(prog)
		return 0, fmt.Errorf("platform/gl: link program: %s", strings.TrimRight(msg, "\x00"))
	}
	id := ProgramID(prog)
	d.uniforms[id] = make(map[string]*glUniform)
	return id, nil
}

func (d *glDevice) DeleteProgram(id ProgramID) {
	if id == 0 {
		return
	}
	delete(d.uniforms, id)
	delete(d.blocks, id)
	if d.curProg == id {
		d.curProg = 0
	}
	gl.DeleteProgram(uint32(id))
}

func (d *glDevice) UseProgram(id ProgramID) {
	gl.UseProgram(uint32(id))
	d.curProg = id
}

// glUniform is a uniform location with the last value written to it. Uniform
// values are program state that survives UseProgram switches, so a setter
// whose value equals the cached one skips the GL call (every plane re-sends
// the frame's camera and light uniforms; each glUniform is a cgo call).
type glUniform struct {
	loc  int32
	set  bool
	n    int
	bits [16]uint32
}

func (d *glDevice) uniform(prog ProgramID, name string) *glUniform {
	m := d.uniforms[prog]
	if m == nil {
		m = make(map[string]*glUniform)
		d.uniforms[prog] = m
	}
	if u, ok := m[name]; ok {
		return u
	}
	u := &glUniform{loc: gl.GetUniformLocation(uint32(prog), gl.Str(name+"\x00"))}
	m[name] = u
	return u
}

// stale reports whether u (of prog) must be written with v, and records v as
// the program's value. glUniform* writes the bound program: a write while
// another program is bound drops that program's cache instead.
func (d *glDevice) stale(prog ProgramID, u *glUniform, v []float32) bool {
	if prog != d.curProg {
		for _, o := range d.uniforms[d.curProg] {
			o.set = false
		}
		u.set = false
		return true
	}
	if u.set && u.n == len(v) {
		same := true
		for i, f := range v {
			if math.Float32bits(f) != u.bits[i] {
				same = false
				break
			}
		}
		if same {
			return false
		}
	}
	u.set, u.n = true, len(v)
	for i, f := range v {
		u.bits[i] = math.Float32bits(f)
	}
	return true
}

func (d *glDevice) SetUniformInt(prog ProgramID, name string, v int32) {
	if u := d.uniform(prog, name); u.loc >= 0 && d.stale(prog, u, []float32{math.Float32frombits(uint32(v))}) {
		gl.Uniform1i(u.loc, v)
	}
}

func (d *glDevice) SetUniformFloat(prog ProgramID, name string, v float32) {
	if u := d.uniform(prog, name); u.loc >= 0 && d.stale(prog, u, []float32{v}) {
		gl.Uniform1f(u.loc, v)
	}
}

func (d *glDevice) SetUniformVec2(prog ProgramID, name string, v [2]float32) {
	if u := d.uniform(prog, name); u.loc >= 0 && d.stale(prog, u, v[:]) {
		gl.Uniform2f(u.loc, v[0], v[1])
	}
}

func (d *glDevice) SetUniformVec3(prog ProgramID, name string, v [3]float32) {
	if u := d.uniform(prog, name); u.loc >= 0 && d.stale(prog, u, v[:]) {
		gl.Uniform3f(u.loc, v[0], v[1], v[2])
	}
}

func (d *glDevice) SetUniformVec4(prog ProgramID, name string, v [4]float32) {
	if u := d.uniform(prog, name); u.loc >= 0 && d.stale(prog, u, v[:]) {
		gl.Uniform4f(u.loc, v[0], v[1], v[2], v[3])
	}
}

func (d *glDevice) SetUniformMat4(prog ProgramID, name string, m [16]float32) {
	if u := d.uniform(prog, name); u.loc >= 0 && d.stale(prog, u, m[:]) {
		gl.UniformMatrix4fv(u.loc, 1, false, &m[0])
	}
}

func (d *glDevice) SetUniformMat4Array(prog ProgramID, name string, mats [][16]float32) {
	if len(mats) == 0 {
		return
	}
	if u := d.uniform(prog, name); u.loc >= 0 {
		if prog != d.curProg {
			for _, o := range d.uniforms[d.curProg] {
				o.set = false
			}
		}
		u.set = false // arrays are not cached
		gl.UniformMatrix4fv(u.loc, int32(len(mats)), false, &mats[0][0])
	}
}

func (d *glDevice) CreateUniformBuffer(size int) UniformBufferID {
	var ubo uint32
	gl.GenBuffers(1, &ubo)
	gl.BindBuffer(gl.UNIFORM_BUFFER, ubo)
	gl.BufferData(gl.UNIFORM_BUFFER, size, nil, gl.DYNAMIC_DRAW)
	gl.BindBuffer(gl.UNIFORM_BUFFER, 0)
	d.uboSize[UniformBufferID(ubo)] = size
	return UniformBufferID(ubo)
}

func (d *glDevice) UpdateUniformBuffer(id UniformBufferID, data []byte) {
	if id == 0 || len(data) == 0 {
		return
	}
	gl.BindBuffer(gl.UNIFORM_BUFFER, uint32(id))
	// Orphan the store first: a buffer an earlier draw of the frame still
	// reads is then never rewritten in place. [PORT] Without it, on macOS, the
	// pixels of an on-screen unit depended on whether an off-screen skinned
	// draw preceded it (seen in captures; the driver mechanism is inferred).
	if n := d.uboSize[id]; n >= len(data) {
		gl.BufferData(gl.UNIFORM_BUFFER, n, nil, gl.DYNAMIC_DRAW)
	}
	gl.BufferSubData(gl.UNIFORM_BUFFER, 0, len(data), gl.Ptr(data))
	gl.BindBuffer(gl.UNIFORM_BUFFER, 0)
}

func (d *glDevice) BindUniformBlock(prog ProgramID, block string, binding uint32, id UniformBufferID) {
	m := d.blocks[prog]
	if m == nil {
		m = make(map[string]uint32)
		d.blocks[prog] = m
	}
	idx, ok := m[block]
	if !ok {
		idx = gl.GetUniformBlockIndex(uint32(prog), gl.Str(block+"\x00"))
		if idx != gl.INVALID_INDEX {
			gl.UniformBlockBinding(uint32(prog), idx, binding)
		}
		m[block] = idx
	}
	if idx == gl.INVALID_INDEX {
		return
	}
	gl.BindBufferBase(gl.UNIFORM_BUFFER, binding, uint32(id))
}

func (d *glDevice) DeleteUniformBuffer(id UniformBufferID) {
	if id == 0 {
		return
	}
	ubo := uint32(id)
	gl.DeleteBuffers(1, &ubo)
	delete(d.uboSize, id)
}

func (d *glDevice) CreateMesh(verts []byte, layout VertexLayout, indices []uint32, dynamic bool) MeshID {
	var vao, vbo, ebo uint32
	gl.GenVertexArrays(1, &vao)
	gl.GenBuffers(1, &vbo)
	gl.GenBuffers(1, &ebo)

	usage := uint32(gl.STATIC_DRAW)
	if dynamic {
		usage = gl.DYNAMIC_DRAW
	}

	gl.BindVertexArray(vao)
	gl.BindBuffer(gl.ARRAY_BUFFER, vbo)
	if len(verts) > 0 {
		gl.BufferData(gl.ARRAY_BUFFER, len(verts), gl.Ptr(verts), usage)
	} else {
		gl.BufferData(gl.ARRAY_BUFFER, 0, nil, usage)
	}

	gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, ebo)
	if len(indices) > 0 {
		gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, len(indices)*4, gl.Ptr(indices), usage)
	} else {
		gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, 0, nil, usage)
	}

	for _, attr := range layout.Attrs {
		gl.EnableVertexAttribArray(attr.Location)
		gl.VertexAttribPointerWithOffset(attr.Location, attr.Components, gl.FLOAT, false, int32(layout.Stride), uintptr(attr.Offset))
	}
	gl.BindVertexArray(0)

	id := MeshID(vao)
	d.meshes[id] = &glMesh{
		vao:        vao,
		vbo:        vbo,
		ebo:        ebo,
		indexCount: int32(len(indices)),
		dynamic:    dynamic,
	}
	return id
}

func (d *glDevice) UpdateMesh(id MeshID, verts []byte, indices []uint32) {
	m := d.meshes[id]
	if m == nil {
		return
	}
	usage := uint32(gl.STATIC_DRAW)
	if m.dynamic {
		usage = gl.DYNAMIC_DRAW
	}
	gl.BindVertexArray(m.vao)
	gl.BindBuffer(gl.ARRAY_BUFFER, m.vbo)
	if len(verts) > 0 {
		gl.BufferData(gl.ARRAY_BUFFER, len(verts), gl.Ptr(verts), usage)
	}
	gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, m.ebo)
	if len(indices) > 0 {
		gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, len(indices)*4, gl.Ptr(indices), usage)
	}
	m.indexCount = int32(len(indices))
	gl.BindVertexArray(0)
}

func (d *glDevice) DrawMesh(id MeshID) {
	m := d.meshes[id]
	if m == nil || m.indexCount == 0 {
		return
	}
	d.tris += uint64(m.indexCount / 3)
	gl.BindVertexArray(m.vao)
	gl.DrawElements(gl.TRIANGLES, m.indexCount, gl.UNSIGNED_INT, nil)
	gl.BindVertexArray(0)
}

func (d *glDevice) DrawMeshRange(id MeshID, firstIndex, indexCount int) {
	m := d.meshes[id]
	if m == nil || indexCount <= 0 {
		return
	}
	d.tris += uint64(indexCount / 3)
	gl.BindVertexArray(m.vao)
	gl.DrawElementsWithOffset(gl.TRIANGLES, int32(indexCount), gl.UNSIGNED_INT, uintptr(firstIndex*4))
	gl.BindVertexArray(0)
}

// TrianglesDrawn is the running count of triangles submitted (TriangleCounter).
func (d *glDevice) TrianglesDrawn() uint64 { return d.tris }

func (d *glDevice) DeleteMesh(id MeshID) {
	m := d.meshes[id]
	if m == nil {
		return
	}
	delete(d.meshes, id)
	gl.DeleteBuffers(1, &m.ebo)
	gl.DeleteBuffers(1, &m.vbo)
	gl.DeleteVertexArrays(1, &m.vao)
}

func (d *glDevice) CreateTexture2D(up TextureUpload) TextureID {
	// Restore the caller's binding afterwards: rendering.StateCache remembers
	// what it bound, so a stray unbind here desyncs it (the movie bug).
	var prev int32
	gl.GetIntegerv(gl.TEXTURE_BINDING_2D, &prev)
	defer gl.BindTexture(gl.TEXTURE_2D, uint32(prev))
	var tex uint32
	gl.GenTextures(1, &tex)
	gl.BindTexture(gl.TEXTURE_2D, tex)

	wrap := int32(gl.REPEAT)
	if up.ClampToEdge {
		wrap = gl.CLAMP_TO_EDGE
	}
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, wrap)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, wrap)

	useMips := len(up.Mips) > 1
	if up.Nearest {
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	} else if useMips {
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, glMinFilter(d.mipPoint))
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
		d.mipTex[TextureID(tex)] = struct{}{}
	} else {
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	}

	var s3tcFmt uint32
	switch up.Format {
	case TexDXT1:
		s3tcFmt = glCompressedRGBAS3TCDXT1
	case TexDXT3:
		s3tcFmt = glCompressedRGBAS3TCDXT3
	case TexDXT5:
		s3tcFmt = glCompressedRGBAS3TCDXT5
	}

	if s3tcFmt != 0 && d.hasS3TC && len(up.Mips) > 0 {
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAX_LEVEL, int32(len(up.Mips)-1))
		for lvl, mip := range up.Mips {
			if len(mip.Data) == 0 {
				continue
			}
			gl.CompressedTexImage2D(gl.TEXTURE_2D, int32(lvl), s3tcFmt, int32(mip.Width), int32(mip.Height), 0, int32(len(mip.Data)), gl.Ptr(mip.Data))
		}
	} else if s3tcFmt != 0 && len(up.FallbackRGBA) > 0 {
		gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, int32(up.Width), int32(up.Height), 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(up.FallbackRGBA))
		gl.GenerateMipmap(gl.TEXTURE_2D)
	} else if len(up.Mips) > 0 {
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAX_LEVEL, int32(len(up.Mips)-1))
		for lvl, mip := range up.Mips {
			if len(mip.Data) == 0 {
				continue
			}
			gl.TexImage2D(gl.TEXTURE_2D, int32(lvl), gl.RGBA8, int32(mip.Width), int32(mip.Height), 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(mip.Data))
		}
	}

	return TextureID(tex)
}

// SupportsS3TC reports whether the active OpenGL context accepts compressed
// S3TC/DXT uploads directly without an RGBA8 fallback.
func (d *glDevice) SupportsS3TC() bool { return d.hasS3TC }

func (d *glDevice) UpdateTexture2D(id TextureID, width, height int, rgba []byte) {
	if id == 0 || width <= 0 || height <= 0 || len(rgba) < width*height*4 {
		return
	}
	// Restore the previous binding (not 0): StateCache caches the bound id, and
	// unbinding here made the next movie-frame draw sample the zero texture
	// (black video, Apple "texture unloadable" warning).
	var prev int32
	gl.GetIntegerv(gl.TEXTURE_BINDING_2D, &prev)
	gl.BindTexture(gl.TEXTURE_2D, uint32(id))
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 4)
	gl.TexSubImage2D(gl.TEXTURE_2D, 0, 0, 0, int32(width), int32(height), gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(rgba))
	gl.BindTexture(gl.TEXTURE_2D, uint32(prev))
}

func (d *glDevice) BindTexture(unit int, id TextureID) {
	gl.ActiveTexture(gl.TEXTURE0 + uint32(unit))
	gl.BindTexture(gl.TEXTURE_2D, uint32(id))
}

func (d *glDevice) DeleteTexture(id TextureID) {
	if id == 0 {
		return
	}
	delete(d.mipTex, id)
	u := uint32(id)
	gl.DeleteTextures(1, &u)
}

// SetMipFilter re-applies the minification filter to every mipmapped texture
// (the original sets D3DTSS_MIPFILTER per stage at draw time, 0x5FEC90).
func (d *glDevice) SetMipFilter(linear bool) {
	if d.mipPoint == !linear {
		return
	}
	d.mipPoint = !linear
	var prev int32
	gl.GetIntegerv(gl.TEXTURE_BINDING_2D, &prev)
	defer gl.BindTexture(gl.TEXTURE_2D, uint32(prev))
	f := glMinFilter(d.mipPoint)
	for id := range d.mipTex {
		gl.BindTexture(gl.TEXTURE_2D, uint32(id))
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, f)
	}
}

func (d *glDevice) CreateRenderTarget(width, height int, withDepthStencil bool) (RenderTarget, error) {
	var fbo, colorTex, rbo uint32
	gl.GenFramebuffers(1, &fbo)
	gl.BindFramebuffer(gl.FRAMEBUFFER, fbo)

	// Restore the caller's texture binding afterwards (StateCache desync).
	var prevTex int32
	gl.GetIntegerv(gl.TEXTURE_BINDING_2D, &prevTex)
	defer gl.BindTexture(gl.TEXTURE_2D, uint32(prevTex))
	gl.GenTextures(1, &colorTex)
	gl.BindTexture(gl.TEXTURE_2D, colorTex)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, int32(width), int32(height), 0, gl.RGBA, gl.UNSIGNED_BYTE, nil)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
	gl.FramebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, colorTex, 0)

	if withDepthStencil {
		gl.GenRenderbuffers(1, &rbo)
		gl.BindRenderbuffer(gl.RENDERBUFFER, rbo)
		gl.RenderbufferStorage(gl.RENDERBUFFER, gl.DEPTH24_STENCIL8, int32(width), int32(height))
		gl.FramebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_STENCIL_ATTACHMENT, gl.RENDERBUFFER, rbo)
	}

	status := gl.CheckFramebufferStatus(gl.FRAMEBUFFER)
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
	if status != gl.FRAMEBUFFER_COMPLETE {
		gl.DeleteFramebuffers(1, &fbo)
		gl.DeleteTextures(1, &colorTex)
		if rbo != 0 {
			gl.DeleteRenderbuffers(1, &rbo)
		}
		return RenderTarget{}, fmt.Errorf("platform/gl: framebuffer incomplete (status=0x%X)", status)
	}

	id := FramebufferID(fbo)
	d.targets[id] = &glRenderTarget{fbo: fbo, color: colorTex, rbo: rbo}
	return RenderTarget{
		FBO:    id,
		Color:  TextureID(colorTex),
		Width:  width,
		Height: height,
	}, nil
}

func (d *glDevice) BindFramebuffer(id FramebufferID) {
	gl.BindFramebuffer(gl.FRAMEBUFFER, uint32(id))
}

func (d *glDevice) DeleteRenderTarget(rt RenderTarget) {
	t := d.targets[rt.FBO]
	if t == nil {
		return
	}
	delete(d.targets, rt.FBO)
	if t.rbo != 0 {
		gl.DeleteRenderbuffers(1, &t.rbo)
	}
	gl.DeleteTextures(1, &t.color)
	gl.DeleteFramebuffers(1, &t.fbo)
}

func (d *glDevice) ReadPixelsRGBA(x, y, width, height int) []byte {
	if width <= 0 || height <= 0 {
		return nil
	}
	raw := make([]byte, width*height*4)
	gl.PixelStorei(gl.PACK_ALIGNMENT, 1)
	gl.ReadPixels(int32(x), int32(y), int32(width), int32(height), gl.RGBA, gl.UNSIGNED_BYTE, unsafe.Pointer(&raw[0]))

	// Flip OpenGL bottom-up rows to standard top-left RGBA8.
	stride := width * 4
	out := make([]byte, len(raw))
	for row := 0; row < height; row++ {
		src := (height - 1 - row) * stride
		dst := row * stride
		copy(out[dst:dst+stride], raw[src:src+stride])
	}
	return out
}

func (d *glDevice) SetViewport(x, y, width, height int) {
	gl.Viewport(int32(x), int32(y), int32(width), int32(height))
}

func (d *glDevice) Clear(color, depth, stencil bool, rgba [4]float32) {
	var mask uint32
	if color {
		gl.ClearColor(rgba[0], rgba[1], rgba[2], rgba[3])
		mask |= gl.COLOR_BUFFER_BIT
	}
	if depth {
		gl.ClearDepth(float64(d.clearDepthVal()))
		mask |= gl.DEPTH_BUFFER_BIT
	}
	if stencil {
		gl.ClearStencil(d.clearStencil)
		mask |= gl.STENCIL_BUFFER_BIT
	}
	if mask != 0 {
		gl.Clear(mask)
	}
}

func glCompare(fn CompareFunc) uint32 {
	switch fn {
	case CompareLess:
		return gl.LESS
	case CompareLessEqual:
		return gl.LEQUAL
	case CompareEqual:
		return gl.EQUAL
	case CompareGreater:
		return gl.GREATER
	case CompareGreaterEqual:
		return gl.GEQUAL
	case CompareNotEqual:
		return gl.NOTEQUAL
	default:
		return gl.ALWAYS
	}
}

func glBlend(f BlendFactor) uint32 {
	switch f {
	case BlendZero:
		return gl.ZERO
	case BlendSrcAlpha:
		return gl.SRC_ALPHA
	case BlendOneMinusSrcAlpha:
		return gl.ONE_MINUS_SRC_ALPHA
	case BlendDstAlpha:
		return gl.DST_ALPHA
	case BlendOneMinusDstAlpha:
		return gl.ONE_MINUS_DST_ALPHA
	case BlendDstColor:
		return gl.DST_COLOR
	default:
		return gl.ONE
	}
}

func glStencilOp(op StencilOp) uint32 {
	switch op {
	case StencilZero:
		return gl.ZERO
	case StencilReplace:
		return gl.REPLACE
	case StencilIncr:
		return gl.INCR
	case StencilDecr:
		return gl.DECR
	case StencilIncrWrap:
		return gl.INCR_WRAP
	case StencilDecrWrap:
		return gl.DECR_WRAP
	default:
		return gl.KEEP
	}
}

func (d *glDevice) SetDepthState(test, write bool, fn CompareFunc) {
	if test {
		gl.Enable(gl.DEPTH_TEST)
		gl.DepthFunc(glCompare(fn))
	} else {
		gl.Disable(gl.DEPTH_TEST)
	}
	gl.DepthMask(write)
}

func (d *glDevice) SetBlendState(enabled bool, src, dst BlendFactor) {
	if enabled {
		gl.Enable(gl.BLEND)
		gl.BlendFunc(glBlend(src), glBlend(dst))
	} else {
		gl.Disable(gl.BLEND)
	}
}

func (d *glDevice) SetCullState(mode CullMode) {
	switch mode {
	case CullNone:
		gl.Disable(gl.CULL_FACE)
	case CullBack:
		gl.Enable(gl.CULL_FACE)
		gl.CullFace(gl.BACK)
	case CullFront:
		gl.Enable(gl.CULL_FACE)
		gl.CullFace(gl.FRONT)
	}
}

func (d *glDevice) SetColorMask(r, g, b, a bool) {
	gl.ColorMask(r, g, b, a)
}

func (d *glDevice) SetStencilState(st StencilState) {
	if !st.Enabled {
		gl.Disable(gl.STENCIL_TEST)
		return
	}
	gl.Enable(gl.STENCIL_TEST)
	gl.StencilFunc(glCompare(st.Func), st.Ref, st.FuncMask)
	gl.StencilMask(st.WriteMask)
	gl.StencilOp(glStencilOp(st.SFail), glStencilOp(st.DPFail), glStencilOp(st.DPPass))
}

func (d *glDevice) clearDepthVal() float32 {
	if !d.clearSet {
		return 1
	}
	return d.clearDepth
}

func (d *glDevice) SetPolygonOffset(enabled bool, factor, units float32) {
	if !enabled {
		gl.Disable(gl.POLYGON_OFFSET_FILL)
		return
	}
	gl.Enable(gl.POLYGON_OFFSET_FILL)
	gl.PolygonOffset(factor, units)
}

func (d *glDevice) SetClearDepthStencil(depth float32, stencil int32) {
	d.clearSet = true
	d.clearDepth = depth
	d.clearStencil = stencil
}
