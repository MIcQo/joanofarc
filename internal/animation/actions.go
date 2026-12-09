package animation

import (
	"fmt"
	"sort"
	"strings"

	"joanofarc/internal/resources"
)

// Action is one action-table row (STD.SET, e.g. JOAN) bound to its clip and
// hit script. UPPERFILE names the clip library and UPPERNAME the clip; they
// are not an upper-body mask (S05 §3c).
//
// START_TIME and END_TIME are not a clip sub-range (the S05 §3c guess): the
// data rules it out, since finishers such as COMBO AB/AAB/BBBBB have END_TIME
// 0 and looping idles and walks have 500/700. They look like the combo /
// interrupt window that combat (M9) owns, so the whole clip plays and the two
// values are passed through unchanged in Row.
type Action struct {
	Row     resources.ActionRow
	Library *Library // nil when UPPERFILE does not resolve
	Clip    Clip
	HasClip bool
	Hit     *HitScript // nil when SCRIPT is empty or not in animscr.res
}

// BlendMs returns the cross-fade into this action (BLEND_TIME).
func (a *Action) BlendMs() int { return a.Row.BlendTime }

// DurationMs returns the clip length in whole ms (rounded down).
func (a *Action) DurationMs() int { return int(a.Clip.DurationMs()) }

// ActionKey selects an action. Empty fields match anything; comparison
// ignores case.
type ActionKey struct {
	AnimCode  string // ANIM_CODE (DEFAULT, …)
	Position  string // POSITION (STAND, JUMP, …)
	Movement  string // MOVEMENT (IDLE, WALK, ATTACK, H_RUN, …)
	Combo     string // COMBO (A, AB, …)
	ItemUsing string // ITEM_USING (1SWORD, …)
}

func (k ActionKey) matches(r *resources.ActionRow) bool {
	eq := func(want, have string) bool {
		return want == "" || strings.EqualFold(strings.TrimSpace(want), strings.TrimSpace(have))
	}
	return eq(k.AnimCode, r.AnimCode) && eq(k.Position, r.Position) && eq(k.Movement, r.Movement) &&
		eq(k.Combo, r.Combo) && eq(k.ItemUsing, r.ItemUsing)
}

// ActionSet is a character's resolved action table.
type ActionSet struct {
	Code    string
	Actions []*Action
}

// Find returns the first action in table order that matches k. A key with
// an empty Combo prefers a row whose COMBO is empty (IDLE vs. ATTACK rows).
func (s *ActionSet) Find(k ActionKey) (*Action, bool) {
	var first *Action
	for _, a := range s.Actions {
		if !k.matches(&a.Row) {
			continue
		}
		if k.Combo != "" || strings.TrimSpace(a.Row.Combo) == "" {
			return a, true
		}
		if first == nil {
			first = a
		}
	}
	return first, first != nil
}

// Libraries returns the distinct clip libraries the set uses.
func (s *ActionSet) Libraries() []*Library {
	seen := map[*Library]bool{}
	var out []*Library
	for _, a := range s.Actions {
		if a.Library != nil && !seen[a.Library] {
			seen[a.Library] = true
			out = append(out, a.Library)
		}
	}
	return out
}

// LoopsByDefault reports whether an action's MOVEMENT is a cyclic one
// (idles, guards, locomotion) that a preview should loop [H]: the original
// decides per task, which is M9's business.
func LoopsByDefault(movement string) bool {
	m := strings.ToUpper(strings.TrimSpace(movement))
	for _, p := range []string{"IDLE", "H_IDLE", "C_IDLE", "SHTIDLE", "GUARD", "WALK", "RUN", "MOVE_", "H_WALK", "H_RUN", "H_BACK"} {
		if strings.HasPrefix(m, p) {
			return true
		}
	}
	return false
}

// EventKind classifies a timed action event.
type EventKind uint8

