package resources

import (
	"strconv"
	"strings"
)

// BM light types: the light_type keywords of CreateLight (0x731B00), passed
// to the light ctor 0x5C58A0 as its type. A keyword that matches none leaves
// the light at the scene light ctor's default (0x5EB5D0 makes it); BMLightNone
// marks that case here.
const (
	BMLightAmbient     = 0
	BMLightDirectional = 1
	BMLightSpot        = 2
	BMLightPoint       = 3
	BMLightNone        = -1
)

// BMLight is one CreateLight record of a .BM map scene, read by 0x731B00.
// HD and V are in radians when their key is "HD" / "V" (x 0.017453292),
// otherwise the raw value (the key test is _stricmp on the key token).
type BMLight struct {
	Type                   int
	Red, Green, Blue, Alph uint8   // +0x34..+0x37 (atoi, low byte)
	HD, V                  float32 // +0x18, +0x1C
	X, Y, Z                float32 // +0x0C..+0x14
	Att                    [3]float32
	Radius                 float32 // +0x2C
}

// BMActor is one CreateMapActor record (0x731FF0): MODEL\<Model> at (X, Y,
// Z), heading HD degrees, scale Scale, with the bounds rectangle X1..X2 /
// Y1..Y2 relative to (X, Y).
type BMActor struct {
	Model          string
	X, Y, Z        float32
	X1, Y1, X2, Y2 float32 // absolute: X1 + X etc. (fVar1..fVar4)
	HD             float32 // degrees as read
	Scale          float32
}

// BMScene is a parsed .BM file in record order.
type BMScene struct {
	Lights []BMLight
	Actors []BMActor
}

// bmReader is the text-script reader of the original (0x589550 loads the
// file, 0x589C70 reads a token, 0x589F10 the rest of a line, 0x5899B0 steps
// to the next line). The buffer ends with 0x1A, the reader's end mark.
type bmReader struct {
	b   []byte
	pos int
}

func (r *bmReader) cur() byte {
	if r.pos >= len(r.b) {
		return 0x1A
	}
	return r.b[r.pos]
}

func bmSkip(c byte) bool { return c == ' ' || c == ',' || c == ':' || c == '\t' }

func (r *bmReader) skipSep() {
	for bmSkip(r.cur()) {
		r.pos++
	}
}

// nextLine is 0x5899B0: to the next '\r' (or the end), past "\r\n", then
// past separators; false at the end.
func (r *bmReader) nextLine() bool {
	for c := r.cur(); c != '\r' && c != 0x1A; c = r.cur() {
		r.pos++
	}
	if r.cur() == '\r' {
		r.pos++
	}
	if r.cur() == '\n' {
		r.pos++
	}
	r.skipSep()
	return r.cur() != 0x1A
}

// token is 0x589C70(1): separators ' ' ',' ':' '\t' are skipped before and
// after; '=' ends a token without being skipped; a line end moves to the
// next line; the end mark inside a token returns ok false (the partial token
// is dropped). At most 0x80 characters are kept.
func (r *bmReader) token() (string, bool) {
	r.skipSep()
	for {
		if r.cur() != '\r' {
			var sb strings.Builder
			n := 0
			for {
				c := r.cur()
				if c == ' ' || c == '=' || c == ',' || c == ':' || c == '\t' || c == '\r' {
					break
				}
				if c == 0x1A {
					return "", false
				}
				if n < 0x80 {
					sb.WriteByte(c)
				}
				n++
				r.pos++
			}
			r.skipSep()
			return sb.String(), true
		}
		if !r.nextLine() {
			return "", false
		}
	}
}

// rest is 0x589F10(buf, 0xFF) followed by the caller's strip of the last
// character (the ';'): separators skipped, a line end at the start moves to
// the next line, then up to 0xFF characters to '\r' or the end, then the
// reader moves to the next line.
func (r *bmReader) rest() string {
	r.skipSep()
	if r.cur() == '\r' {
		r.nextLine()
	}
	var sb strings.Builder
	for n := 0; n < 0xFF; n++ {
		c := r.cur()
		if c == '\r' || c == 0x1A {
			break
		}
		sb.WriteByte(c)
		r.pos++
	}
	r.nextLine()
	s := sb.String()
	if s != "" {
		s = s[:len(s)-1]
	}
	return s
}

