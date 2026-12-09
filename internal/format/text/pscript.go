package text

import (
	"fmt"
	"strconv"
	"strings"
)

const pscriptDocSection = "doc 04 §4.5"

// PScalar is a pscript scalar: a constant (Min == Max, Random false) or
// random(Min, Max). The bounds keep their stored order; scripts such as
// random(10.00,-5.00) list the larger value first.
type PScalar struct {
	Min, Max float32
	Random   bool
}

// Const reports whether s always yields the same value.
func (s PScalar) Const() bool { return !s.Random || s.Min == s.Max }

// PVec3 is an XYZ(...) value; each component may be random.
type PVec3 [3]PScalar

// PColor is an RGBA(...) value with 0–255 components.
type PColor [4]PScalar

// PKey is one "Fade So At <t> <Channel> = value" keyframe. T is the normalised
// particle age (0–1). Exactly one of Scalar, Vec or Color is meaningful,
// depending on the channel.
type PKey struct {
	T      float32
	Scalar PScalar
	Vec    PVec3
	Color  PColor
}

// PEventSequence is one EventSequence block: an emitter and the particles it
// spawns (S02, doc 06 §6).
type PEventSequence struct {
	Name            string
	Offset          PVec3
	OriR            float32
	LifeTime        PScalar // seconds
	EmitRate        PScalar // particles per second
	EmitRadius      PVec3
	Gravity         PVec3 // units/s²
	FollowCamera    int
	Orientation     PVec3
	SelfRotation    int
	SelfRotAxis     PVec3
	SelfRotSpeed    PScalar
	HasRotation     int
	RotationSpeed   PScalar
	RotationCenter  PVec3
	RotationAxis    PVec3
	IsSmo           int
	Model           string
	Texture         string
	TextureNumber   int
	TexturePeriod   float32
	RChange         int
	NumParticles    int
	TimeDelay       float32 // seconds
	Loop            int
	HasLoop         bool // false when the block has no Loop line
	InitialVelocity PVec3
	InitialSize     PScalar
	InitialColor    PColor
	ColorKeys       []PKey
	SizeKeys        []PKey
	VelocityKeys    []PKey
	// Unknown keeps statements whose key is not recognised, verbatim.
	Unknown []string
}

// ParticleSystem is one parsed script\pscript\*.txt file.
type ParticleSystem struct {
	Name           string
	Version        string
	Position       PVec3
	SourceBlending int // D3D blend enum
	DestBlending   int
	Sequences      []PEventSequence
	Unknown        []string
}

// pvalue is a parsed right-hand side: a number, a quoted string or a call.
type pvalue struct {
	num   float32
	isNum bool
	str   string
	isStr bool
	fn    string
	args  []pvalue
}

type pparser struct {
	s    string
	p    int
	line int
}

func (pp *pparser) errf(format string, args ...any) error {
	return formatErr(pscriptDocSection, pp.line, format, args...)
}

func (pp *pparser) skipSpace() {
	for pp.p < len(pp.s) && (pp.s[pp.p] == ' ' || pp.s[pp.p] == '\t') {
		pp.p++
	}
}

func (pp *pparser) value() (pvalue, error) {
	pp.skipSpace()
	if pp.p >= len(pp.s) {
		return pvalue{}, pp.errf("missing value")
	}
	c := pp.s[pp.p]
	switch {
	case c == '"':
		end := strings.IndexByte(pp.s[pp.p+1:], '"')
		if end < 0 {
			return pvalue{}, pp.errf("unterminated string")
		}
		v := pvalue{str: strings.TrimSpace(pp.s[pp.p+1 : pp.p+1+end]), isStr: true}
		pp.p += end + 2
		return v, nil
	case c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9'):
		start := pp.p
		pp.p++
		for pp.p < len(pp.s) && strings.IndexByte("0123456789.eE+-", pp.s[pp.p]) >= 0 {
			pp.p++
		}
		f, err := strconv.ParseFloat(pp.s[start:pp.p], 32)
		if err != nil {
			return pvalue{}, pp.errf("bad number %q", pp.s[start:pp.p])
		}
		return pvalue{num: float32(f), isNum: true}, nil
	default:
		start := pp.p
		for pp.p < len(pp.s) && (isIdentByte(pp.s[pp.p])) {
			pp.p++
		}
		name := pp.s[start:pp.p]
		if name == "" {
			return pvalue{}, pp.errf("unexpected %q", pp.s[pp.p:])
		}
		pp.skipSpace()
		if pp.p >= len(pp.s) || pp.s[pp.p] != '(' {
			return pvalue{str: name, isStr: true}, nil
		}
		pp.p++
		v := pvalue{fn: strings.ToLower(name)}
		for {
			arg, err := pp.value()
			if err != nil {
				return pvalue{}, err
			}
			v.args = append(v.args, arg)
			pp.skipSpace()
			if pp.p >= len(pp.s) {
				return pvalue{}, pp.errf("unterminated %s(", name)
			}
			if pp.s[pp.p] == ',' {
				pp.p++
				continue
			}
			if pp.s[pp.p] == ')' {
				pp.p++
				return v, nil
			}
			return pvalue{}, pp.errf("unexpected %q in %s(", pp.s[pp.p], name)
		}
	}
}

