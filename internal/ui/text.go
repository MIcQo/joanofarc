package ui

import (
	"fmt"
	"image/color"
	"math"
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
func WrapText(f *resources.UIFont, s string, maxW int) []string { return wrapText(f, s, maxW, false) }

// highlightRed is the colour of a `_text_` span (DAT_009DA69C = FF 33 33; the
// caller's alpha is kept) [C: i41 sec 1.3].
var highlightRed = color.NRGBA{255, 51, 51, 255}

// measure is MeasureText, where with hl the `_` markers advance by the font
// spacing only (0x626320 with the highlight flag skips the glyph).
func measure(f *resources.UIFont, s string, hl bool) int {
	if !hl {
		return MeasureText(f, s)
	}
	n := 0
	for _, c := range []byte(encode1252(s)) {
		if c == '_' {
			n += f.Spacing
		} else {
			n += f.Advance(int(c))
		}
	}
	return n
}

// WrapTextHighlight is WrapText for text drawn with Cmd.Highlight.
func WrapTextHighlight(f *resources.UIFont, s string, maxW int) []string {
	return wrapText(f, s, maxW, true)
}

func wrapText(f *resources.UIFont, s string, maxW int, hl bool) []string {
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
			if line != "" && measure(f, cand, hl) > maxW {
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
		lines = wrapText(f, c.Text, c.BoxW, c.Highlight)
	}
	var out []Quad
	y0 := c.Y
	if c.VBoxH > 0 {
		// BOX: y = y1 + ((y2-y1+1) - blockHeight)/2 (C integer division).
		block := len(lines)*f.LineHeight() + (len(lines)-1)*c.LineGap
		y0 += (c.VBoxH - block) / 2
	}
	col, marks := c.Color, 0 // `_text_` highlight state (0x626320, flag 16)
	skip := max(c.FirstLine-1, 0)
	drawn := 0 // 0x626320 local_34 - 1: glyphs of the visible lines so far
	for li, line := range lines {
		visible := li >= skip
		x := c.X
		switch c.Align {
		case AlignCenter:
			x += max(0, (c.BoxW-measure(f, line, c.Highlight))/2) // clamped to the box's left edge
		case AlignRight:
			x += c.BoxW - measure(f, line, c.Highlight)
		}
		y := y0 + (li-skip)*lineStep(f, c.LineGap)
		if visible && c.BoxY2 > 0 && y-1+f.LineHeight() > c.BoxY2 {
			break
		}
		for _, ch := range []byte(encode1252(line)) {
			if c.Highlight && ch == '_' { // not drawn; advances by the spacing; the first switches to red
				marks++
				if marks == 1 {
					col = color.NRGBA{highlightRed.R, highlightRed.G, highlightRed.B, c.Color.A}
				}
				x += f.Spacing
				continue
			}
			if marks >= 2 { // the first character after the closing marker restores the colour
				col, marks = c.Color, 0
			}
			if g, ok := f.Glyph(int(ch)); ok && ch != ' ' && visible {
				drawn++
				if c.GlyphCap && drawn > c.Glyphs {
					x += f.Advance(int(ch))
					continue
				}
				out = append(out, Quad{Atlas: f.Atlas, SX1: g.X1, SY1: g.Y1, SX2: g.X2, SY2: g.Y2,
					X: x, Y: y + g.YOffset, W: g.Width, H: g.Height, Color: col})
			}
			x += f.Advance(int(ch))
		}
	}
	return out, true
}

// Format is the .txr string formatter 0x5A31E0 [C i35 5, i37 11.4]. If the
// template holds no %N code and no %%, it is returned unchanged. Otherwise:
// %% -> %; % followed by a non-digit -> % and the next character is dropped;
// %N[,S]T with argument N (1..9) and style S (0 = default):
//
//	d  integer FormatInt(v, S or 1): 1 grouped, 2 $, 3 %, 4 plain, (n) negatives
//	z  as d, nothing when v == 0
//	f  float FormatFloat(v, S or 1)
//	r  roman numeral of v (N 1..8, nothing when v == 0)
//	s  string argument
//	j{a|b|..}  the v-th alternative (1-based), nothing out of range
//	p{a|b}     a when v is 0 or 1, else b
//	q{a|b|c}   0 -> a, 1 -> b, else c
//	?{a|b}     a when v != 0, b when v == 0 (C ternary; decompile of the
//	           0x5A31E0 '?' case: the zero branch seeks '|' first) [C]
//
// N outside 1..9 prints nothing (a selector skips its {...} group); an unknown
// type letter prints nothing. Alternatives are copied without expansion.
// [C: 0x5A31E0 l.233-248] A code whose N (1..9) exceeds the Go arguments is copied verbatim (the
// original reads past its argument list); this keeps two-pass strings such as
// "Press %%1s" working when the first pass has fewer arguments.
func Format(tmpl string, args ...any) string {
	if !hasFormatCode(tmpl) {
		return tmpl
	}
	var b strings.Builder
	i := 0
	for i < len(tmpl) {
		if tmpl[i] != '%' {
			b.WriteByte(tmpl[i])
			i++
			continue
		}
		start := i
		i++
		if i >= len(tmpl) {
			break
		}
		if tmpl[i] == '%' {
			b.WriteByte('%')
			i++
			continue
		}
		if !isDigit(tmpl[i]) {
			b.WriteByte('%')
			i++ // the loop-end advance of 0x5A31E0 drops this character
			continue
		}
		n := 0
		for i < len(tmpl) && isDigit(tmpl[i]) {
			n = min(n*10+int(tmpl[i]-'0'), 1<<20)
			i++
		}
		if i >= len(tmpl) {
			break
		}
		style := 0
		if tmpl[i] == ',' {
			i++
			if i >= len(tmpl) {
				break
			}
			for i < len(tmpl) && isDigit(tmpl[i]) {
				style = min(style*10+int(tmpl[i]-'0'), 1<<20)
				i++
			}
			if i >= len(tmpl) {
				break
			}
		}
		if style == 0 {
			style = 1
		}
		code := tmpl[i]
		i++
		selector := code == 'j' || code == 'p' || code == 'q' || code == '?'
		var alts []string
		if selector {
			alts, i = selectorGroup(tmpl, i, n >= 1 && n <= 9)
		}
		valid := n >= 1 && n <= 9
		if valid && n > len(args) && strings.IndexByte("dzfrsjpq?", code) >= 0 {
			b.WriteString(tmpl[start:i]) // missing argument: keep the code [C: i52]
			continue
		}
		if !valid {
			continue
		}
		arg := args[n-1]
		switch code {
		case 'd':
			b.WriteString(FormatInt(toInt(arg), style))
		case 'z':
			if v := toInt(arg); v != 0 {
				b.WriteString(FormatInt(v, style))
			}
		case 'f':
			b.WriteString(FormatFloat(toFloat(arg), style))
		case 'r':
			if n < 9 {
				b.WriteString(Roman(toInt(arg)))
			}
		case 's':
			fmt.Fprint(&b, arg)
		case 'j':
			// Out of range prints the LAST alternative [C: i64 D1,
			// corrects i30c/i35 "nothing"].
			if v := toInt(arg); v >= 1 && v <= len(alts) {
				b.WriteString(alts[v-1])
			} else if len(alts) > 0 {
				b.WriteString(alts[len(alts)-1])
			}
		case 'p':
			if v := toInt(arg); v == 0 || v == 1 {
				b.WriteString(alt(alts, 0))
			} else {
				b.WriteString(alt(alts, 1))
			}
		case 'q':
			switch toInt(arg) {
			case 0:
				b.WriteString(alt(alts, 0))
			case 1:
				b.WriteString(alt(alts, 1))
			default:
				b.WriteString(alt(alts, 2))
			}
		case '?':
			if toInt(arg) != 0 {
				b.WriteString(alt(alts, 0))
			} else {
				b.WriteString(alt(alts, 1))
			}
		}
	}
	return b.String()
}

// hasFormatCode is pass 1 of 0x5A31E0: a %% or a %N with N > 0.
func hasFormatCode(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if s[i+1] == '%' {
			return true
		}
		n, j := 0, i+1
		for j < len(s) && isDigit(s[j]) {
			n = min(n*10+int(s[j]-'0'), 1<<20)
			j++
		}
		if n > 0 && j < len(s) {
			return true
		}
		i = j - 1
	}
	return false
}

