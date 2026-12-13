package resources

import (
	"fmt"
	"path"
	"strings"

	meshfmt "joanofarc/internal/format/mesh"
	"joanofarc/internal/resources/vfs"
)

// Re-exported skinned-mesh and animation types (doc 07 §3: consumers such as
// internal/animation and internal/rendering do not import internal/format).
type (
	AM1          = meshfmt.AM1
	AM1Object    = meshfmt.AM1Object
	AM1Vertex    = meshfmt.AM1Vertex
	AM1Influence = meshfmt.AM1Influence
	AM2          = meshfmt.AM2
	AM2Clip      = meshfmt.AM2Clip
	AM2Key       = meshfmt.AM2Key
	AM2Effect    = meshfmt.AM2Effect
	AM2Material  = meshfmt.AM2Material
	AM2ColourKey = meshfmt.AM2ColourKey
	AM2AlphaKey  = meshfmt.AM2AlphaKey
	AM3          = meshfmt.AM3
	AM3Bone      = meshfmt.AM3Bone
)

// Directories searched for skinned meshes and clip libraries, in order
// (S05 §2: characters in unit\ + anim\, items in item\ + item\anim\).
var (
	am1Dirs = []string{"unit", "item", "model", "anim"} // anim\Joan_Horse.AM1 ships there
	am2Dirs = []string{"anim", "item/anim", "unit", "item"}
)

// SkinnedModel is a loaded .AM1 mesh with its skeleton (the same-named .AM3
// next to it; nil for the 3 shipped meshes that have none).
type SkinnedModel struct {
	Path     string
	Mesh     *AM1
	Skeleton *AM3
	// RepairedNormals counts influence normals recomputed at load (doc 04
	// §6.2 loader rule: zero and 0xCDCDCDCD normals are treated as missing).
	RepairedNormals int
}

// ClipLibrary is a loaded .AM2 clip library with its skeleton (the same-named
// .AM3 in the same directory; it has one bone per key track).
type ClipLibrary struct {
	Path     string
	Lib      *AM2
	Skeleton *AM3
}

// LoadSkinnedModel loads a skinned mesh by file name (e.g. "joan_armorC.am1"
// or "Joan_of_Arc"), probing the name as given and then unit\, item\, model\
// and anim\ plus extraDirs.
func LoadSkinnedModel(fsys *vfs.FS, name string, extraDirs ...string) (*SkinnedModel, error) {
	rel, ok := probe(fsys, name, ".am1", append(extraDirs, am1Dirs...))
	if !ok {
		return nil, fmt.Errorf("resources: skinned mesh %q not found", name)
	}
	b, err := fsys.ReadFile(rel)
	if err != nil {
		return nil, err
	}
	mesh, err := meshfmt.ParseAM1(b)
	if err != nil {
		return nil, fmt.Errorf("resources: parse %s: %w", rel, err)
	}
	m := &SkinnedModel{Path: rel, Mesh: mesh, RepairedNormals: mesh.RepairNormals()}
	if skel, ok, err := loadSiblingAM3(fsys, rel); err != nil {
		return nil, err
	} else if ok {
		if len(skel.Bones) != mesh.Bones {
			return nil, fmt.Errorf("resources: %s has %d bones but its skeleton %d", rel, mesh.Bones, len(skel.Bones))
		}
		m.Skeleton = skel
	}
	return m, nil
}

// LoadClipLibrary loads an .AM2 clip library by name (an action table's
// UPPERFILE, e.g. "joan_of_arc"), probing anim\, item\anim\, unit\ and item\
// plus extraDirs. The library's skeleton is required: it names the tracks.
func LoadClipLibrary(fsys *vfs.FS, name string, extraDirs ...string) (*ClipLibrary, error) {
	rel, ok := probe(fsys, name, ".am2", append(extraDirs, am2Dirs...))
	if !ok {
		return nil, fmt.Errorf("resources: clip library %q not found", name)
	}
	b, err := fsys.ReadFile(rel)
	if err != nil {
		return nil, err
	}
	lib, err := meshfmt.ParseAM2(b)
	if err != nil {
		return nil, fmt.Errorf("resources: parse %s: %w", rel, err)
	}
	skel, ok, err := loadSiblingAM3(fsys, rel)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("resources: clip library %s has no skeleton (.am3)", rel)
	}
	if len(skel.Bones) != len(lib.Tracks) {
		return nil, fmt.Errorf("resources: %s has %d tracks but its skeleton %d bones", rel, len(lib.Tracks), len(skel.Bones))
	}
	return &ClipLibrary{Path: rel, Lib: lib, Skeleton: skel}, nil
}

func loadSiblingAM3(fsys *vfs.FS, rel string) (*AM3, bool, error) {
	skelPath := strings.TrimSuffix(rel, path.Ext(rel)) + ".am3"
	e, ok := fsys.Resolve(skelPath)
	if !ok {
		return nil, false, nil
	}
	b, err := fsys.ReadFile(e.RelPath)
	if err != nil {
		return nil, false, err
	}
	s, err := meshfmt.ParseAM3(b)
	if err != nil {
		return nil, false, fmt.Errorf("resources: parse %s: %w", e.RelPath, err)
	}
	return s, true, nil
}

// probe resolves name (with ext appended when it has none) as given and then
// inside each dir.
func probe(fsys *vfs.FS, name, ext string, dirs []string) (string, bool) {
	norm := strings.TrimLeft(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"), "/")
	if norm == "" {
		return "", false
	}
	if !strings.EqualFold(path.Ext(norm), ext) {
		norm += ext
	}
	cands := []string{norm}
	for _, d := range dirs {
		if d != "" {
			cands = append(cands, path.Join(d, norm))
		}
	}
	for _, c := range cands {
		if e, ok := fsys.Resolve(c); ok {
			return e.RelPath, true
		}
	}
	return "", false
}
