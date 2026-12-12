package resources

import (
	"fmt"
	"image"
	"path"
	"strconv"
	"strings"
	"sync"

	fontfmt "joanofarc/internal/format/font"
	"joanofarc/internal/format/text"
	"joanofarc/internal/resources/vfs"
)

// Font is the decoded metrics of one UI font (see internal/format/font).
type Font = fontfmt.Font

// FontGlyph is one glyph record of a Font.
type FontGlyph = fontfmt.Glyph

// UIFont is a font with its glyph atlas name. Proportional fonts come from
// FONT\<name>.fin + int8x6\<name>.dds (0x624810); grid fonts have no .fin and
// their glyph rectangles are measured from the atlas at load (0x623E90).
type UIFont struct {
	*Font
	// Atlas is the texture name inside int8x6\ (without extension).
	Atlas string
	// Grid is true for fonts measured from a fixed-cell atlas.
	Grid bool
}

// GridFontSpec is one `0x623E90(name, cellW, cellH, perRow, first, last,
// margin, spacing, 0)` registration in 0x4D6FE0 [C].
type GridFontSpec struct {
	Name         string
	CellW, CellH int
	PerRow       int
	First, Last  int
	Margin       int
	Spacing      int
}

// GridFonts is the registry of 0x4D6FE0 (the style variants of one face are
// separate pre-coloured atlases).
var GridFonts = []GridFontSpec{
	{"testfont", 0x10, 0x10, 0x25, 0x21, 0x7e, 1, 1},
	{"font_verdana_10", 0xc, 0xc, 0x27, 0x21, 0xff, 1, 1},
	{"font_verdana_10_bold", 0xc, 0xc, 0x27, 0x21, 0xff, 1, 1},
	{"font_verdana_12", 0xe, 0xe, 0x22, 0x21, 0xff, 1, 1},
	{"font_verdana_12_bold", 0xe, 0xe, 0x22, 0x21, 0xff, 1, 1},
	{"verdana_10_regular", 0xc, 0xc, 0x27, 0x21, 0x7e, 1, 1},
	{"verdana_12_regular_black_outline", 0xe, 0xe, 0x22, 0x21, 0x7e, 1, 1},
	{"font_perrygothic_10_gold", 0x14, 0x14, 0x25, 0x21, 0xff, 1, 0},
	{"font_verdana_10_gold", 0x14, 0x14, 0x25, 0x21, 0xff, 1, 1},
	{"24pt large text", 0x29, 0x29, 0x18, 0x21, 0x7a, 1, 1},
	{"18pt attribute numbers out", 0x17, 0x17, 0x19, 0x22, 0x39, 1, 1},
	{"18pt attribute numbers over", 0x17, 0x17, 0x19, 0x22, 0x39, 1, 1},
	{"18pt dark numbers", 0x17, 0x17, 0x19, 0x22, 0x39, 1, 1},
	{"18pt light numbers", 0x17, 0x17, 0x19, 0x22, 0x39, 1, 1},
	{"24pt large numbers gold", 0x1f, 0x1f, 0x19, 0x21, 0x39, 1, 1},
	{"24pt large numbers light", 0x1f, 0x1f, 0x19, 0x21, 0x39, 1, 1},
	{"Goudy12(18) inner emboss", 0x11, 0x11, 0xe, 0x21, 0xff, 1, 0},
	{"Goudy12(18) black", 0x11, 0x11, 0xe, 0x21, 0xff, 1, 0},
	{"Goudy12(18) yellow", 0x11, 0x11, 0xe, 0x21, 0xff, 1, 0},
	{"verdana_12_gold_black_outline", 0xe, 0xe, 0x22, 0x21, 0x7e, 1, 1},
	{"Celtic 10pt English", 0x11, 0x11, 0x1c, 0x21, 0x7a, 1, 0},
	{"Celtic 10pt French", 0x11, 0x11, 0x1c, 0x21, 0x7a, 1, 0},
	{"Celtic 18pt Black", 0x1f, 0x1f, 0x20, 0x21, 0x7a, 1, 0},
	{"Verdana 12 English", 0xe, 0xe, 0x22, 0x21, 0xff, 1, 0},
	{"Verdana 12 french", 0xe, 0xe, 0x22, 0x21, 0xff, 1, 0},
	{"Goudy18(27) white", 0x1a, 0x1a, 0x12, 0x21, 0xff, 1, 0},
	{"verdana12_reg_outline", 0x10, 0x10, 0x3c, 0x21, 0xff, 1, 1},
	{"Goudy14(22) white", 0x1a, 0x1a, 0x12, 0x21, 0xff, 1, 0},
	{"Goudy12 Bold Black", 0x11, 0x11, 0xe, 0x21, 0xff, 1, 0},
	{"Goudy12(18) target unit", 0x11, 0x11, 0xe, 0x21, 0xff, 1, 0},
}

