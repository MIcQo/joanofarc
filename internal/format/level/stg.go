package level

import (
	"fmt"
	"strconv"
	"strings"
)

// SceneSector is one CreateSceneSector block from a .stg file (S07 §1, doc 06 §3).
type SceneSector struct {
	Name           string
	IndexX, IndexY int
	SizeX, SizeY   int
	X1, X2         float32
	Y1, Y2         float32
	Z1, Z2         float32
}

// StageProp is one static object placement block (CreateObject / CreateProp /
// CreateTree / CreateBuilding / etc.) inside a .stg file (S07 §1).
type StageProp struct {
	Kind       string
	ObjectName string
	ObjectFile string
	Path       string
	X, Y, Z    float32
	HD, VD     float32 // degrees
	Scale      float32
	Kingdom    int
	InitState  int
	FinalState int
}

// WaterRegion is one CreateWater block: centre X/Y, height Z, extents WIDTH
// (x) and LENGTH (y), the optional WaterSoundCode ("none" = "").
type WaterRegion struct {
	Name, SoundCode        string
	X, Y, Z, Width, Length float32
	// Particles are the non-empty ParticleEffect1 / ParticleEffect2 script
	// names in key order (0x546BF0 appends only non-empty names; box +0x24
	// entries, count +0x2C).
	Particles []string
}

// Bounds are the region box [minX,maxX] x [minY,maxY]: centre +/- half extent
// (the original adds the stage origin world+0x44/+0x48, zero in the stage-local
// frame [PORT]).
func (w WaterRegion) Bounds() (minX, minY, maxX, maxY float32) {
	return w.X - w.Width/2, w.Y - w.Length/2, w.X + w.Width/2, w.Y + w.Length/2
}

// Stage represents a parsed .stg (or scenarioN.res *_STG) static scene description.
type Stage struct {
	GridX   int
	GridY   int
	Sectors []SceneSector
	// Waters counts the CreateWater blocks (with the sectors they are the
	// node's scene handles, section 3 node +0x64/+0x68).
	Waters int
	// WaterRegions are the CreateWater blocks in file order (water.cpp
	// 0x4F5210 [C i24 s8]); the footstep scan walks them last to first.
	WaterRegions []WaterRegion
	Props        []StageProp
}

// CameraKeyframe is one pose point inside a .cm CreateCameraAnimatedTrack
// (S03 §5). Angles are in degrees; HDir is unwrapped.
type CameraKeyframe struct {
	FrameTimeMS float32
	X, Y, Z     float32
	HDir        float32 // degrees (unwrapped)
	VDir        float32 // degrees
	RotA        float32 // degrees (roll)
	CamDist     float32
}

// CameraTrack is one named track from a .cm file (S03 §5).
type CameraTrack struct {
	MapName   string
	TrackName string
	Keyframes []CameraKeyframe
	// Animated: a CreateCameraAnimatedTrack block (record +2 = 1, 0x428E90);
	// start_cut_scene_camera plays only these (0x428850).
	Animated bool
}

type rawBlock struct {
	kind  string
	items [][2]string
}

// parseCreateBlocksSimple parses Create*{ key:value; } text directly inside
// format/level so format/* remains a leaf package with no intra-format imports.
func parseCreateBlocksSimple(b []byte) ([]rawBlock, error) {
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")

	var blocks []rawBlock
	var cur *rawBlock
	var pending string

	for lineNo, raw := range lines {
		line := raw
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if line == "{" {
			if pending == "" {
				return nil, fmt.Errorf("line %d: unexpected '{'", lineNo+1)
			}
			blocks = append(blocks, rawBlock{kind: pending})
			cur = &blocks[len(blocks)-1]
			pending = ""
			continue
		}
		if strings.HasSuffix(line, "{") && !strings.Contains(line, ";") && !strings.Contains(line, ":") {
			kind := strings.TrimSpace(strings.TrimSuffix(line, "{"))
			blocks = append(blocks, rawBlock{kind: kind})
			cur = &blocks[len(blocks)-1]
			pending = ""
			continue
		}
		if line == "}" {
			cur = nil
			pending = ""
			continue
		}
		if cur != nil {
			for _, part := range strings.Split(line, ";") {
				stmt := strings.TrimSpace(part)
				if stmt == "" {
					continue
				}
				if k, v, ok := strings.Cut(stmt, ":"); ok {
					cur.items = append(cur.items, [2]string{strings.TrimSpace(k), strings.TrimSpace(v)})
				}
			}
			continue
		}
		pending = line
	}
	return blocks, nil
}

func parseIntStr(s string) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return v
}

