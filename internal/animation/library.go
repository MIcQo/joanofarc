package animation

import (
	"fmt"
	"sort"
	"strings"

	"joanofarc/internal/resources"
)

// Skeleton is a bone hierarchy (.AM3) with case-insensitive name lookup.
type Skeleton struct {
	Names   []string
	Parents []int // -1 for roots
	byName  map[string]int
}

// NewSkeleton builds a Skeleton from a decoded .AM3.
func NewSkeleton(s *resources.AM3) *Skeleton {
	sk := &Skeleton{Names: make([]string, len(s.Bones)), Parents: append([]int(nil), s.Parents...)}
	for i, b := range s.Bones {
		sk.Names[i] = b.Name
	}
	sk.index()
	return sk
}

// NewSkeletonFromNames builds a Skeleton from names and parent indices.
func NewSkeletonFromNames(names []string, parents []int) *Skeleton {
	sk := &Skeleton{Names: append([]string(nil), names...), Parents: append([]int(nil), parents...)}
	sk.index()
	return sk
}

func (s *Skeleton) index() {
	s.byName = make(map[string]int, len(s.Names))
	for i := len(s.Names) - 1; i >= 0; i-- { // first occurrence wins
		s.byName[boneKey(s.Names[i])] = i
	}
}

// BoneIndex finds a bone by name, ignoring case and surrounding blanks
// (item.res writes "bip01 R Hand" for the skeleton's "Bip01 R Hand").
func (s *Skeleton) BoneIndex(name string) (int, bool) {
	return lookupBone(s.byName, name)
}

// Len returns the bone count.
func (s *Skeleton) Len() int { return len(s.Names) }

func boneKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// lookupBone is byName[boneKey(name)] without allocating for short names
// (the per-frame attachment and root-bone lookups).
func lookupBone(byName map[string]int, name string) (int, bool) {
	name = strings.TrimSpace(name)
	var buf [64]byte
	if len(name) > len(buf) {
		i, ok := byName[strings.ToLower(name)]
		return i, ok
	}
	b := buf[:len(name)]
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 0x80 {
			i, ok := byName[strings.ToLower(name)]
			return i, ok
		}
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	i, ok := byName[string(b)]
	return i, ok
}

// Clip is a named window of a library's timeline.
type Clip struct {
	Name    string
	StartMs float32
	EndMs   float32
}

// DurationMs returns the clip length in ms.
func (c Clip) DurationMs() float32 { return c.EndMs - c.StartMs }

// Track is one bone's keys: times (ms, non-decreasing) and transforms.
type Track struct {
	Times []float32
	Keys  []Affine
}

// Library is a clip library (.AM2) bound to its skeleton.
type Library struct {
	Name     string
	Skeleton *Skeleton
	Tracks   []Track
	Clips    []Clip
	TotalMs  float32
	// Effects are the decoded effect-trailer records (particle scripts; Q3.3).
	Effects []resources.AM2Effect
	// Materials are the per-material colour/alpha key tracks (Q3.3), played
	// by the skinned pose evaluator 0x5B5E40 (MaterialColours, i65 3). Only
	// watersplash and Joan_AAAA carry them, and nothing in the original
	// loads those two item models (FACTS render partials), so the unit draw
	// (missionPreview.culledPlanes) is the only consumer.
	Materials []resources.AM2Material
	byClip    map[string]int
	// local are the parent-space runtime keys (rebase.go); nil while the
	// library evaluates its Affine Tracks in model space.
	local [][]QuatKey
	// reach bounds the bone distance from the model origin over every pose,
	// rootReach the root bone's key translations, maxScale the bone matrix
	// scale (bounds.go); reachOK once computed.
	reach, rootReach, maxScale float32
	reachOK                    bool
}

// NewLibrary builds a Library from a loaded clip library.
func NewLibrary(name string, cl *resources.ClipLibrary) (*Library, error) {
	if len(cl.Skeleton.Bones) != len(cl.Lib.Tracks) {
		return nil, fmt.Errorf("animation: library %s: %d tracks for %d bones", name, len(cl.Lib.Tracks), len(cl.Skeleton.Bones))
	}
	lib := &Library{
		Name:      name,
		Skeleton:  NewSkeleton(cl.Skeleton),
		Tracks:    make([]Track, len(cl.Lib.Tracks)),
		TotalMs:   cl.Lib.TotalMs,
		Effects:   cl.Lib.Effects,
		Materials: cl.Lib.Materials,
	}
	for b, keys := range cl.Lib.Tracks {
		tr := Track{Times: make([]float32, len(keys)), Keys: make([]Affine, len(keys))}
		for k, key := range keys {
			tr.Times[k] = key.TimeMs
			tr.Keys[k] = Affine(key.M)
		}
		lib.Tracks[b] = tr
	}
	for _, c := range cl.Lib.Clips {
		lib.Clips = append(lib.Clips, Clip{Name: c.Name, StartMs: c.StartMs, EndMs: c.EndMs})
	}
	lib.indexClips()
	// A clip library always comes with its .AM3 here, and the original
	// re-bases every library that has one (0x5B6A90 -> 0x5B6B30, i39 2.3).
	lib.EnableParentSpace()
	return lib, nil
}

func (l *Library) indexClips() {
	l.byClip = make(map[string]int, len(l.Clips))
	for i := len(l.Clips) - 1; i >= 0; i-- {
		l.byClip[strings.ToUpper(strings.TrimSpace(l.Clips[i].Name))] = i
	}
}

// Clip finds a clip by name, ignoring case (action tables write "F_RUN" for
// the library's "f_run").
func (l *Library) Clip(name string) (Clip, bool) {
	i, ok := l.byClip[strings.ToUpper(strings.TrimSpace(name))]
	if !ok {
		return Clip{}, false
	}
	return l.Clips[i], true
}

// SampleBone evaluates track bone at library time tMs: linear interpolation
// between the neighbouring keys, clamped to the first and last key.
func (l *Library) SampleBone(bone int, tMs float32) Affine {
	return l.Tracks[bone].Sample(tMs)
}

// Sample evaluates the track at tMs.
func (tr *Track) Sample(tMs float32) Affine {
	n := len(tr.Times)
	switch {
	case n == 0:
		return Identity
	case tMs <= tr.Times[0]:
		return tr.Keys[0]
	case tMs >= tr.Times[n-1]:
		return tr.Keys[n-1]
	}
	k := sort.Search(n, func(i int) bool { return tr.Times[i] > tMs }) // first key after tMs
	t0, t1 := tr.Times[k-1], tr.Times[k]
	if t1 <= t0 {
		return tr.Keys[k-1]
	}
	return LerpAffine(&tr.Keys[k-1], &tr.Keys[k], (tMs-t0)/(t1-t0))
}
