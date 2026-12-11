package ui

import (
	"fmt"
	"strconv"
	"strings"

	"joanofarc/internal/resources"
)

// Original text drawing (en2d\font2d.cpp, 0x6255D0) [C]: the pen starts at x,
// each character advances by its glyph width (a space or a missing glyph by
// the font's m3 metric, a tab by 8 of those) plus the font spacing; a glyph is
// drawn at (pen, y + yOffset) from its atlas rectangle.

// MeasureText is the pen advance of a single line.
func MeasureText(f *resources.UIFont, s string) int {
	n := 0
	for _, c := range []byte(encode1252(s)) {
		n += f.Advance(int(c))
	}
	return n
}

// encode1252 maps a UTF-8 string back to single-byte Windows-1252 codes (the
// glyph tables are indexed by those codes). Runes without a code become '?'.
func encode1252(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 0x80, r >= 0xA0 && r <= 0xFF:
			b.WriteByte(byte(r))
		default:
			if c, ok := cp1252Extra[r]; ok {
				b.WriteByte(c)
			} else {
				b.WriteByte('?')
			}
		}
	}
	return b.String()
}

var cp1252Extra = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89,
	'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95,
	'–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B, 'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
}

// WrapText breaks s into lines no wider than maxW (explicit '\n' always
// breaks); a single word wider than maxW stays on its own line.
func WrapText(f *resources.UIFont, s string, maxW int) []string {
	if maxW <= 0 {
		return strings.Split(s, "\n")
	}
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, w := range strings.Fields(para) {
			cand := w
			if line != "" {
				cand = line + " " + w
			}
			if line != "" && MeasureText(f, cand) > maxW {
				lines = append(lines, line)
				line = w
			} else {
				line = cand
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// lineStep is the vertical step between wrapped lines: the font line height
// plus the spacing argument of LINEH 0x6253F0 (block height = h*n + gap*(n-1))
// [C i9 Q1.2]; gap is Cmd.LineGap.
func lineStep(f *resources.UIFont, gap int) int { return f.LineHeight() + gap }

func textQuads(a Assets, c Cmd) ([]Quad, bool) {
	f, err := a.Font(c.Font)
	if err != nil || f == nil {
		return nil, false
	}
	lines := []string{c.Text}
	if c.BoxW > 0 || strings.Contains(c.Text, "\n") {
		lines = WrapText(f, c.Text, c.BoxW)
	}
	var out []Quad
	y0 := c.Y
	if c.VBoxH > 0 {
		// BOX: y = y1 + ((y2-y1+1) - blockHeight)/2 (C integer division).
		block := len(lines)*f.LineHeight() + (len(lines)-1)*c.LineGap
		y0 += (c.VBoxH - block) / 2
	}
	for li, line := range lines {
		x := c.X
		switch c.Align {
		case AlignCenter:
			x += max(0, (c.BoxW-MeasureText(f, line))/2) // clamped to the box's left edge
		case AlignRight:
			x += c.BoxW - MeasureText(f, line)
		}
		y := y0 + li*lineStep(f, c.LineGap)
		for _, ch := range []byte(encode1252(line)) {
			if g, ok := f.Glyph(int(ch)); ok && ch != ' ' {
				out = append(out, Quad{Atlas: f.Atlas, SX1: g.X1, SY1: g.Y1, SX2: g.X2, SY2: g.Y2,
					X: x, Y: y + g.YOffset, W: g.Width, H: g.Height, Color: c.Color})
			}
			x += f.Advance(int(ch))
		}
	}
	return out, true
}

// Format expands the printf-like codes of t_interf.txr strings [S]:
// %Nd / %N,Wd integer argument N (1-based; ",W" zero-pads the original's
// column width [C: i37 11.4, format modes 1 grouped, 2 $, 3 %, 4 plain]), %Ns string, %Np{one|many} plural of integer argument N
// (one when it is 1), %% a percent sign. Unknown codes are kept verbatim.
func Format(tmpl string, args ...any) string {
	var b strings.Builder
	for i := 0; i < len(tmpl); i++ {
		if tmpl[i] != '%' {
			b.WriteByte(tmpl[i])
			continue
		}
		j := i + 1
		if j < len(tmpl) && tmpl[j] == '%' {
			b.WriteByte('%')
			i = j
			continue
		}
		k := j
		for k < len(tmpl) && tmpl[k] >= '0' && tmpl[k] <= '9' {
			k++
		}
		n, err := strconv.Atoi(tmpl[j:k])
		if err != nil || n < 1 || n > len(args) {
			b.WriteByte('%')
			continue
		}
		arg := args[n-1]
		if k < len(tmpl) && tmpl[k] == ',' { // %1,4d
			m := k + 1
			for m < len(tmpl) && tmpl[m] >= '0' && tmpl[m] <= '9' {
				m++
			}
			if m < len(tmpl) && tmpl[m] == 'd' {
				w, _ := strconv.Atoi(tmpl[k+1 : m])
				fmt.Fprintf(&b, "%*d", w, toInt(arg))
				i = m
				continue
			}
		}
		if k >= len(tmpl) {
			b.WriteByte('%')
			continue
		}
		switch tmpl[k] {
		case 'd':
			fmt.Fprintf(&b, "%d", toInt(arg))
			i = k
		case 's':
			fmt.Fprint(&b, arg)
			i = k
		case 'p':
			if k+1 < len(tmpl) && tmpl[k+1] == '{' {
				if end := strings.IndexByte(tmpl[k+1:], '}'); end > 0 {
					one, many, _ := strings.Cut(tmpl[k+2:k+1+end], "|")
					if toInt(arg) == 1 {
						b.WriteString(one)
					} else {
						b.WriteString(many)
					}
					i = k + 1 + end
					continue
				}
			}
			b.WriteByte('%')
		default:
			b.WriteByte('%')
		}
	}
	return b.String()
}

func toInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int32:
		return int(x)
	case int64:
		return int(x)
	case uint8:
		return int(x)
	case uint16:
		return int(x)
	case float64:
		return int(x)
	}
	return 0
}
