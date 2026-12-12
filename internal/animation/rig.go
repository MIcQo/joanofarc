package animation

// Rig is the bone set of a skinned mesh. Poses are always indexed by rig
// bones, so clips from libraries with different bone orders can be played
// and blended on the same mesh: each library is bound to the rig by bone
// name once.
type Rig struct {
	Skeleton *Skeleton
	bindings map[*Library][]int
}

// NewRig creates a rig for a mesh skeleton. skel may be nil for the meshes
// shipped without a .AM3 (they then bind to a library by bone index).
func NewRig(skel *Skeleton, bones int) *Rig {
	if skel == nil {
		names := make([]string, bones)
		parents := make([]int, bones)
		for i := range parents {
			parents[i] = -1
		}
		skel = NewSkeletonFromNames(names, parents)
		skel.byName = map[string]int{} // anonymous bones never match by name
	}
	return &Rig{Skeleton: skel, bindings: map[*Library][]int{}}
}

// Bones returns the rig's bone count.
func (r *Rig) Bones() int { return r.Skeleton.Len() }

// Binding maps each rig bone to a track of lib: by bone name, else (for an
// anonymous rig, or a library of the same size) by index; -1 when unmatched.
func (r *Rig) Binding(lib *Library) []int {
	if b, ok := r.bindings[lib]; ok {
		return b
	}
	b := make([]int, r.Bones())
	sameSize := lib.Skeleton.Len() == r.Bones()
	for i, name := range r.Skeleton.Names {
		b[i] = -1
		if j, ok := lib.Skeleton.BoneIndex(name); ok && name != "" {
			b[i] = j
		} else if sameSize && (name == "" || lib.Skeleton.Names[i] == "") {
			b[i] = i
		}
	}
	r.bindings[lib] = b
	return b
}

// Unbound returns the rig bones that lib does not animate.
func (r *Rig) Unbound(lib *Library) []int {
	var out []int
	for i, j := range r.Binding(lib) {
		if j < 0 {
			out = append(out, i)
		}
	}
	return out
}

// SampleClip evaluates clip of lib at clip-local time localMs (clamped to the
// clip) into pose, indexed by rig bone. Unbound bones get Identity.
func (r *Rig) SampleClip(lib *Library, clip Clip, localMs float32, pose []Affine) {
	r.sampleClip(lib, clip, localMs, pose, nil)
}

// sampleClip is SampleClip with optional reusable buffers (nil: a stack
// buffer, or the heap for very large skeletons).
func (r *Rig) sampleClip(lib *Library, clip Clip, localMs float32, pose []Affine, sc *sampleScratch) {
	t := clip.StartMs + clampF(localMs, 0, clip.DurationMs())
	if lib.ParentSpace() {
		n := len(lib.Tracks)
		var model []Affine
		var world []d3dMat
		if sc != nil {
			model, world = sc.buffers(max(n, len(lib.local)))
			lib.sampleModel(t, model[:n], world)
		} else {
			var buf [maxStackBones]Affine
			model = buf[:]
			if n > len(buf) {
				model = make([]Affine, n)
			}
			lib.SampleModel(t, model[:n])
		}
		for i, j := range r.Binding(lib) {
			if j < 0 {
				pose[i] = Identity
				continue
			}
			pose[i] = model[j]
		}
		return
	}
	for i, j := range r.Binding(lib) {
		if j < 0 {
			pose[i] = Identity
			continue
		}
		pose[i] = lib.Tracks[j].Sample(t)
	}
}

func clampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
