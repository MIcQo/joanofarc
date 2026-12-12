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
// [H] the scenarioN.res fallback of LoadSTG is not searched.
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

// ParseParticleSystem parses one script\pscript\*.txt particle script.
func ParseParticleSystem(b []byte) (*ParticleSystem, error) { return text.ParseParticleSystem(b) }
