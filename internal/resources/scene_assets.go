package resources

import (
	"fmt"
	"path"
	"strings"

	imgfmt "joanofarc/internal/format/image"
	lvlfmt "joanofarc/internal/format/level"
	lgtfmt "joanofarc/internal/format/light"
	meshfmt "joanofarc/internal/format/mesh"
	"joanofarc/internal/format/res"
	"joanofarc/internal/resources/vfs"
)

// Re-exported type aliases so internal/rendering consumes level, light, mesh,
// and image data through internal/resources without importing internal/format/*
// directly (docs/07-go-architecture.md §3).
type (
	GRI            = lvlfmt.GRI
	Stage          = lvlfmt.Stage
	WaterRegion    = lvlfmt.WaterRegion
	SceneSector    = lvlfmt.SceneSector
	StageProp      = lvlfmt.StageProp
	AntiPortal     = lvlfmt.AntiPortal
	CameraTrack    = lvlfmt.CameraTrack
	CameraKeyframe = lvlfmt.CameraKeyframe

	DaySchedule  = lgtfmt.DaySchedule
	DayStage     = lgtfmt.DayStage
	LightSet     = lgtfmt.LightSet
	LightEntry   = lgtfmt.LightEntry
	LightType    = lgtfmt.LightType
	ScatterSet   = lgtfmt.ScatterSet
	ScatterStage = lgtfmt.ScatterStage

	SMO        = meshfmt.SMO
	SMOObject  = meshfmt.SMOObject
	SMOVertex  = meshfmt.SMOVertex
	SMOTexture = meshfmt.SMOTexture

	Texture     = imgfmt.Texture
	PixelFormat = imgfmt.PixelFormat
	MipLevel    = imgfmt.MipLevel
)

const (
	GridCellSize     = lvlfmt.GridCellSize
	LightAmbient     = lgtfmt.LightAmbient
	LightDirectional = lgtfmt.LightDirectional

	FormatRGBA8 = imgfmt.FormatRGBA8
	FormatDXT1  = imgfmt.FormatDXT1
	FormatDXT3  = imgfmt.FormatDXT3
	FormatDXT5  = imgfmt.FormatDXT5
)

// MarshalBMP24 encodes top-left RGBA8 pixels into a 24-bit bottom-up BGR BMP
// (used for 512x256 save previews and headless captures).
func MarshalBMP24(width, height int, rgba []byte) ([]byte, error) {
	return imgfmt.MarshalBMP24(width, height, rgba)
}

// DecodeImageBytes decodes an embedded mesh texture (DDS/TGA/BMP/PNG/JPEG).
func DecodeImageBytes(b []byte) (*Texture, error) {
	return imgfmt.Decode(b)
}

// LoadGRI reads and decodes a .gri terrain grid from fsys.
func LoadGRI(fsys *vfs.FS, relPath string) (*GRI, error) {
	b, err := fsys.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", relPath, err)
	}
	return lvlfmt.ParseGRI(b)
}

// LoadPOR reads and decodes a .por anti-portal file from fsys.
func LoadPOR(fsys *vfs.FS, relPath string) ([]AntiPortal, error) {
	b, err := fsys.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", relPath, err)
	}
	return lvlfmt.ParsePOR(b)
}

// LoadCM reads and decodes a .cm camera-track file from fsys.
func LoadCM(fsys *vfs.FS, relPath string) ([]CameraTrack, error) {
	b, err := fsys.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", relPath, err)
	}
	return lvlfmt.ParseCM(b)
}

