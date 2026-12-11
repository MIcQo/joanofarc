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
// kind 0 = new mission, 1 = load a save record, 2 = next-mission transition
// (phase 4 waits 5000 ms, then phase 7) [C]. A transition starting in phase 4
// is unreachable (no writer of kind 2) [S: i37 sec 5].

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
	LoadKindNew        = 0
	LoadKindSave       = 1
	LoadKindTransition = 2
)

var loadPhaseMS = [...]int64{LoadPicture: 3000, LoadTitle: 1000, LoadName: 1000, LoadFadeOut: 2000,
	LoadFrame: 1000, LoadFade: 2000, LoadHold: 500}

const loadTransitionWaitMS = 5000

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
	m := &LoadingModel{Mission: mission, Kind: kind}
	if kind == LoadKindTransition {
		m.Phase = LoadFrame
	}
	return m
}

// NeedsLoad reports that the loader must run now (once): phase 5, or phase 4 of
// a transition (the original loaded it in mode 13's input already).
func (m *LoadingModel) NeedsLoad() bool {
	if m.loaded {
		return false
	}
	return m.Phase == LoadRun || (m.Kind == LoadKindTransition && m.Phase == LoadFrame)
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
	case LoadFrame:
		if m.Kind == LoadKindTransition {
			if m.loaded && m.PhaseMS >= loadTransitionWaitMS {
				m.Phase, m.PhaseMS = LoadHold, 0
			}
			return
		}
	}
	if m.PhaseMS >= loadPhaseMS[m.Phase] {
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
	if m.Phase >= LoadTitle {
		out.SpriteTint(5, tbl, "title", 416, 72, White)
	}
	if m.Phase >= LoadName {
		nx := 276
		if m.Mission == 6 {
			nx = 152
		}
		out.SpriteTint(5, tbl, "name", nx, 352, White)
		if m.Mission == 5 && m.S5Part > 0 {
			out.SpriteTint(5, tbl, fmt.Sprintf("s5-part%d", m.S5Part), 320, 428, White)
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
	if m.Phase >= LoadFrame && m.Phase <= LoadFade {
		c := White
		if m.Phase == LoadFrame { // frame fades in over its 1000 ms [C: i37 sec 5]
			c = color.NRGBA{255, 255, 255, uint8(ramp(m.PhaseMS, 1000))}
		}
		if m.Phase == LoadFade {
			c = color.NRGBA{255, 255, 255, uint8(255 - ramp(m.PhaseMS, 2000))}
		}
		out.SpriteTint(5, "SL_COM", "bg", 408, 710, c)
		out.SpriteTint(5, "SL_COM", "frame", 410, 712, c)
		out.Text(5, FontLoading, a.String("SCELOAD", 1), 450, 744, c)
		if m.Phase >= LoadRun {
			out.SpriteTint(5, "SL_COM", "bar", m.Progress*2+405, 708, c)
		}
	}
	if m.Phase == LoadHold {
		out.Rect(6, 0, 0, 1024, 768, color.NRGBA{0, 0, 0, uint8(ramp(m.PhaseMS, 500))})
	}
	return out
}
