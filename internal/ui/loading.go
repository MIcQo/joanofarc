package ui

import (
	"fmt"
	"image/color"
)

// Scenario loading screen (mode 12: textures 0x755E30, draw 0x756430, state
// machine 0x75F180) [C docs/ghidra/i15-frontend.md Q7]. Nine presentation
// phases advance on timestamps: 0 picture 3000 ms, 1 + title 1000, 2 + name
// 1000, 3 fade-out 2000, 4 the LOADING frame 1000, 5 loader runs (progress bar,
// ends when the load is done), 6 fade 2000, 7 hold 500, 8 -> setter(9). Load
// kind 0 = new mission, 1 = load a save record. Kind 2 (a transition that waits
// 5000 ms in phase 4) has no writer in the executable and is not ported [S: i37 sec 5].

// Loading phases.
const (
	LoadPicture = iota
	LoadTitle
	LoadName
	LoadFadeOut
	LoadFrame
	LoadRun
	LoadFade
	LoadHold
	LoadDone
)

// Load kinds (obj+0x8F).
const (
	LoadKindNew  = 0
	LoadKindSave = 1
)

var loadPhaseMS = [...]int64{LoadPicture: 3000, LoadTitle: 1000, LoadName: 1000, LoadFadeOut: 2000,
	LoadFrame: 1000, LoadFade: 2000, LoadHold: 500}

// LoadProgress is the progress percentage of 0x75F3C0 (integer math): base,
// steps, the current step (1-based), the sub-step count and current sub-step,
// clamped to 0..100 [C: i36 sec 3.8].
func LoadProgress(base, steps, step, subSteps, sub int) int {
	pct := base
	if steps != 0 {
		rem := 100 - base
		pct = base + rem*(step-1)/steps
		if subSteps != 0 {
			pct += ((rem / steps) * (sub - 1)) / subSteps
		}
	}
	return max(0, min(100, pct))
}

// FontLoading is the font of the LOADING caption [C i22 B2: 0x75987D/0x75A86E/0x75B947].
const FontLoading = "Goudy_bold_18"

// LoadingModel is the loading screen object (0xA58F90).
type LoadingModel struct {
	Mission int // DAT_00A58FA7 (or the save record's mission); outside 1..8 draws M1
	Kind    int
	S5Part  int // obj+0x8E: mission 5 only [?]
	Phase   int
	PhaseMS int64
	// Progress is obj+0x6D, 0..100.
	Progress int
	loaded   bool
}

// NewLoading returns the model at its first phase.
func NewLoading(mission, kind int) *LoadingModel {
	return &LoadingModel{Mission: mission, Kind: kind}
}

// NeedsLoad reports that the loader must run now (once): phase 5.
func (m *LoadingModel) NeedsLoad() bool {
	if m.loaded {
		return false
	}
	return m.Phase == LoadRun
}

// Loaded records that the loader returned: the bar is full; phase 5 goes on to
// the fade.
func (m *LoadingModel) Loaded() {
	m.loaded, m.Progress = true, 100
	if m.Phase == LoadRun {
		m.Phase, m.PhaseMS = LoadFade, 0
	}
}

// Finished is phase 8: the engine requests mode 9.
func (m *LoadingModel) Finished() bool { return m.Phase >= LoadDone }

// Advance adds dtMS to the current phase and moves on at its threshold.
func (m *LoadingModel) Advance(dtMS int64) {
	m.PhaseMS += dtMS
	switch m.Phase {
	case LoadRun, LoadDone:
		return
	}
	if m.PhaseMS >= loadPhaseMS[m.Phase] {
		if m.Phase == LoadFrame {
			m.Progress = 0 // phase 4 ends by zeroing +0x6D, +0x71, +0x8A [C: i37 sec 5]
		}
		m.Phase, m.PhaseMS = m.Phase+1, 0
	}
}

func missionTable(n int) string {
	if n < 1 || n > 8 {
		n = 1
	}
	return fmt.Sprintf("M%d", n)
}