// selectorGroup reads the {a|b|...} group after a selector letter at i and
// returns the alternatives and the index after the group. Without a '{' the
// original's loop-end advance drops the next character. An invalid N skips to
// the next '}' (anywhere in the string) without output.
func selectorGroup(s string, i int, valid bool) ([]string, int) {
	if !valid {
		if k := strings.IndexByte(s[i:], '}'); k >= 0 {
			return nil, i + k + 1
		}
		return nil, i
	}
	if i >= len(s) {
		return nil, i
	}
	if s[i] != '{' {
		return nil, i + 1
	}
	body := s[i+1:]
	next := len(s)
	if k := strings.IndexByte(body, '}'); k >= 0 {
		body, next = body[:k], i+1+k+1
	}
	return strings.Split(body, "|"), next
}

func alt(alts []string, k int) string {
	if k < len(alts) {
		return alts[k]
	}
	return ""
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// FormatInt is 0x5A2BF0: style 1 groups digits by ',' every three, 2 adds a
// '$' prefix, 3 a '%' suffix, 4 prints no grouping (other styles group). A
// negative value prints its absolute value as "(" [$] digits [%] ")".
func FormatInt(v, style int) string {
	x := int32(v)
	neg := x < 0
	var digits string
	if neg {
		digits = strconv.FormatInt(-int64(x), 10)
		if x == -1<<31 {
			digits = "-2147483648" // _itoa of the overflowed negation
		}
	} else {
		digits = strconv.FormatInt(int64(x), 10)
	}
	var b strings.Builder
	if neg {
		b.WriteByte('(')
	}
	if style == 2 {
		b.WriteByte('$')
	}
	writeGrouped(&b, digits, style != 4)
	if style == 3 {
		b.WriteByte('%')
	}
	if neg {
		b.WriteByte(')')
	}
	return b.String()
}

func writeGrouped(b *strings.Builder, digits string, group bool) {
	n := len(digits)
	for k := 0; k < n; k++ {
		left := n - k
		if group && left%3 == 0 && left < n {
			b.WriteByte(',')
		}
		b.WriteByte(digits[k])
	}
}

// FormatFloat is 0x5A29A0: the _fcvt digits of v with two decimals, the
// integer part always grouped by ',' ("0" when it is empty), ".dd" only when
// -1000 < v < 1000, '$' for style 2, '%' for style 3, "(...)" for v < 0.
func FormatFloat(v float64, style int) string {
	digits, dec := fcvt2(math.Abs(v))
	var b strings.Builder
	if v < 0 {
		b.WriteByte('(')
	}
	if style == 2 {
		b.WriteByte('$')
	}
	if dec > 0 {
		writeGrouped(&b, digits[:dec], true)
		digits = digits[dec:]
	} else {
		b.WriteByte('0')
	}
	if v > -1000 && v < 1000 {
		b.WriteByte('.')
		if digits == "" || dec < 0 {
			b.WriteByte('0')
		} else {
			b.WriteByte(digits[0])
			digits = digits[1:]
		}
		if digits == "" {
			b.WriteByte('0')
		} else {
			b.WriteByte(digits[0])
		}
	}
	if style == 3 {
		b.WriteByte('%')
	}
	if v < 0 {
		b.WriteByte(')')
	}
	return b.String()
}

// fcvt2 mimics _fcvt(v, 2) for v >= 0: the digit string of v rounded to two
// decimals without leading zeros, and the decimal point position (negative
// when the first significant digit is after the first decimal).
func fcvt2(v float64) (string, int) {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	ip, fp, _ := strings.Cut(s, ".")
	if ip != "0" {
		return ip + fp, len(ip)
	}
	dec := 0
	for fp != "" && fp[0] == '0' {
		fp = fp[1:]
		dec--
	}
	return fp, dec
}

var romanTables = [4][10]string{
	{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX"},
	{"", "X", "XX", "XXX", "XL", "L", "LX", "LXX", "LXXX", "XC"},
	{"", "C", "CC", "CCC", "CD", "D", "DC", "DCC", "DCCC", "CM"},
	{"", "M", "MM", "MMM", "", "", "", "", "", ""},
}

// Roman is 0x5A2D70: each decimal digit looked up by its position from the
// right (units .. thousands); digits beyond the fourth print nothing, as do
// thousands digits above 3 and values below 1.
func Roman(v int) string {
	if v < 1 {
		return ""
	}
	d := strconv.Itoa(v)
	var b strings.Builder
	for k := 0; k < len(d); k++ {
		if pos := len(d) - k; pos <= 4 {
			b.WriteString(romanTables[pos-1][d[k]-'0'])
		}
	}
	return b.String()
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	}
	return float64(toInt(v))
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
