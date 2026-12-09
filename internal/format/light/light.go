// Package light parses the rendering lighting, sky-schedule, atmospheric
// scattering, and shader-inspection formats documented in docs/04-file-formats.md
// §10a and docs/06-rendering-pipeline.md §4–5 (.day, .lgt, .sca, plus .pso/.nvo
// promoted from the retired render spike).
package light

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// DayStage is one time-of-day entry inside a map\<step>.day schedule.
type DayStage struct {
	Name      string
	StartTime float32 // in-game minutes from midnight (0..1440+)
	Duration  float32 // minutes: linear transition time from the previous stage (0x4B21A0, ghidra h7 1.4)
}

// DaySchedule represents a parsed map\<step>.day file (doc 04 §10a, doc 06 §5).
type DaySchedule struct {
	StageCount      int
	RainProbability float32
	RainPercentage  float32
	SnowProbability float32
	SnowPercentage  float32
	SkyMesh         string
	CloudTexture1   string
	CloudTexture2   string
	Stages          []DayStage
}

// LightType distinguishes ambient (0) vs directional/sun (1) lights in .lgt files.
type LightType int

const (
	LightAmbient     LightType = 0
	LightDirectional LightType = 1
)

// LightEntry is one light record from common.lgt / special.lgt / <step>.lgt.
type LightEntry struct {
	IsOn      bool
	StageName string
	Type      LightType
	Red       float32
	Green     float32
	Blue      float32
	Alpha     float32
	HDir      float32 // degrees (0 = +X toward +Y)
	VDir      float32 // degrees (45 at 06:00 -> 90 at noon -> 135 at 18:00)
}

// LightSet holds all lights from a .lgt file indexed by stage name.
type LightSet struct {
	LightNum int
	StageNum int
	Entries  []LightEntry
	ByStage  map[string][]LightEntry
}

// ScatterStage holds atmospheric-scattering parameters for one stage in
// common.sca / special.sca (Hoffman-Preetham model, doc 06 §4–5).
type ScatterStage struct {
	StageName        string
	Rayleigh         float32
	Mie              float32
	Inscattering     float32
	G                float32 // Henyey-Greenstein phase asymmetry
	DistanceModifier float32
	Red              float32
	Green            float32
	Blue             float32
	Direction        [3]float32
}

// ScatterSet holds all scattering stages from a .sca file.
type ScatterSet struct {
	Stages  []ScatterStage
	ByStage map[string]ScatterStage
}

func scanKV(b []byte) [][2]string {
	var out [][2]string
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := sc.Text()
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		i := strings.IndexByte(line, ':')
		if i < 0 {
			continue
		}
		k := strings.TrimSpace(line[:i])
		v := strings.TrimSpace(line[i+1:])
		if k != "" {
			out = append(out, [2]string{k, v})
		}
	}
	return out
}

func parseF32(s string) float32 {
	s = strings.TrimRight(strings.TrimSpace(s), "fF")
	v, err := strconv.ParseFloat(s, 32)
	if err != nil {
		return 0
	}
	return float32(v)
}

func parseInt(s string) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return v
}

// ParseDay decodes a map\<step>.day schedule file (doc 04 §10a).
func ParseDay(b []byte) (*DaySchedule, error) {
	kv := scanKV(b)
	if len(kv) == 0 {
		return nil, fmt.Errorf("light/day (doc 04 §10a): empty or invalid .day file")
	}
	d := &DaySchedule{}
	var cur *DayStage
	flush := func() {
		if cur != nil {
			d.Stages = append(d.Stages, *cur)
			cur = nil
		}
	}
	for _, p := range kv {
		k, v := p[0], p[1]
		switch strings.ToLower(k) {
		case "stagecount":
			d.StageCount = parseInt(v)
		case "rainprobability":
			d.RainProbability = parseF32(v)
		case "rainpercentage":
			d.RainPercentage = parseF32(v)
		case "snowprobability":
			d.SnowProbability = parseF32(v)
		case "snowpercentage":
			d.SnowPercentage = parseF32(v)
		case "skymesh":
			d.SkyMesh = v
		case "cloudtexture1":
			d.CloudTexture1 = v
		case "cloudtexture2":
			d.CloudTexture2 = v
		case "stagename":
			flush()
			cur = &DayStage{Name: v}
		case "starttime":
			if cur != nil {
				cur.StartTime = parseF32(v)
			}
		case "duration":
			if cur != nil {
				cur.Duration = parseF32(v)
			}
		}
	}
	flush()
	if d.StageCount > 0 && len(d.Stages) != d.StageCount {
		return nil, fmt.Errorf("light/day (doc 04 §10a): StageCount=%d but parsed %d stages", d.StageCount, len(d.Stages))
	}
	return d, nil
}