// ProportionalFonts is the .fin registry of 0x4D6FE0 (0x624810(name, 1, 0)).
var ProportionalFonts = []string{
	"Goudy_bold_24", "Goudy_Bold_Gold_24", "Goudy_bold_20", "Goudy_bold_18", "Goudy_bold_10",
	"Times_10", "Goudy_10", "Goudy_bold_48", "Goudy_18", "Goudy_20", "goudy_bold_14",
	"goudy_bold_italic_12", "goudy_bold_italic_18", "goudy_bold_italic_24", "goudy_12",
	"goudy_italic_12", "dauphin_14_bold",
}

// StringTable is Resource\t_interf.txr: a Windows-1252 file with a section
// index (`SECTION|count` lines after two count lines, up to `#`) followed by
// one `globalId|SECTION|index|text` row per string. Text may contain `|`
// (plural groups such as `%1p{minute|minutes}`) and printf-like codes.
type StringTable struct {
	bySection map[string]map[int]string
	byID      map[int]string
	Sections  map[string]int // declared per-section counts
}

// ParseStringTable decodes a t_interf.txr / t_basic.txr image.
func ParseStringTable(b []byte) (*StringTable, error) {
	lines := text.SplitLines(text.DecodeWin1252(b))
	t := &StringTable{bySection: map[string]map[int]string{}, byID: map[int]string{}, Sections: map[string]int{}}
	i := 0
	for ; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "#" {
			i++
			break
		}
		if sec, cnt, ok := strings.Cut(lines[i], "|"); ok {
			n, err := strconv.Atoi(strings.TrimSpace(cnt))
			if err != nil {
				return nil, fmt.Errorf("resources: string table line %d: bad section count %q", i+1, lines[i])
			}
			t.Sections[strings.ToUpper(strings.TrimSpace(sec))] = n
		}
	}
	if len(t.Sections) == 0 {
		return nil, fmt.Errorf("resources: string table has no section index")
	}
	for ; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		f := strings.SplitN(lines[i], "|", 4)
		if len(f) != 4 {
			return nil, fmt.Errorf("resources: string table line %d: want id|SECTION|index|text, got %q", i+1, lines[i])
		}
		id, err1 := strconv.Atoi(strings.TrimSpace(f[0]))
		idx, err2 := strconv.Atoi(strings.TrimSpace(f[2]))
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("resources: string table line %d: bad numbers in %q", i+1, lines[i])
		}
		sec := strings.ToUpper(strings.TrimSpace(f[1]))
		m := t.bySection[sec]
		if m == nil {
			m = map[int]string{}
			t.bySection[sec] = m
		}
		m[idx] = f[3]
		t.byID[id] = f[3]
	}
	return t, nil
}

// Get returns the string of (section, index), section case-insensitive.
func (t *StringTable) Get(section string, index int) (string, bool) {
	if t == nil {
		return "", false
	}
	s, ok := t.bySection[strings.ToUpper(section)][index]
	return s, ok
}

// ByID returns a string by its global row id.
func (t *StringTable) ByID(id int) (string, bool) {
	if t == nil {
		return "", false
	}
	s, ok := t.byID[id]
	return s, ok
}

// Count is the number of decoded strings.
func (t *StringTable) Count() int { return len(t.byID) }

// UIAssets bundles everything the UI draws from: the INTERFAC.SET sprite
// tables, the int8x6 atlases, the fonts and the text table.
type UIAssets struct {
	FS       *vfs.FS
	Interfac *InterfacSet
	Strings  *StringTable
	Textures *TextureLoader

	mu      sync.Mutex
	atlases map[string]*image.NRGBA
	fonts   map[string]*UIFont
}