// LoadSTG reads a stage .stg file directly or falls back to the <stage>_STG
// entry inside scenarioN.res in the same directory (S07 §1).
func LoadSTG(fsys *vfs.FS, stageBasePath string) (*Stage, error) {
	stgPath := stageBasePath
	if !strings.EqualFold(path.Ext(stgPath), ".stg") {
		stgPath += ".stg"
	}
	if b, err := fsys.ReadFile(stgPath); err == nil {
		return lvlfmt.ParseSTG(b)
	}

	// Fallback: look for <dir>/scenarioN.res containing <stageName>_STG.
	dir := path.Dir(stgPath)
	stageName := strings.TrimSuffix(path.Base(stgPath), path.Ext(stgPath))
	for _, entry := range fsys.Glob(".res") {
		if !strings.EqualFold(path.Dir(entry.RelPath), dir) {
			continue
		}
		raw, err := fsys.ReadFile(entry.RelPath)
		if err != nil {
			continue
		}
		c, err := res.Parse(raw, res.RES38)
		if err != nil {
			continue
		}
		if pl, ok, err := c.EntryFold(stageName + "_STG"); err == nil && ok {
			return lvlfmt.ParseSTG(pl)
		}
	}
	return nil, fmt.Errorf("resources: stage %q not found as .stg or in scenario RES38 bank", stageBasePath)
}

// LoadSMO reads and decodes a rigid .SMO mesh from fsys, probing common
// directories (model/, Object/, Terrain/) when a relative path is not directly found.
func LoadSMO(fsys *vfs.FS, name string, extraDirs ...string) (*SMO, string, error) {
	norm := strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	norm = strings.TrimLeft(norm, "/")
	cands := []string{norm}
	if path.Ext(norm) == "" {
		cands = append(cands, norm+".smo")
	}
	for _, d := range append(extraDirs, "model", "Object", "Terrain", "item") {
		if d == "" {
			continue
		}
		p := path.Join(d, norm)
		cands = append(cands, p)
		if path.Ext(norm) == "" {
			cands = append(cands, p+".smo")
		}
	}
	for _, c := range cands {
		if e, ok := fsys.Resolve(c); ok {
			b, err := fsys.ReadFile(e.RelPath)
			if err != nil {
				return nil, "", err
			}
			smo, err := meshfmt.ParseSMO(b)
			if err != nil {
				return nil, "", fmt.Errorf("resources: parse %s: %w", e.RelPath, err)
			}
			return smo, e.RelPath, nil
		}
	}
	return nil, "", fmt.Errorf("resources: SMO mesh %q not found", name)
}

// LoadDay reads and decodes a .day schedule from fsys.
func LoadDay(fsys *vfs.FS, relPath string) (*DaySchedule, error) {
	b, err := fsys.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", relPath, err)
	}
	return lgtfmt.ParseDay(b)
}

// LoadLGT reads and decodes a .lgt light table from fsys.
func LoadLGT(fsys *vfs.FS, relPath string) (*LightSet, error) {
	b, err := fsys.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", relPath, err)
	}
	return lgtfmt.ParseLGT(b)
}

// LoadSCA reads and decodes a .sca scattering table from fsys.
func LoadSCA(fsys *vfs.FS, relPath string) (*ScatterSet, error) {
	b, err := fsys.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("resources: read %s: %w", relPath, err)
	}
	return lgtfmt.ParseSCA(b)
}

// FindStagePrefix resolves a stage identifier such as "S1L1" or
// "map/scenario1/S1L1" to its VFS path prefix (without extension) by locating
// its matching .gri file in fsys.
func FindStagePrefix(fsys *vfs.FS, stage string) (string, bool) {
	norm := strings.ReplaceAll(strings.TrimSpace(stage), "\\", "/")
	norm = strings.TrimSuffix(norm, path.Ext(norm))
	if e, ok := fsys.Resolve(norm + ".gri"); ok {
		return strings.TrimSuffix(e.RelPath, path.Ext(e.RelPath)), true
	}
	targetBase := strings.ToLower(path.Base(norm)) + ".gri"
	for _, e := range fsys.Glob(".gri") {
		if strings.ToLower(path.Base(e.RelPath)) == targetBase {
			return strings.TrimSuffix(e.RelPath, path.Ext(e.RelPath)), true
		}
	}
	return "", false
}