const (
	EventSound        EventKind = iota // SOUND/SOUND_TIME or SOUND2/SOUNDTIME2
	EventForceStart                    // hit script StartForceTime (knock-back force applies)
	EventHitStart                      // hit window opens
	EventHitEnd                        // hit window closes
	EventEmitterStart                  // hit script emitter block starts (particle system)
	EventEmitterEnd                    // hit script emitter block ends
)

// Event is something an action does at a time in ms since it started.
type Event struct {
	Kind  EventKind
	AtMs  int
	Name  string // sound code or emitter file name
	Index int    // sound slot (1, 2) or emitter block index
}

// Events returns the action's timed events in time order. Negative sound
// times (-1 on walk/run rows: footsteps) are not timed events [S] and are
// left to locomotion.
func (a *Action) Events() []Event {
	var ev []Event
	if s := strings.TrimSpace(a.Row.Sound1); s != "" && a.Row.SoundTime1 >= 0 {
		ev = append(ev, Event{Kind: EventSound, AtMs: a.Row.SoundTime1, Name: s, Index: 1})
	}
	if s := strings.TrimSpace(a.Row.Sound2); s != "" && a.Row.SoundTime2 >= 0 {
		ev = append(ev, Event{Kind: EventSound, AtMs: a.Row.SoundTime2, Name: s, Index: 2})
	}
	if h := a.Hit; h != nil {
		start, end := h.Window(a.DurationMs())
		ev = append(ev,
			Event{Kind: EventForceStart, AtMs: h.StartForceTime},
			Event{Kind: EventHitStart, AtMs: start},
			Event{Kind: EventHitEnd, AtMs: end})
		if h.EmitterFlag != 0 {
			for i, e := range h.Emitters {
				if !e.Used() {
					continue
				}
				ev = append(ev,
					Event{Kind: EventEmitterStart, AtMs: e.StartTime, Name: e.FileName, Index: i},
					Event{Kind: EventEmitterEnd, AtMs: e.EndTime, Name: e.FileName, Index: i})
			}
		}
	}
	sort.SliceStable(ev, func(i, j int) bool { return ev[i].AtMs < ev[j].AtMs })
	return ev
}

// EventsIn returns the events whose time falls in a step's spans [from, to).
// The time-0 events fire on the first Advance after Play.
func (a *Action) EventsIn(st Step) []Event {
	all := a.Events()
	var out []Event
	for _, sp := range st.Spans() {
		for _, e := range all {
			if t := float32(e.AtMs); t >= sp[0] && t < sp[1] {
				out = append(out, e)
			}
		}
	}
	return out
}

// LibraryLoader returns a clip library by UPPERFILE name.
type LibraryLoader func(name string) (*Library, error)

// NewActionSet resolves action rows: each row's library (UPPERFILE), clip
// (UPPERNAME, case-insensitive) and hit script (SCRIPT). Unresolved rows are
// kept (HasClip false / Hit nil) and listed in the returned problems.
func NewActionSet(code string, rows []resources.ActionRow, libs LibraryLoader, scripts *resources.AnimScriptCatalogue) (*ActionSet, []error) {
	set := &ActionSet{Code: code}
	var problems []error
	for _, r := range rows {
		a := &Action{Row: r}
		if file := strings.TrimSpace(r.UpperFile); file != "" {
			lib, err := libs(file)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s %s/%s: %w", code, r.Movement, r.Combo, err))
			} else {
				a.Library = lib
				a.Clip, a.HasClip = lib.Clip(r.UpperName)
				if !a.HasClip {
					problems = append(problems, fmt.Errorf("%s %s/%s: clip %q not in %s", code, r.Movement, r.Combo, r.UpperName, lib.Name))
				}
			}
		}
		if sc := strings.TrimSpace(r.Script); sc != "" && scripts != nil {
			if s, ok := scripts.ByCode(sc); ok {
				a.Hit = &HitScript{AnimScript: s}
			} else {
				problems = append(problems, fmt.Errorf("%s %s/%s: hit script %q not in animscr.res", code, r.Movement, r.Combo, sc))
			}
		}
		set.Actions = append(set.Actions, a)
	}
	return set, problems
}