// OpenUIAssets loads INTERFAC.SET and t_interf.txr from fsys; atlases and
// fonts are decoded lazily.
func OpenUIAssets(fsys *vfs.FS, quality TextureQuality) (*UIAssets, error) {
	set, err := LoadInterfacSet(fsys)
	if err != nil {
		return nil, err
	}
	a := &UIAssets{FS: fsys, Interfac: set, Textures: NewTextureLoader(fsys, quality),
		atlases: map[string]*image.NRGBA{}, fonts: map[string]*UIFont{}}
	if b, err := fsys.ReadFile("Resource/t_interf.txr"); err == nil {
		if a.Strings, err = ParseStringTable(b); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Sprite looks up a sprite row in an INTERFAC.SET table.
func (a *UIAssets) Sprite(table, name string) (SpriteRow, bool) {
	return a.Interfac.Sprite(table, name)
}

// String returns UI text (section, index), or "" when absent.
func (a *UIAssets) String(section string, index int) string {
	s, _ := a.Strings.Get(section, index)
	return s
}

// Atlas decodes int8x6\<name> (extension optional) to straight-alpha RGBA.
func (a *UIAssets) Atlas(name string) (*image.NRGBA, error) {
	key := strings.ToLower(name)
	a.mu.Lock()
	defer a.mu.Unlock()
	if img, ok := a.atlases[key]; ok {
		return img, nil
	}
	tex, _, err := a.Textures.Load(name, "INT8X6")
	if err != nil {
		return nil, err
	}
	rgba, err := tex.RGBA()
	if err != nil {
		return nil, err
	}
	img := &image.NRGBA{Pix: rgba.Pix, Stride: rgba.Stride, Rect: rgba.Rect}
	a.atlases[key] = img
	return img, nil
}

// Font loads a registered font by name (case-insensitive).
func (a *UIAssets) Font(name string) (*UIFont, error) {
	key := strings.ToLower(name)
	a.mu.Lock()
	if f, ok := a.fonts[key]; ok {
		a.mu.Unlock()
		return f, nil
	}
	a.mu.Unlock()

	var f *UIFont
	for _, spec := range GridFonts {
		if strings.EqualFold(spec.Name, name) {
			img, err := a.Atlas(spec.Name)
			if err != nil {
				return nil, err
			}
			f = &UIFont{Font: MeasureGridFont(img, spec), Atlas: spec.Name, Grid: true}
			break
		}
	}
	if f == nil {
		b, err := a.FS.ReadFile(path.Join("font", name+".fin"))
		if err != nil {
			return nil, fmt.Errorf("resources: font %q: %w", name, err)
		}
		m, err := fontfmt.Parse(b)
		if err != nil {
			return nil, fmt.Errorf("resources: font %q: %w", name, err)
		}
		f = &UIFont{Font: m, Atlas: name}
	}
	a.mu.Lock()
	a.fonts[key] = f
	a.mu.Unlock()
	return f, nil
}

// MeasureGridFont reproduces 0x623E90: cells are walked left to right
// starting at (margin, margin) with step margin+cell, wrapping after PerRow
// cells or when the next cell would leave the atlas; each glyph rectangle is
// the tight box of non-transparent pixels (alpha != 0: 0x628490 tests
// (char)0x628940(px, fmt) != 0, the A byte of an A8R8G8B8 surface; 0x628940,
// 0x628490, i50) inside its cell.
func MeasureGridFont(img *image.NRGBA, s GridFontSpec) *Font {
	f := &Font{Name: s.Name, First: s.First, Last: s.Last, Spacing: s.Spacing}
	n := s.Last - s.First + 1
	f.Glyphs = make([]fontfmt.Glyph, n)
	opaque := func(x, y int) bool {
		if !image.Pt(x, y).In(img.Rect) {
			return false
		}
		return img.NRGBAAt(x, y).A != 0
	}
	cx, cy, col := s.Margin, s.Margin, 0
	minTop, maxBottom := s.CellH-1, 0
	for i := range n {
		right, bottom := s.CellW-1, s.CellH-1
		left, top := 0, 0
		// 0x628490: top, bottom, left, right edges in that order.
		found := false
		for y := top; y <= bottom && !found; y++ {
			for x := left; x <= right; x++ {
				if opaque(cx+x, cy+y) {
					top, found = y, true
					break
				}
			}
		}
		if !found {
			top = bottom
		}
		found = false
		y := bottom
		for ; y >= top && !found; y-- {
			for x := left; x <= right; x++ {
				if opaque(cx+x, cy+y) {
					bottom, found = y, true
					break
				}
			}
		}
		if !found {
			bottom = top
		}
		found = false
		for x := left; x <= right && !found; x++ {
			for y := top; y <= bottom; y++ {
				if opaque(cx+x, cy+y) {
					left, found = x, true
					break
				}
			}
		}
		if !found {
			left = right
		}
		found = false
		for x := right; x >= left && !found; x-- {
			for y := top; y <= bottom; y++ {
				if opaque(cx+x, cy+y) {
					right, found = x, true
					break
				}
			}
		}
		if !found {
			right = left
		}
		g := fontfmt.Glyph{YOffset: top, X1: cx + left, Y1: cy + top, X2: cx + right, Y2: cy + bottom,
			Width: right - left + 1, Height: bottom - top + 1}
		f.Glyphs[i] = g
		f.M0 = max(f.M0, g.Width)
		f.M1 = max(f.M1, g.Height)
		minTop = min(minTop, top)
		maxBottom = max(maxBottom, bottom)

		cx += s.Margin + s.CellW
		col++
		if img.Rect.Dx() < cx+s.CellW || col == s.PerRow {
			cx = s.Margin
			cy += s.Margin + s.CellH
			col = 0
		}
	}
	f.M2 = maxBottom - minTop + 1
	for i := range f.Glyphs {
		f.Glyphs[i].YOffset -= minTop
	}
	f.M3 = s.CellW // fallback when '1' is outside the range
	if one := '1' - s.First; one >= 0 && int(one) < n {
		f.M3 = f.Glyphs[one].Width
	}
	return f
}