// ParseSTG parses a .stg stage file (or RES38 *_STG payload) into grid dims,
// scene sectors, and static prop placements (S07 §1).
func ParseSTG(b []byte) (*Stage, error) {
	blocks, err := parseCreateBlocksSimple(b)
	if err != nil {
		return nil, fmt.Errorf("level/stg: %w", err)
	}
	st := &Stage{}
	for _, blk := range blocks {
		lowKind := strings.ToLower(blk.kind)
		switch lowKind {
		case "creategrid":
			for _, kv := range blk.items {
				switch strings.ToLower(kv[0]) {
				case "x":
					st.GridX = parseIntStr(kv[1])
				case "y":
					st.GridY = parseIntStr(kv[1])
				}
			}
		case "createscenesector":
			var sec SceneSector
			for _, kv := range blk.items {
				switch strings.ToLower(kv[0]) {
				case "name", "sectorname", "scene_id":
					sec.Name = kv[1]
				case "index_x":
					sec.IndexX = parseIntStr(kv[1])
				case "index_y":
					sec.IndexY = parseIntStr(kv[1])
				case "size_x":
					sec.SizeX = parseIntStr(kv[1])
				case "size_y":
					sec.SizeY = parseIntStr(kv[1])
				case "x1":
					sec.X1 = parseF32Str(kv[1])
				case "x2":
					sec.X2 = parseF32Str(kv[1])
				case "y1":
					sec.Y1 = parseF32Str(kv[1])
				case "y2":
					sec.Y2 = parseF32Str(kv[1])
				case "z1":
					sec.Z1 = parseF32Str(kv[1])
				case "z2":
					sec.Z2 = parseF32Str(kv[1])
				}
			}
			st.Sectors = append(st.Sectors, sec)
		case "createwater":
			st.Waters++
			var wr WaterRegion
			for _, kv := range blk.items {
				switch strings.ToLower(kv[0]) {
				case "watername":
					wr.Name = kv[1]
				case "watersoundcode":
					if !strings.EqualFold(strings.TrimSpace(kv[1]), "none") {
						wr.SoundCode = strings.TrimSpace(kv[1])
					}
				case "x":
					wr.X = parseF32Str(kv[1])
				case "y":
					wr.Y = parseF32Str(kv[1])
				case "z":
					wr.Z = parseF32Str(kv[1])
				case "width":
					wr.Width = parseF32Str(kv[1])
				case "length":
					wr.Length = parseF32Str(kv[1])
				case "particleeffect1", "particleeffect2":
					if n := strings.TrimSpace(kv[1]); n != "" {
						wr.Particles = append(wr.Particles, n)
					}
				}
			}
			st.WaterRegions = append(st.WaterRegions, wr)
		default:
			// Static prop/object placement blocks carry ObjectFile (or NodeFile).
			prop := StageProp{Kind: blk.kind, Scale: 1.0}
			hasObj := false
			for _, kv := range blk.items {
				switch strings.ToLower(kv[0]) {
				case "objectname", "nodename":
					prop.ObjectName = kv[1]
				case "objectfile", "nodefile":
					prop.ObjectFile = kv[1]
					hasObj = true
				case "path":
					prop.Path = kv[1]
				case "x":
					prop.X = parseF32Str(kv[1])
				case "y":
					prop.Y = parseF32Str(kv[1])
				case "z":
					prop.Z = parseF32Str(kv[1])
				case "hd":
					prop.HD = parseF32Str(kv[1])
				case "vd":
					prop.VD = parseF32Str(kv[1])
				case "scale":
					if v := parseF32Str(kv[1]); v != 0 {
						prop.Scale = v
					}
				case "kingdom":
					prop.Kingdom = parseIntStr(kv[1])
				case "initstate":
					prop.InitState = parseIntStr(kv[1])
				case "finalstate":
					prop.FinalState = parseIntStr(kv[1])
				}
			}
			if hasObj {
				st.Props = append(st.Props, prop)
			}
		}
	}
	return st, nil
}

// ParseCM parses a .cm camera-track file (S03 §5) into named tracks and
// keyframes for static pose evaluation (M2) and animated playback (M3).
func ParseCM(b []byte) ([]CameraTrack, error) {
	blocks, err := parseCreateBlocksSimple(b)
	if err != nil {
		return nil, fmt.Errorf("level/cm: %w", err)
	}
	var tracks []CameraTrack
	for _, blk := range blocks {
		if !strings.EqualFold(blk.kind, "CreateCameraAnimatedTrack") &&
			!strings.EqualFold(blk.kind, "CreateCameraTrack") {
			continue
		}
		tr := CameraTrack{Animated: strings.EqualFold(blk.kind, "CreateCameraAnimatedTrack")}
		var cur *CameraKeyframe
		flush := func() {
			if cur != nil {
				tr.Keyframes = append(tr.Keyframes, *cur)
				cur = nil
			}
		}
		for _, kv := range blk.items {
			k, v := strings.ToLower(kv[0]), kv[1]
			switch k {
			case "map_name":
				tr.MapName = v
			case "track_name":
				tr.TrackName = v
			case "frame_time":
				flush()
				cur = &CameraKeyframe{FrameTimeMS: parseF32Str(v)}
			case "x":
				if cur == nil {
					cur = &CameraKeyframe{}
				}
				cur.X = parseF32Str(v)
			case "y":
				if cur != nil {
					cur.Y = parseF32Str(v)
				}
			case "z":
				if cur != nil {
					cur.Z = parseF32Str(v)
				}
			case "h_dir":
				if cur != nil {
					cur.HDir = parseF32Str(v)
				}
			case "v_dir":
				if cur != nil {
					cur.VDir = parseF32Str(v)
				}
			case "rot_a":
				if cur != nil {
					cur.RotA = parseF32Str(v)
				}
			case "cam_dist":
				if cur != nil {
					cur.CamDist = parseF32Str(v)
				}
			}
		}
		flush()
		tracks = append(tracks, tr)
	}
	return tracks, nil
}
