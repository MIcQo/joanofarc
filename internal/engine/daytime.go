package engine

import (
	"time"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// Time of day (i46 section 1).
//
// The clock DAT_00A47BB4 is game minutes since midnight. 0x476BB0 (first in
// the world block of 0x4E5FC0, before the script VM) adds
// 24/60/1000 * scaled dt ms (0.4 game minutes per second) while the game
// speed sys+0x44 is not 0; at 1440.0 it is set to calStart (+0x1C, the 5th
// argument of set_game_start_date) and the day tick 0x4953D0 increments the
// date. set_game_start_date (0x659550) sets the clock to
// clamp(minute, calStart, calEnd) and calls 0x4A5630, which snaps the light
// state to the last .day entry whose StartTime <= clock (entry 0 when none)
// and records it as the current entry (+0x4C6). Per frame 0x4A7F70 (camera
// update 0x5634E0) starts a linear blend (0x4B21A0) from the CURRENT light
// values to entry i over its Duration when start[i] <= clock <= start[i+1]
// (last entry: start <= clock) and i is not the current entry. So a mission
// starting at 720 shows Normal_12 unblended until 900, then blends to
// Normal_15 over 180 minutes.
const (
	dayMinutesPerMs = float32(24.0) / 60 / 1000 // 0x9D3D74 / 0x9CF9CC / 0x9CF778
	dayWrapMinute   = float32(1440)             // literal 1440.0 in 0x476BB0
	// defaultDayMinute is the clock of a session without set_game_start_date:
	// mission init 0x479720 -> 0x495290 sets the calendar clock DAT_00A47BB4
	// to 0.0, midnight [C: i53].
	defaultDayMinute = float32(0)
)

// dayClock is the engine side of the time of day: the live clock and the
// light schedule state of 0x4A5630 / 0x4A7F70.
type dayClock struct {
	sched *resources.DaySchedule
	// base + ms*dayMinutesPerMs is the clock; integer ms keep the minute
	// independent of the frame length (the original sums float32 per frame).
	base float32
	ms   int64
	// cur is the current schedule entry (+0x4C6 - 1).
	cur int
	// holding: the light state is still the entry snapped by 0x4A5630 (no
	// boundary crossed since), drawn as that stage without a blend.
	holding bool
}

func newDayClock(s *resources.DaySchedule, minute float32) *dayClock {
	d := &dayClock{sched: s}
	d.snap(minute)
	return d
}

// minute is DAT_00A47BB4.
func (d *dayClock) minute() float32 {
	return d.base + float32(float64(d.ms)*float64(dayMinutesPerMs))
}

// entryAt is the last schedule entry with StartTime <= m, -1 when none. The
// inclusive-both-ends test of 0x4A7F70 resolves to the same entry because
// the loop runs upward and the later match wins.
func (d *dayClock) entryAt(m float32) int {
	idx := -1
	if d.sched == nil {
		return idx
	}
	for i, s := range d.sched.Stages {
		if s.StartTime <= m {
			idx = i
		}
	}
	return idx
}

// snap is 0x4A5630: clock set to m, entry snapped wholesale.
func (d *dayClock) snap(m float32) {
	d.base, d.ms = m, 0
	d.cur = max(d.entryAt(m), 0)
	d.holding = true
}

// advance is 0x476BB0 for scaledMs game milliseconds; it reports whether the
// clock wrapped past 1440 (the day tick ran) and then the clock restarts at
// calStart.
func (d *dayClock) advance(scaledMs int64, calStart float32) bool {
	if scaledMs <= 0 {
		return false
	}
	d.ms += scaledMs
	if d.minute() >= dayWrapMinute {
		d.base, d.ms = calStart, 0
		return true
	}
	return false
}

// update is the entry test of 0x4A7F70: a new entry ends the hold.
func (d *dayClock) update() {
	if i := d.entryAt(d.minute()); i >= 0 && i != d.cur {
		d.cur, d.holding = i, false
	}
}

// forcedStage is the stage drawn unblended while holding ("" otherwise).
func (d *dayClock) forcedStage() string {
	if !d.holding || d.sched == nil || d.cur >= len(d.sched.Stages) {
		return ""
	}
	return d.sched.Stages[d.cur].Name
}

// lightMinute is the minute handed to the renderer's stateless blend
// (rendering.LightController.Evaluate: last entry with start <= minute,
// blended from the previous entry). Before the first entry of the day the
// original is still blending into the last entry (no entry matches, the
// current one stays), so the minute is moved past 1440 to land there [S: all
// shipped world .day schedules tile the day, start[i]+dur[i] = start[i+1]].
func (d *dayClock) lightMinute() float32 {
	m := d.minute()
	if d.sched != nil && len(d.sched.Stages) > 0 && m < d.sched.Stages[0].StartTime {
		m += dayWrapMinute
	}
	return m
}

// worldDayMinute returns the script's clock (set_game_start_date), or the
// default when the script never set it.
func worldDayMinute(ws *gscript.WorldState) float32 {
	if ws != nil && ws.DayClock {
		return ws.DayMinute
	}
	return defaultDayMinute
}

// nextGameDay is the day tick 0x4953D0: day + 1 with month and year carried
// [H: Gregorian month lengths via time.Date; the original derives month/year
// from a day count].
func nextGameDay(sd *[6]int) {
	if sd[0] == 0 {
		return
	}
	t := time.Date(sd[0], time.Month(sd[1]), sd[2], 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	sd[0], sd[1], sd[2] = t.Year(), int(t.Month()), t.Day()
}

// stepDayClock is 0x476BB0 for one world tick of dtMs scaled ms (the caller
// skips it while paused: speed 0 freezes the clock). It runs before the
// script VM, as in 0x4E5FC0. It reports whether the day tick 0x4953D0 ran
// (the clock wrapped; the caller then re-rolls the weather, 0x45B160).
func (pv *stagePreview) stepDayClock(ws *gscript.WorldState, dtMs int) bool {
	if pv == nil || pv.day == nil {
		return false
	}
	d := pv.day
	calStart := float32(0)
	if ws != nil && ws.DayClock {
		calStart = float32(ws.StartDate[4])
	}
	wrapped := d.advance(int64(dtMs), calStart)
	if wrapped && ws != nil {
		nextGameDay(&ws.StartDate)
	}
	pv.syncDayClock(ws)
	return wrapped
}

// syncDayLight applies a pending set_game_start_date snap (0x659550 ->
// 0x4A5630), runs the entry test of 0x4A7F70 and hands the light stage to the
// scene. It runs after the script VM.
func (pv *stagePreview) syncDayLight(ws *gscript.WorldState) {
	if pv == nil || pv.day == nil {
		return
	}
	d := pv.day
	if ws != nil && ws.DaySnap {
		ws.DaySnap = false
		d.snap(ws.DayMinute)
	}
	d.update()
	pv.syncDayClock(ws)
	if !pv.lightOverride && pv.stage != nil && pv.stage.Scene != nil {
		pv.stage.Scene.ForcedLightStage = d.forcedStage()
	}
}

// syncDayClock mirrors the clock into the script state and pv.minute.
func (pv *stagePreview) syncDayClock(ws *gscript.WorldState) {
	m := pv.day.minute()
	pv.minute = m
	if ws != nil && ws.DayClock {
		ws.DayMinute = m
	}
}

// setDayMinute restores a loaded clock (save section 1): the loader keeps
// the saved light blocks, which the port approximates with a snap [PORT].
func (pv *stagePreview) setDayMinute(ws *gscript.WorldState, m float32) {
	if pv.day == nil {
		pv.minute = m
		return
	}
	pv.day.snap(m)
	if ws != nil {
		ws.DayClock, ws.DayMinute, ws.DaySnap = true, m, false
	}
	if pv.stage != nil && pv.stage.Scene != nil && pv.stage.Scene.Lights != nil {
		pv.stage.Scene.Lights.ResetWeather() // 0x41EA60 re-initialises the light object
	}
	pv.syncDayLight(ws)
}

// lights is the stage's light controller (nil headless).
func (pv *stagePreview) lights() *rendering.LightController {
	if pv == nil || pv.stage == nil || pv.stage.Scene == nil {
		return nil
	}
	return pv.stage.Scene.Lights
}

// weatherRecord is the live weather blend record (section 16 record 10).
func (pv *stagePreview) weatherRecord() (rendering.WeatherRecord, bool) {
	lc := pv.lights()
	if lc == nil {
		return rendering.WeatherRecord{}, false
	}
	return lc.WeatherRecord(), true
}

// restoreWeatherRecord puts a loaded weather record back at the light minute.
func (pv *stagePreview) restoreWeatherRecord(r rendering.WeatherRecord) {
	if lc := pv.lights(); lc != nil {
		lc.RestoreWeatherRecord(r, pv.renderMinute())
	}
}

// renderMinute is the minute the renderer evaluates the light schedule at.
func (pv *stagePreview) renderMinute() float32 {
	if pv == nil {
		return defaultDayMinute
	}
	if pv.day == nil {
		return pv.minute
	}
	return pv.day.lightMinute()
}

// jumpDay moves a running clock to pv.minute (the preview's time-of-day
// hotkeys) as a time set would: snap, no blend.
func (pv *stagePreview) jumpDay() {
	if pv.day == nil {
		return
	}
	pv.day.snap(pv.minute)
	var ws *gscript.WorldState
	if pv.mission != nil && pv.mission.script != nil {
		ws = pv.mission.script.State()
	}
	if ws != nil && ws.DayClock {
		ws.DayMinute = pv.minute
	}
	pv.syncDayLight(ws)
}
