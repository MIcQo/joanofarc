package world

import (
	"joanofarc/internal/engine/rng"
	"joanofarc/internal/resources"
)

// MinutesPerDay is the length of the .day schedule's clock.
const MinutesPerDay = 1440

// DefaultGameMinutesPerSecond is the day-cycle speed [H: not decoded; one game
// minute per real second, i.e. a 24-minute day].
const DefaultGameMinutesPerSecond = 1.0

// DayCycle tracks the time of day against a .day schedule (doc 06 §5): the
// active light stage is the one whose [StartTime, StartTime+Duration) window
// contains the clock, wrapping at 1440 minutes.
type DayCycle struct {
	Schedule *resources.DaySchedule
	// Minute is the game clock in minutes since midnight (0 ≤ Minute < 1440).
	Minute float64
	// Speed is game minutes per real second.
	Speed float64
	stage int
}

// NewDayCycle starts the clock at the first stage's start time.
func NewDayCycle(s *resources.DaySchedule) *DayCycle {
	d := &DayCycle{Schedule: s, Speed: DefaultGameMinutesPerSecond, stage: -1}
	if s != nil && len(s.Stages) > 0 {
		d.Minute = float64(s.Stages[0].StartTime)
	}
	d.stage = d.find()
	return d
}

func (d *DayCycle) find() int {
	if d.Schedule == nil {
		return -1
	}
	for i, st := range d.Schedule.Stages {
		start := float64(st.StartTime)
		end := start + float64(st.Duration)
		m := d.Minute
		if m < start {
			m += MinutesPerDay
		}
		if m >= start && m < end {
			return i
		}
	}
	return -1
}

// Advance moves the clock by ms milliseconds of simulation time and reports
// whether the active stage changed.
func (d *DayCycle) Advance(ms int64) bool {
	d.Minute += float64(ms) / 1000 * d.Speed
	for d.Minute >= MinutesPerDay {
		d.Minute -= MinutesPerDay
	}
	prev := d.stage
	d.stage = d.find()
	return d.stage != prev
}

// Stage returns the active stage index (−1 when no stage covers the clock).
func (d *DayCycle) Stage() int { return d.stage }

// StageName returns the active light-stage name, or "".
func (d *DayCycle) StageName() string {
	if d.stage < 0 {
		return ""
	}
	return d.Schedule.Stages[d.stage].Name
}

// Precipitation kinds.
type Precipitation int

const (
	Clear Precipitation = iota
	Rain
	Snow
)

// Weather is the rain/snow state, rolled on the Sim stream whenever the day
// stage changes [H: roll timing and meaning of the two percentages]:
// rain falls when Range(100) < RainProbability, then snow likewise, and the
// intensity is the matching Percentage.
type Weather struct {
	Kind      Precipitation
	Intensity float32 // 0–100
}

// Roll draws a new weather state for schedule s.
func (w *Weather) Roll(s *resources.DaySchedule, sim *rng.LCG) {
	w.Kind, w.Intensity = Clear, 0
	if s == nil || sim == nil {
		return
	}
	if float32(sim.Range(100)) < s.RainProbability {
		w.Kind, w.Intensity = Rain, s.RainPercentage
		return
	}
	if s.SnowProbability > 0 && float32(sim.Range(100)) < s.SnowProbability {
		w.Kind, w.Intensity = Snow, s.SnowPercentage
	}
}

// Environment couples the day cycle with the weather it drives.
type Environment struct {
	Day     *DayCycle
	Weather Weather
}

// NewEnvironment builds the environment for a schedule and rolls the initial
// weather.
func NewEnvironment(s *resources.DaySchedule, sim *rng.LCG) *Environment {
	e := &Environment{Day: NewDayCycle(s)}
	e.Weather.Roll(s, sim)
	return e
}

// Tick advances one simulation step of ms milliseconds; the weather is rolled
// again when the light stage changes.
func (e *Environment) Tick(ms int64, sim *rng.LCG) {
	if e.Day.Advance(ms) {
		e.Weather.Roll(e.Day.Schedule, sim)
	}
}