// BuildLoading is the draw list of the current phase. The original keeps the
// SL_BG1 frame, title, name and (from phase 3) the mission picture on screen
// through phases 4..7 [C 0x756430: every phase block draws bg/scr/title/name];
// phases 0..2 cover the picture area with an opaque black rect, phase 3 lifts
// it (alpha 255 - ftol, a fade-IN of the picture), phase 7 fades the whole
// screen to black over 500 ms (rect (0,0,1024,768), alpha ramp rising, t/500*255 [C: i37 sec 5])
// before mode 9, so there is no black gap between loading and the mission.
func BuildLoading(a Assets, l Layout, m *LoadingModel) *DrawList {
	out := &DrawList{}
	out.Rect(1, 0, 0, l.W, l.H, color.NRGBA{0, 0, 0, 255})
	ramp := func(ms, dur int64) int { return int(max(0, min(255, ms*255/dur))) }
	tbl := missionTable(m.Mission)
	out.SpriteTint(5, tbl, "scr", 0, 194, White)
	out.SpriteTint(1, "SL_BG1", "bg", 0, 0, White)
	// title / name fade in over their own phase (alpha ftol(t/1000*255)), opaque after [C: i37 sec 5].
	fade := func(phase int) color.NRGBA {
		if m.Phase == phase {
			return color.NRGBA{255, 255, 255, uint8(ramp(m.PhaseMS, 1000))}
		}
		return White
	}
	if m.Phase >= LoadTitle {
		out.SpriteTint(5, tbl, "title", 416, 72, fade(LoadTitle))
	}
	if m.Phase >= LoadName {
		nx := 276
		if m.Mission == 6 {
			nx = 152
		}
		out.SpriteTint(5, tbl, "name", nx, 352, fade(LoadName))
		if m.Mission == 5 && m.S5Part > 0 {
			out.SpriteTint(5, tbl, fmt.Sprintf("s5-part%d", m.S5Part), 320, 428, fade(LoadName))
		}
	}
	// Black cover of the picture area (0,194)-(1023,581): opaque until phase 3.
	cover := 0
	switch {
	case m.Phase < LoadFadeOut:
		cover = 255
	case m.Phase == LoadFadeOut:
		cover = 255 - ramp(m.PhaseMS, 2000)
	}
	if cover > 0 {
		out.Rect(5, 0, 194, 1024, 388, color.NRGBA{0, 0, 0, uint8(cover)})
	}
	if m.Phase >= LoadFrame && m.Phase <= LoadHold {
		// Phase 4 fades bg, frame and caption in; phase 5 draws bg cropped to the
		// progress; phase 6 fades only the caption; phase 7 has no caption [C: i37 sec 5].
		c, cc := White, White
		switch m.Phase {
		case LoadFrame:
			c = color.NRGBA{255, 255, 255, uint8(ramp(m.PhaseMS, 1000))}
			cc = c
		case LoadFade:
			cc = color.NRGBA{255, 255, 255, uint8(255 - ramp(m.PhaseMS, 2000))}
		}
		// Phases 4 and 5 crop bg to the progress (ftol(p/100*200+4) x 28,
		// 0x759235 and 0x75974A both push the crop): the bar fades in empty
		// in phase 4 instead of showing full and resetting at phase 5.
		if m.Phase == LoadFrame || m.Phase == LoadRun {
			out.SpriteCrop(5, "SL_COM", "bg", 408, 710, m.Progress*2+4, 28)
			out.Cmds[len(out.Cmds)-1].Color = c
		} else {
			out.SpriteTint(5, "SL_COM", "bg", 408, 710, c)
		}
		out.SpriteTint(5, "SL_COM", "frame", 410, 712, c)
		if m.Phase != LoadHold {
			out.Text(5, FontLoading, a.String("SCELOAD", 1), 450, 744, cc)
		}
		if m.Phase == LoadRun {
			out.SpriteTint(5, "SL_COM", "bar", m.Progress*2+405, 708, White)
		}
	}
	if m.Phase == LoadHold {
		out.Rect(6, 0, 0, 1024, 768, color.NRGBA{0, 0, 0, uint8(ramp(m.PhaseMS, 500))})
	}
	return out
}
