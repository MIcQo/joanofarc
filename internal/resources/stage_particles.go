package resources

import (
	"path"
	"strconv"
	"strings"

	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// StageParticle is one CreateParticle block of a stage .stg (parser
// 0x551930): an emitter placed when the stage loads. Yaw is in degrees (the
// original converts HD to radians when the key is "HD").
type StageParticle struct {
	Name    string
	X, Y, Z float32
	Yaw     float32
}

// LoadStageParticles returns the CreateParticle blocks of <prefix>.stg in
// file order. A missing file or a stage without such blocks yields none.
// [PORT] the scenarioN.res fallback of LoadSTG is not searched: every step
// ships a loose .stg with the same CreateParticle blocks (i56 row 36).
func LoadStageParticles(fsys *vfs.FS, prefix string) []StageParticle {
	p := prefix
	if !strings.EqualFold(path.Ext(p), ".stg") {
		p += ".stg"
	}
	b, err := fsys.ReadFile(p)
	if err != nil {
		return nil
	}
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil
	}
	var out []StageParticle
	for i := range blocks {
		blk := &blocks[i]
		if !strings.EqualFold(blk.Kind, "CreateParticle") {
			continue
		}
		f := func(k string) float32 {
			v, _ := blk.Get(k)
			x, _ := strconv.ParseFloat(strings.TrimSpace(v), 32)
			return float32(x)
		}
		name, _ := blk.Get("ParticleName")
		out = append(out, StageParticle{Name: strings.TrimSpace(name), X: f("X"), Y: f("Y"), Z: f("Z"), Yaw: f("HD")})
	}
	return out
}

// StageLightGroup is one light group record (0x24 bytes, made by 0x4B0640)
// built from the CreateLight blocks of a stage (parser 0x49B970): every
// light with Group >= 0 joins the group of that id (0x4B0810 finds it, else
// a new one is appended); each light overwrites the group mode with its
// ModifyEffect keyword (0x4B03E0: RANDOM_ATTENUATION 1, else 0), and a
// mode 1 light sets min = ATT1 - ModifyRange * ATT1, max = ATT1 +
// ModifyRange * ATT1 and speed = ModifyRate (0x4AFD20). The flicker value
// is written to light +0x4C, the linear attenuation ATT1.
type StageLightGroup struct {
	ID         int
	Mode       int32
	Min, Max   float32
	Speed      float32
	Lights     int     // lights in the group
	Att1       float32 // ATT1 of the last light joined [H: the start value]
	X, Y, Z    float32 // position of the last light joined
	Red, Green float32
	Blue       float32
	Radius     float32
}

// LoadStageLightGroups returns the light groups of <prefix>.stg in creation
// order (the walk 0x4B0780 steps them from the last to the first). A light
// without a Group key stays out of every group [H: the parser's local is
// not initialised; -1 assumed].
func LoadStageLightGroups(fsys *vfs.FS, prefix string) []StageLightGroup {
	p := prefix
	if !strings.EqualFold(path.Ext(p), ".stg") {
		p += ".stg"
	}
	b, err := fsys.ReadFile(p)
	if err != nil {
		return nil
	}
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil
	}
	var out []StageLightGroup
	for i := range blocks {
		blk := &blocks[i]
		if !strings.EqualFold(blk.Kind, "CreateLight") {
			continue
		}
		f := func(k string) float32 {
			v, _ := blk.Get(k)
			x, _ := strconv.ParseFloat(strings.TrimSpace(v), 32)
			return float32(x)
		}
		gs, ok := blk.Get("Group")
		if !ok {
			continue
		}
		id, err := strconv.Atoi(strings.TrimSpace(gs))
		if err != nil || id < 0 {
			continue
		}
		k := -1
		for j := len(out) - 1; j >= 0; j-- {
			if out[j].ID == id {
				k = j
				break
			}
		}
		if k < 0 {
			out = append(out, StageLightGroup{ID: id})
			k = len(out) - 1
		}
		g := &out[k]
		eff, _ := blk.Get("ModifyEffect")
		g.Mode = 0
		if strings.TrimSpace(eff) == "RANDOM_ATTENUATION" {
			g.Mode = 1
		}
		att := f("ATT1")
		g.Lights++
		g.Att1 = att
		g.X, g.Y, g.Z = f("X"), f("Y"), f("Z")
		g.Red, g.Green, g.Blue, g.Radius = f("Red"), f("Green"), f("Blue"), f("Radius")
		if g.Mode == 1 {
			r := f("ModifyRange")
			g.Min, g.Max, g.Speed = att-r*att, r*att+att, f("ModifyRate")
		}
	}
	return out
}

// ParseParticleSystem parses one script\pscript\*.txt particle script.
func ParseParticleSystem(b []byte) (*ParticleSystem, error) { return text.ParseParticleSystem(b) }

// StageLight is one CreateLight block of a stage .stg (parser 0x49B970)
// that names a scene sector: the light goes into that sector's list
// (0x54E6A0, 0x5F0040). Red, Green, Blue are the colour bytes (+0x34..),
// X, Y, Z the position in the stage frame (+0x0C..+0x14; the parser adds the
// stage part origin, which the stage-local scene leaves out), Att ATT0..ATT2
// (+0x48..+0x50) and Radius the range (+0x2C). Group is the light group id,
// -1 without a Group key.
type StageLight struct {
	Sector           string
	Type             int
	Red, Green, Blue uint8
	X, Y, Z          float32
	Att              [3]float32
	Radius           float32
	Group            int
}

// LoadStageLights returns the CreateLight blocks of <prefix>.stg in file
// order. A light whose scene_name is "Main scene" is skipped: 0x49B970 adds
// it to the global list and deletes it again before returning (0x5EB700,
// dis 0x49BF2A..0x49BF57). Shipped stages have 827 such blocks, all
// light_type 3 (point) in scene_sector_N sectors.
func LoadStageLights(fsys *vfs.FS, prefix string) []StageLight {
	p := prefix
	if !strings.EqualFold(path.Ext(p), ".stg") {
		p += ".stg"
	}
	b, err := fsys.ReadFile(p)
	if err != nil {
		return nil
	}
	blocks, err := text.ParseCreateBlocks(b)
	if err != nil {
		return nil
	}
	var out []StageLight
	for i := range blocks {
		blk := &blocks[i]
		if !strings.EqualFold(blk.Kind, "CreateLight") {
			continue
		}
		str, f, n := blockGetter(blk)
		sec := str("scene_name")
		if sec == "" || sec == "Main scene" {
			continue
		}
		l := StageLight{
			Sector: sec,
			Type:   n("light_type"),
			Red:    uint8(n("Red")), Green: uint8(n("Green")), Blue: uint8(n("Blue")),
			X: f("X"), Y: f("Y"), Z: f("Z"),
			Att:    [3]float32{f("ATT0"), f("ATT1"), f("ATT2")},
			Radius: f("Radius"),
			Group:  -1,
		}
		if g, err := strconv.Atoi(str("Group")); err == nil && g >= 0 {
			l.Group = g
		}
		out = append(out, l)
	}
	return out
}