func isIdentByte(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func (v pvalue) scalar() (PScalar, bool) {
	if v.isNum {
		return PScalar{Min: v.num, Max: v.num}, true
	}
	if v.fn == "random" && len(v.args) == 2 && v.args[0].isNum && v.args[1].isNum {
		return PScalar{Min: v.args[0].num, Max: v.args[1].num, Random: true}, true
	}
	return PScalar{}, false
}

func (v pvalue) components(fn string, n int) ([]PScalar, bool) {
	if v.fn != fn || len(v.args) != n {
		return nil, false
	}
	out := make([]PScalar, n)
	for i, a := range v.args {
		s, ok := a.scalar()
		if !ok {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}

func (v pvalue) vec3() (PVec3, bool) {
	c, ok := v.components("xyz", 3)
	if !ok {
		return PVec3{}, false
	}
	return PVec3{c[0], c[1], c[2]}, true
}

func (v pvalue) color() (PColor, bool) {
	c, ok := v.components("rgba", 4)
	if !ok {
		return PColor{}, false
	}
	return PColor{c[0], c[1], c[2], c[3]}, true
}

// ParseParticleSystem parses one particle-system script (doc 04 §4.5).
func ParseParticleSystem(b []byte) (*ParticleSystem, error) {
	lines := SplitLines(DecodeWin1252(b))
	var ps *ParticleSystem
	var seq *PEventSequence
	depth := 0
	pendingSeq := false
	for i, raw := range lines {
		lineNo := i + 1
		line := strings.TrimSpace(stripLineComment(raw))
		if line == "" {
			continue
		}
		switch {
		case line == "{":
			depth++
			if depth == 1 && ps == nil {
				return nil, formatErr(pscriptDocSection, lineNo, "'{' before ParticleSystem")
			}
			if depth == 2 {
				if !pendingSeq {
					return nil, formatErr(pscriptDocSection, lineNo, "nested block without EventSequence")
				}
				pendingSeq = false
			}
			if depth > 2 {
				return nil, formatErr(pscriptDocSection, lineNo, "blocks nested too deep")
			}
			continue
		case line == "}":
			depth--
			if depth < 0 {
				return nil, formatErr(pscriptDocSection, lineNo, "unbalanced '}'")
			}
			if depth == 1 {
				seq = nil
			}
			continue
		case strings.HasPrefix(line, "ParticleSystem"):
			if ps != nil {
				return nil, formatErr(pscriptDocSection, lineNo, "second ParticleSystem")
			}
			pp := &pparser{s: strings.TrimSpace(line[len("ParticleSystem"):]), line: lineNo}
			name, err := pp.value()
			if err != nil || !name.isStr {
				return nil, formatErr(pscriptDocSection, lineNo, "ParticleSystem needs a quoted name")
			}
			ps = &ParticleSystem{Name: name.str, Version: strings.TrimSpace(pp.s[pp.p:])}
			continue
		case strings.HasPrefix(line, "EventSequence"):
			if ps == nil || depth != 1 {
				return nil, formatErr(pscriptDocSection, lineNo, "EventSequence outside a ParticleSystem")
			}
			pp := &pparser{s: strings.TrimSpace(line[len("EventSequence"):]), line: lineNo}
			name, err := pp.value()
			if err != nil || !name.isStr {
				return nil, formatErr(pscriptDocSection, lineNo, "EventSequence needs a quoted name")
			}
			ps.Sequences = append(ps.Sequences, PEventSequence{Name: name.str, TextureNumber: 1})
			seq = &ps.Sequences[len(ps.Sequences)-1]
			pendingSeq = true
			continue
		}
		key, rhs, ok := strings.Cut(line, "=")
		if !ok || ps == nil {
			return nil, formatErr(pscriptDocSection, lineNo, "unexpected line %q", line)
		}
		key = strings.Join(strings.Fields(key), " ")
		pp := &pparser{s: rhs, line: lineNo}
		val, err := pp.value()
		if err != nil {
			return nil, err
		}
		if rest := strings.TrimSpace(pp.s[pp.p:]); rest != "" {
			return nil, formatErr(pscriptDocSection, lineNo, "trailing %q", rest)
		}
		if seq == nil {
			if err := ps.set(key, val, line); err != nil {
				return nil, formatErr(pscriptDocSection, lineNo, "%v", err)
			}
		} else if err := seq.set(key, val, line); err != nil {
			return nil, formatErr(pscriptDocSection, lineNo, "%v", err)
		}
	}
	if ps == nil {
		return nil, formatErr(pscriptDocSection, len(lines), "no ParticleSystem")
	}
	if depth != 0 {
		return nil, formatErr(pscriptDocSection, len(lines), "unclosed block")
	}
	return ps, nil
}

func (ps *ParticleSystem) set(key string, v pvalue, line string) error {
	switch key {
	case "Position":
		return assignVec(&ps.Position, v, key)
	case "SourceBlending":
		return assignInt(&ps.SourceBlending, v, key)
	case "DestBlending":
		return assignInt(&ps.DestBlending, v, key)
	}
	ps.Unknown = append(ps.Unknown, line)
	return nil
}

func (s *PEventSequence) set(key string, v pvalue, line string) error {
	if strings.HasPrefix(key, "Fade So At ") {
		return s.setKey(strings.Fields(key[len("Fade So At "):]), v)
	}
	switch key {
	case "Offset":
		return assignVec(&s.Offset, v, key)
	case "OriR":
		return assignFloat(&s.OriR, v, key)
	case "LifeTime":
		return assignScalar(&s.LifeTime, v, key)
	case "EmitRate":
		return assignScalar(&s.EmitRate, v, key)
	case "EmitRadius":
		return assignVec(&s.EmitRadius, v, key)
	case "Gravity":
		return assignVec(&s.Gravity, v, key)
	case "FollowCamera":
		return assignInt(&s.FollowCamera, v, key)
	case "Orientation":
		return assignVec(&s.Orientation, v, key)
	case "SelfRotation":
		return assignInt(&s.SelfRotation, v, key)
	case "SelfRotAxis":
		return assignVec(&s.SelfRotAxis, v, key)
	case "SelfRotSpeed":
		return assignScalar(&s.SelfRotSpeed, v, key)
	case "Has_Rotation":
		return assignInt(&s.HasRotation, v, key)
	case "Rotation_Speed":
		return assignScalar(&s.RotationSpeed, v, key)
	case "Rotation_Center":
		return assignVec(&s.RotationCenter, v, key)
	case "Rotation_Axis":
		return assignVec(&s.RotationAxis, v, key)
	case "IsSmo":
		return assignInt(&s.IsSmo, v, key)
	case "Model":
		return assignString(&s.Model, v, key)
	case "Texture":
		return assignString(&s.Texture, v, key)
	case "TextureNumber":
		return assignInt(&s.TextureNumber, v, key)
	case "TexturePeriod":
		return assignFloat(&s.TexturePeriod, v, key)
	case "RChange":
		return assignInt(&s.RChange, v, key)
	case "NumParticles":
		return assignInt(&s.NumParticles, v, key)
	case "TimeDelay":
		return assignFloat(&s.TimeDelay, v, key)
	case "Loop":
		s.HasLoop = true
		return assignInt(&s.Loop, v, key)
	case "Initial Velocity":
		return assignVec(&s.InitialVelocity, v, key)
	case "Initial Size":
		return assignScalar(&s.InitialSize, v, key)
	case "Initial Color":
		c, ok := v.color()
		if !ok {
			return fmt.Errorf("%s: want RGBA(...)", key)
		}
		s.InitialColor = c
		return nil
	}
	s.Unknown = append(s.Unknown, line)
	return nil
}

func (s *PEventSequence) setKey(parts []string, v pvalue) error {
	if len(parts) != 2 {
		return fmt.Errorf("bad keyframe %q", strings.Join(parts, " "))
	}
	t, err := strconv.ParseFloat(parts[0], 32)
	if err != nil {
		return fmt.Errorf("bad keyframe time %q", parts[0])
	}
	k := PKey{T: float32(t)}
	switch parts[1] {
	case "Color":
		c, ok := v.color()
		if !ok {
			return fmt.Errorf("color keyframe: want RGBA(...)")
		}
		k.Color = c
		s.ColorKeys = append(s.ColorKeys, k)
	case "Size":
		sc, ok := v.scalar()
		if !ok {
			return fmt.Errorf("size keyframe: want a scalar")
		}
		k.Scalar = sc
		s.SizeKeys = append(s.SizeKeys, k)
	case "Velocity":
		vec, ok := v.vec3()
		if !ok {
			return fmt.Errorf("velocity keyframe: want XYZ(...)")
		}
		k.Vec = vec
		s.VelocityKeys = append(s.VelocityKeys, k)
	default:
		return fmt.Errorf("unknown keyframe channel %q", parts[1])
	}
	return nil
}

func assignVec(dst *PVec3, v pvalue, key string) error {
	vec, ok := v.vec3()
	if !ok {
		return fmt.Errorf("%s: want XYZ(...)", key)
	}
	*dst = vec
	return nil
}

func assignScalar(dst *PScalar, v pvalue, key string) error {
	s, ok := v.scalar()
	if !ok {
		return fmt.Errorf("%s: want a number or random(a,b)", key)
	}
	*dst = s
	return nil
}

func assignFloat(dst *float32, v pvalue, key string) error {
	if !v.isNum {
		return fmt.Errorf("%s: want a number", key)
	}
	*dst = v.num
	return nil
}

func assignInt(dst *int, v pvalue, key string) error {
	if !v.isNum || v.num != float32(int(v.num)) {
		return fmt.Errorf("%s: want an integer", key)
	}
	*dst = int(v.num)
	return nil
}

func assignString(dst *string, v pvalue, key string) error {
	if !v.isStr {
		return fmt.Errorf("%s: want a quoted name", key)
	}
	*dst = v.str
	return nil
}