// value reads a key token and returns the following value token (the
// records are positional: the key text is not looked at).
func (r *bmReader) value() string {
	r.token()
	v, _ := r.token()
	return v
}

// ParseBM decodes a .BM map scene (loader 0x731A60): it reads tokens until
// the end; "CreateLight" (stricmp) reads a light (0x731B00), "CreateMapActor"
// an actor (0x731FF0); any other token is skipped. Both records are read by
// position: the brace, then key/value token pairs in the fixed order of the
// shipped files, then the closing brace.
func ParseBM(b []byte) *BMScene {
	r := &bmReader{b: append(append([]byte(nil), b...), 0x1A)}
	s := &BMScene{}
	for {
		t, ok := r.token()
		if !ok {
			return s
		}
		switch {
		case strings.EqualFold(t, "CreateLight"):
			s.Lights = append(s.Lights, r.light())
		case strings.EqualFold(t, "CreateMapActor"):
			s.Actors = append(s.Actors, r.actor())
		}
	}
}

// light is 0x731B00.
func (r *bmReader) light() BMLight {
	var l BMLight
	r.token() // "{"
	r.token() // "light_type"
	switch kw := r.rest(); {
	case strings.EqualFold(kw, "ambient"):
		l.Type = BMLightAmbient
	case strings.EqualFold(kw, "directional"):
		l.Type = BMLightDirectional
	case strings.EqualFold(kw, "spot"):
		l.Type = BMLightSpot
	case strings.EqualFold(kw, "point"):
		l.Type = BMLightPoint
	default:
		l.Type = BMLightNone
	}
	l.Red = uint8(cAtoi(r.value()))
	l.Green = uint8(cAtoi(r.value()))
	l.Blue = uint8(cAtoi(r.value()))
	l.Alph = uint8(cAtoi(r.value()))
	angle := func(key string) float32 {
		k := float64(1.0)
		if t, _ := r.token(); strings.EqualFold(t, key) {
			k = float64(float32(0.017453292))
		}
		v, _ := r.token()
		return float32(bmAtof(v) * k)
	}
	l.HD = angle("HD")
	l.V = angle("V")
	l.X = float32(bmAtof(r.value()))
	l.Y = float32(bmAtof(r.value()))
	l.Z = float32(bmAtof(r.value()))
	for i := range l.Att {
		l.Att[i] = float32(bmAtof(r.value()))
	}
	l.Radius = float32(bmAtof(r.value()))
	r.token() // "}"
	return l
}

// actor is 0x731FF0.
func (r *bmReader) actor() BMActor {
	var a BMActor
	r.token() // "{"
	r.token() // "ModelName"
	a.Model = r.rest()
	a.X = float32(bmAtof(r.value()))
	a.Y = float32(bmAtof(r.value()))
	a.Z = float32(bmAtof(r.value()))
	a.X1 = float32(bmAtof(r.value()) + float64(a.X))
	a.Y1 = float32(bmAtof(r.value()) + float64(a.Y))
	a.X2 = float32(bmAtof(r.value()) + float64(a.X))
	a.Y2 = float32(bmAtof(r.value()) + float64(a.Y))
	a.HD = float32(bmAtof(r.value()))
	a.Scale = float32(bmAtof(r.value()))
	r.token() // "}"
	return a
}

// bmAtof is C atof (0x7B2110): leading white space, optional sign, digits
// with an optional fraction and exponent; the longest such prefix, 0 when
// there is none ("90;" reads 90).
func bmAtof(s string) float64 {
	s = strings.TrimLeft(s, " \t\r\n\v\f")
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return 0
	}
	end := i
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		k := j
		for k < len(s) && s[k] >= '0' && s[k] <= '9' {
			k++
		}
		if k > j {
			end = k
		}
	}
	f, err := strconv.ParseFloat(s[:end], 64)
	if err != nil {
		return 0
	}
	return f
}
