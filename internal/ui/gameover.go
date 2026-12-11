package ui

import "image/color"

// game_over (ctor 0x6B6C10, show 0x6B8AF0, input 0x6B7D50, animation 0x6B7F20,
// draw 0x6B7160) [C docs/ghidra/i15-frontend.md Q8a]. Raised by the script
// command call_gameover_msg("text"). Three 200x24 text buttons at (ox+300,
// oy+480/520/560) of the centred 800x600 panel (ox,oy) = (112,84), enabled when
// the intro animation reaches its text stage 4. The animation ticks every 51 ms
// through a bit mask of title layers [S]; the exact tick on which the text
// stage rises is a 50 ms tick, text from stage 1, buttons at stage 4 [C: i37 sec 4];
// the title layers are drawn at their sprite size instead of the original's
// stretch to 720..1080 px [C: i37 sec 4].

// Game-over buttons.
const (
	GOIDRestart = "restart"
	GOIDLoad    = "load"
	GOIDQuit    = "quit"
)

const goTickMS = 51

var goMasks = [...]int{0x1, 0x3, 0x7, 0xF, 0x1F, 0x1E, 0x1C, 0x18, 0x20}

var goLayerAlpha = [5]uint8{0xFF, 0xCC, 0xB2, 0x99, 0x7F}

// GameOverModel is the interface state.
type GameOverModel struct {
	Text   string
	TimeMS int64
	Hover  string
}

// NewGameOver starts the intro animation.
func NewGameOver(text string) *GameOverModel { return &GameOverModel{Text: text} }

// Advance adds dtMS.
func (g *GameOverModel) Advance(dtMS int64) { g.TimeMS += dtMS }

func (g *GameOverModel) tick() int { return int(g.TimeMS / goTickMS) }

// Mask is the +0x9E2 layer bit mask of the current tick.
func (g *GameOverModel) Mask() int {
	t := g.tick()
	if t < len(goMasks) {
		return goMasks[t]
	}
	if (t-len(goMasks))%2 == 0 {
		return 0x40
	}
	return 0x60
}

// Stage is +0x9E3, the text fade stage 0..4 [C: i37 sec 4].
func (g *GameOverModel) Stage() int { return max(0, min(4, g.tick()-3)) }

// Ready reports that the buttons are shown and clickable (stage 4).
func (g *GameOverModel) Ready() bool { return g.Stage() == 4 }

func goOrigin(l Layout) (int, int) { return l.Center800() }

// GameOverButtons are the hit rectangles (none before stage 4).
func GameOverButtons(a Assets, l Layout, g *GameOverModel) []Button {
	if !g.Ready() {
		return nil
	}
	ox, oy := goOrigin(l)
	var bs []Button
	for i, id := range []string{GOIDRestart, GOIDLoad, GOIDQuit} {
		bs = append(bs, Button{ID: id, Rect: Rect{ox + 300, oy + 480 + 40*i, 200, 24}, Label: a.String("GAMEOVER", i+1)})
	}
	return bs
}

// BuildGameOver draws the dimmed world's overlay.
func BuildGameOver(a Assets, l Layout, g *GameOverModel) *DrawList {
	out := &DrawList{}
	out.Rect(3, 0, 0, l.W, l.H, color.NRGBA{0, 0, 0, 0x66}) // original draws no dim rectangle [C: i37 sec 4]; Go keeps it
	mask := g.Mask()
	for i := 0; i < 5; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		name, w, h := "g100", 1024, 137
		if i == 0 {
			name, w, h = "g50", 600, 80
		}
		out.SpriteTint(3, "GAMEOVER", name, (l.W-w)/2, (l.H-h)/2, color.NRGBA{255, 255, 255, goLayerAlpha[i]})
	}
	if mask&0x60 != 0 { // i15 Q8a: 0x20/0x40/0x60 all glow. GGLOW 640x120 at (-20,-20) of the title
		al := map[int]uint8{0x20: 0x7F, 0x40: 0xBF, 0x60: 0xFF}[mask&0x60]
		out.SpriteTint(3, "GAMEOVER", "gglow", (l.W-600)/2-20, (l.H-80)/2-20, color.NRGBA{255, 255, 255, al})
	}
	ox, oy := goOrigin(l)
	if st := g.Stage(); st >= 1 && g.Text != "" {
		al := min(255, (st*25+25)*255/100)
		out.TextBoxEx(3, FontScreenResult, g.Text, ox+60, oy+366, 680, AlignCenter, color.NRGBA{255, 255, 255, uint8(al)}, 2, 0)
	}
	for _, b := range GameOverButtons(a, l, g) {
		// i28 Q4 (0x6B82D0): same font in every state; hover is the MBUT_MOT marks.
		out.BoxText(3, FontScreenBlack, b.Label, b.Rect.X, b.Rect.Y, b.Rect.X+b.Rect.W-1, b.Rect.Y+b.Rect.H-1, White)
	}
	return out
}