// ParseLGT decodes a .lgt light stage table (map\common.lgt, map\special.lgt,
// or per-map .lgt; doc 04 §10a).
func ParseLGT(b []byte) (*LightSet, error) {
	kv := scanKV(b)
	ls := &LightSet{
		ByStage: make(map[string][]LightEntry),
	}
	var cur *LightEntry
	flush := func() {
		if cur != nil && cur.StageName != "" {
			ls.Entries = append(ls.Entries, *cur)
			ls.ByStage[cur.StageName] = append(ls.ByStage[cur.StageName], *cur)
			cur = nil
		}
	}
	for _, p := range kv {
		k, v := p[0], p[1]
		switch strings.ToLower(k) {
		case "lightnum":
			ls.LightNum = parseInt(v)
		case "stagenum":
			ls.StageNum = parseInt(v)
		case "ison":
			flush()
			cur = &LightEntry{IsOn: parseInt(v) != 0 || strings.EqualFold(v, "true")}
		case "stagename":
			if cur == nil || cur.StageName != "" {
				flush()
				cur = &LightEntry{IsOn: true}
			}
			cur.StageName = v
		case "type":
			if cur != nil {
				cur.Type = LightType(parseInt(v))
			}
		case "red":
			if cur != nil {
				cur.Red = parseF32(v)
			}
		case "green":
			if cur != nil {
				cur.Green = parseF32(v)
			}
		case "blue":
			if cur != nil {
				cur.Blue = parseF32(v)
			}
		case "alpha":
			if cur != nil {
				cur.Alpha = parseF32(v)
			}
		case "hdir":
			if cur != nil {
				cur.HDir = parseF32(v)
			}
		case "vdir":
			if cur != nil {
				cur.VDir = parseF32(v)
			}
		}
	}
	flush()
	return ls, nil
}

// ParseSCA decodes a .sca atmospheric-scattering table (map\common.sca,
// map\special.sca; doc 04 §10a).
func ParseSCA(b []byte) (*ScatterSet, error) {
	kv := scanKV(b)
	ss := &ScatterSet{
		ByStage: make(map[string]ScatterStage),
	}
	var cur *ScatterStage
	flush := func() {
		if cur != nil && cur.StageName != "" {
			ss.Stages = append(ss.Stages, *cur)
			ss.ByStage[cur.StageName] = *cur
			cur = nil
		}
	}
	for _, p := range kv {
		k, v := p[0], p[1]
		switch strings.ToLower(k) {
		case "stagename":
			flush()
			cur = &ScatterStage{StageName: v}
		case "rayleigh":
			if cur != nil {
				cur.Rayleigh = parseF32(v)
			}
		case "mie":
			if cur != nil {
				cur.Mie = parseF32(v)
			}
		case "inscattering":
			if cur != nil {
				cur.Inscattering = parseF32(v)
			}
		case "g":
			if cur != nil {
				cur.G = parseF32(v)
			}
		case "distancemodifier":
			if cur != nil {
				cur.DistanceModifier = parseF32(v)
			}
		case "red":
			if cur != nil {
				cur.Red = parseF32(v)
			}
		case "green":
			if cur != nil {
				cur.Green = parseF32(v)
			}
		case "blue":
			if cur != nil {
				cur.Blue = parseF32(v)
			}
		case "directionx":
			if cur != nil {
				cur.Direction[0] = parseF32(v)
			}
		case "directiony":
			if cur != nil {
				cur.Direction[1] = parseF32(v)
			}
		case "directionz":
			if cur != nil {
				cur.Direction[2] = parseF32(v)
			}
		}
	}
	flush()
	return ss, nil
}

// PSOInstr is one decoded D3D8 ps.1.x bytecode instruction (promoted from
// the retired render spike; doc 04 §10a).
type PSOInstr struct {
	Op   string
	Args int
}

var psOps = map[uint32]struct {
	name string
	n    int
}{
	0: {"nop", 0}, 1: {"mov", 2}, 2: {"add", 3}, 3: {"sub", 3}, 4: {"mad", 4},
	5: {"mul", 3}, 8: {"dp3", 3}, 9: {"dp4", 3}, 0x12: {"lrp", 4},
	0x40: {"texcoord", 1}, 0x41: {"texkill", 1}, 0x42: {"tex", 1},
	0x50: {"cnd", 4}, 0x51: {"def", 5},
}

// ParsePSO decodes D3D8 ps.1.x bytecode (.pso) for validation and inspection.
func ParsePSO(b []byte) (major, minor int, ins []PSOInstr, err error) {
	if len(b)%4 != 0 || len(b) < 8 {
		return 0, 0, nil, fmt.Errorf("light/pso: invalid size %d", len(b))
	}
	w := make([]uint32, len(b)/4)
	for i := range w {
		w[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	if w[0]>>16 != 0xFFFF {
		return 0, 0, nil, fmt.Errorf("light/pso: not a pixel shader (version %#x)", w[0])
	}
	major, minor = int((w[0]>>8)&0xFF), int(w[0]&0xFF)
	for i := 1; i < len(w); {
		if w[i] == 0xFFFF {
			if i != len(w)-1 {
				return major, minor, ins, fmt.Errorf("light/pso: data after end token")
			}
			return major, minor, ins, nil
		}
		op, ok := psOps[w[i]&0xFFFF]
		if !ok {
			return major, minor, ins, fmt.Errorf("light/pso: unknown opcode %#x at token %d", w[i]&0xFFFF, i)
		}
		ins = append(ins, PSOInstr{Op: op.name, Args: op.n})
		i += 1 + op.n
	}
	return major, minor, ins, fmt.Errorf("light/pso: missing end token")
}

var reNVFN = regexp.MustCompile(`NVFN([A-Za-z0-9_]+)`)

// ParseNVO validates the NVFO magic and extracts the NVFN fragment names from
// an NVIDIA NVLink object (.nvo; doc 04 §10a).
func ParseNVO(b []byte) ([]string, error) {
	if !bytes.HasPrefix(b, []byte("NVFO")) {
		return nil, fmt.Errorf("light/nvo: missing NVFO magic")
	}
	var out []string
	for _, m := range reNVFN.FindAllSubmatch(b, -1) {
		out = append(out, string(m[1]))
	}
	return out, nil
}
