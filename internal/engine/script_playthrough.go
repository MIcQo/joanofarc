package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"sort"
	"strings"

	"joanofarc/internal/entities"
	fscript "joanofarc/internal/format/script"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/world"
)

// ScriptReport is the outcome of running one shipped scenario script through
// the engine hosts on a synthetic clock (M8b acceptance, docs/09 testing).
type ScriptReport struct {
	Script  string // VFS path
	Mission int    // campaign step whose world supplies the places (0 = none)
	Ticks   int    // simulation ticks run
	Clock   int64  // script clock at the end, ms

	Calls   map[string]int // built-in calls by name
	Unimpl  map[string]int // calls to built-ins without a handler or host support
	Err     string         // VM error
	Panic   string         // recovered panic
	Digest  string         // fingerprint of world state, units and call counts
	Result  int            // 0 running, 1 won, 2 lost (battle+0x308)
	Over    bool           // mission-win sequence started
	Records []string       // end-condition records at the end
	Mode    string         // plain, oracle or force (PlaythroughOptions.Mode)
	Gold    int            // end-condition gold paid (mission purse)
	XP      int            // end-condition experience paid
	Include bool           // sub-script (_tactic, _finish, ...): normally run through its entry script
}

// EndReached reports whether the original driver's end handling fired: a
// result of won or lost, or the mission-win sequence.
func (r ScriptReport) EndReached() bool { return r.Result != 0 || r.Over }

// PlaythroughOptions configures RunScriptPlaythrough.
type PlaythroughOptions struct {
	Minutes int    // simulated minutes at the fixed 30 Hz tick (default 30)
	Seed    uint32 // script RNG seed
	// Oracle stands in for the player and the fight: every 2 s of script time
	// the main character is moved to the next place of the mission and one
	// hostile unit is killed, so scripts that wait on movement or kills can
	// advance. It reaches end conditions that need only those two things.
	Oracle bool
	// ForceWin holds every type-0 (primary) end condition at WIN from halfway through
	// the run, which proves the driver's win path (reward payout, win delay,
	// mission-over) against the script's real records.
	ForceWin bool
}

// Mode names the options for reports.
func (o PlaythroughOptions) Mode() string {
	switch {
	case o.ForceWin:
		return "force"
	case o.Oracle:
		return "oracle"
	}
	return "plain"
}

// oracleEveryTicks is the oracle's step: 2 s at 30 Hz.
const oracleEveryTicks = 2 * TickHz

// ListScenarioScripts returns the VFS paths of every shipped scenario .sce, sorted.
func ListScenarioScripts(fsys *vfs.FS) []string {
	var out []string
	for _, e := range fsys.Glob(".sce") {
		if strings.HasPrefix(strings.ToLower(e.RelPath), "script/scenario/") {
			out = append(out, e.RelPath)
		}
	}
	sort.Strings(out)
	return out
}

// RunScriptPlaythrough loads script scriptPath through the script-driven
// population path (the .UNI pass seeds the map units as recnos 1..N and the
// places, then the script's first pass continues at N+1), then ticks the VM
// with the engine hosts for up to opts.Minutes of simulated time. Blocking
// WAITs settle by themselves: the host clock moves 33/33/34 ms a tick, so
// pause_script, titles and the cut-scene wipe (1.5 s, 750 ms black hold, 1.5 s)
// follow the original timings, while dialogs (typewriter) and the brief, buy
// and letter interfaces, which the player closes, are dismissed on the next
// tick (the harness has no UI). Nothing plays the mission, so a script that
// waits for units to fight or walk stays blocked there.
func RunScriptPlaythrough(fsys *vfs.FS, scriptPath string, opts PlaythroughOptions) (rep ScriptReport) {
	base := resources.ScriptBaseName(scriptPath)
	want := strings.SplitN(base, "_", 2)[0]
	var w *world.World
	mission := 0
	for n := 1; n <= 8; n++ {
		step, err := resources.LoadScenarioStep(fsys, resources.ScenarioStepPath(n))
		if err != nil || step == nil {
			continue
		}
		if strings.EqualFold(resources.ScriptBaseName(step.ScriptFileName), want) {
			if mw, err := world.LoadMission(fsys, n); err == nil && mw.Step != nil {
				w, mission = mw, n
			}
			break
		}
	}
	return runScriptPlaythrough(fsys, scriptPath, w, mission, opts)
}

func runScriptPlaythrough(fsys *vfs.FS, scriptPath string, w *world.World, mission int, opts PlaythroughOptions) (rep ScriptReport) {
	if opts.Minutes <= 0 {
		opts.Minutes = 30
	}
	rep = ScriptReport{Mode: opts.Mode(), Script: scriptPath, Mission: mission, Calls: map[string]int{}, Unimpl: map[string]int{}}
	base := resources.ScriptBaseName(scriptPath)
	rep.Include = strings.Contains(base, "_")
	defer func() {
		if r := recover(); r != nil {
			rep.Panic = fmt.Sprint(r)
		}
	}()

	if w == nil {
		w = &world.World{}
	}
	host, err := newUnitsHost(fsys, entities.NewWorldEntities())
	if err != nil {
		rep.Err = err.Error()
		return rep
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var unimpl []string
	m, err := newMissionScript(scriptPath, fsys.ReadFile, w, host, opts.Seed, log, nil, func(c *gscript.Config) {
		c.Trace = func(name string, _ []gscript.Value) { rep.Calls[name]++ }
		c.Unimpl = func(_ int, name string) { unimpl = append(unimpl, name) }
	})
	if err != nil {
		rep.Err = err.Error()
		return rep
	}
	var spots [][2]float32
	for _, st := range w.Stages {
		for _, pd := range st.Places {
			if !pd.Facility {
				spots = append(spots, [2]float32{st.Origin[0] + pd.X, st.Origin[1] + pd.Y})
			}
		}
	}
	maxTicks := opts.Minutes * 60 * TickHz
	for tick := uint64(0); int(tick) < maxTicks; tick++ {
		if opts.ForceWin && int(tick) >= maxTicks/2 {
			st := m.State()
			for i := 0; i < st.EndCount; i++ {
				if st.EndCond[i].Type == gscript.EndPrimary {
					st.EndCond[i].Finish = 1
				}
			}
		}
		if opts.Oracle && tick > 0 && tick%oracleEveryTicks == 0 {
			m.oracleStep(spots, int(tick/oracleEveryTicks))
		}
		if err := m.tick(int(TickDeltaMS(tick))); err != nil {
			rep.Err = err.Error()
			break
		}
		rep.Ticks++
		if m.State().Result != 0 {
			break
		}
	}
	for _, name := range unimpl {
		rep.Unimpl[name] = rep.Calls[name]
	}
	st := m.State()
	rep.Clock, rep.Result, rep.Over = m.Clock(), st.Result, st.MissionOver
	rep.Gold, rep.XP = st.GoldPaid, st.XPPaid
	for i := 0; i < st.EndCount; i++ {
		e := st.EndCond[i]
		rep.Records = append(rep.Records, fmt.Sprintf("#%d type=%d finish=%d enabled=%d desc=%v %q", i+1, e.Type, e.Finish, e.Enabled, e.DescSet, e.Desc))
	}
	h := sha256.New()
	fmt.Fprint(h, st.Digest(), rep.Ticks, rep.Err)
	for _, k := range slices.Sorted(maps.Keys(rep.Calls)) {
		fmt.Fprint(h, k, rep.Calls[k])
	}
	for rec := int32(1); rec <= int32(m.ents.Units.Slots()); rec++ {
		if u, ok := m.ents.Units.Get(rec); ok {
			fmt.Fprint(h, rec, u.X, u.Y, u.Z, u.Heading, u.NationID, u.HP)
		}
	}
	rep.Digest = hex.EncodeToString(h.Sum(nil)[:8])
	return rep
}

// UnregisteredBuiltins lists the table's built-ins that have no handler.
func UnregisteredBuiltins() []string {
	reg, _ := gscript.Core()
	var out []string
	for _, b := range fscript.Builtins {
		if _, ok := reg[b.ID]; !ok && b.Name != "" {
			out = append(out, b.Name)
		}
	}
	return out
}

// UnregisteredInScripts counts, per built-in without a handler, its uncommented
// call sites in the given scripts (a static scan, so it also covers calls the
// playthrough never reached).
func UnregisteredInScripts(fsys *vfs.FS, scripts []string) map[string]int {
	missing := UnregisteredBuiltins()
	out := map[string]int{}
	for _, sp := range scripts {
		src, err := fsys.ReadFile(sp)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(strings.ToLower(string(src)), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			if i := strings.Index(line, "//"); i >= 0 {
				line = line[:i]
			}
			for _, name := range missing {
				out[name] += strings.Count(line, `"`+name+`"`)
			}
		}
	}
	for k, v := range out {
		if v == 0 {
			delete(out, k)
		}
	}
	return out
}

// WriteScriptCoverage writes the coverage report for the given runs.
func WriteScriptCoverage(out io.Writer, reps []ScriptReport, static map[string]int) {
	for _, mode := range []string{"plain", "oracle", "force"} {
		reached, total, entries, entryReached := 0, 0, 0, 0
		for _, r := range reps {
			if r.Mode != mode {
				continue
			}
			total++
			if r.EndReached() {
				reached++
			}
			if !r.Include {
				entries++
				if r.EndReached() {
					entryReached++
				}
			}
		}
		if total > 0 {
			fmt.Fprintf(out, "mode=%-6s scripts reaching an end condition: %d/%d (entry scripts %d/%d)\n", mode, reached, total, entryReached, entries)
		}
	}
	fmt.Fprintln(out)
	missing := map[string]int{}
	used := map[string]int{}
	for _, r := range reps {
		state := "no end"
		switch {
		case r.Result == gscript.ResultWon:
			state = "WON"
		case r.Result == gscript.ResultLost:
			state = "LOST"
		case r.Over:
			state = "OVER"
		}
		kind := "entry"
		if r.Include {
			kind = "include"
		}
		fmt.Fprintf(out, "%-34s mode=%-6s %-7s mission=%d ticks=%d clock=%dms paid=%dg/%dxp calls=%d distinct=%d end=%s digest=%s\n",
			r.Script, r.Mode, kind, r.Mission, r.Ticks, r.Clock, r.Gold, r.XP, sum(r.Calls), len(r.Calls), state, r.Digest)
		if r.Err != "" || r.Panic != "" {
			fmt.Fprintf(out, "    ERROR %s %s\n", r.Err, r.Panic)
		}
		for _, name := range slices.Sorted(maps.Keys(r.Unimpl)) {
			fmt.Fprintf(out, "    STUB %s x%d\n", name, r.Unimpl[name])
			missing[name] += r.Unimpl[name]
		}
		for _, rec := range r.Records {
			fmt.Fprintf(out, "    end-condition %s\n", rec)
		}
		for k, v := range r.Calls {
			used[k] += v
		}
	}
	fmt.Fprintf(out, "\nbuilt-in calls by id across all scripts (%d distinct):\n", len(used))
	for _, name := range slices.Sorted(maps.Keys(used)) {
		id := 0
		if b, ok := fscript.Lookup(name); ok {
			id = b.ID
		}
		fmt.Fprintf(out, "  %3d %-40s %d\n", id, name, used[name])
	}
	fmt.Fprintf(out, "\nSTUB built-ins hit (unimplemented or host lacks support): %d\n", len(missing))
	for _, name := range slices.Sorted(maps.Keys(missing)) {
		fmt.Fprintf(out, "  %-40s %d\n", name, missing[name])
	}
	if static != nil {
		fmt.Fprintf(out, "\nunregistered built-ins with call sites in shipped scripts: %d\n", len(static))
		for _, name := range slices.Sorted(maps.Keys(static)) {
			fmt.Fprintf(out, "  %-40s %d sites\n", name, static[name])
		}
	}
	un := UnregisteredBuiltins()
	fmt.Fprintf(out, "\nbuilt-ins of the 407-entry table without any handler: %d\n  %s\n", len(un), strings.Join(un, " "))
}

func sum(m map[string]int) (n int) {
	for _, v := range m {
		n += v
	}
	return n
}

// oracleStep teleports the main character to spot n (cyclic) and kills the
// first live hostile unit.
func (m *missionScript) oracleStep(spots [][2]float32, n int) {
	hero, ok := m.ents.Units.Get(int32(m.State().Main[1]))
	if !ok {
		return
	}
	if len(spots) > 0 {
		sp := spots[n%len(spots)]
		m.SetUnitPos(int(hero.Recno), float64(sp[0]), float64(sp[1]), float64(hero.Z))
	}
	for rec := int32(1); rec <= int32(m.ents.Units.Slots()); rec++ {
		if u, ok := m.ents.Units.Get(rec); ok && u != hero && u.HP > 0 && m.Hostile(int(hero.NationID), int(u.NationID)) {
			u.HP = 0
			u.SyncToRaw()
			return
		}
	}
}

// WriteScriptPlaythroughReport runs every scenario script of the install at
// dataDir (plain, oracle and forced-win modes) and writes the coverage report
// to out. It returns an error when any run hit a VM error or panic.
func WriteScriptPlaythroughReport(dataDir string, minutes int, seed uint32, out io.Writer) error {
	fsys, err := vfs.OpenDir(dataDir)
	if err != nil {
		return err
	}
	scripts := ListScenarioScripts(fsys)
	var reps []ScriptReport
	failed := 0
	for _, o := range []PlaythroughOptions{{}, {Oracle: true}, {ForceWin: true}} {
		o.Minutes, o.Seed = minutes, seed
		for _, sp := range scripts {
			r := RunScriptPlaythrough(fsys, sp, o)
			if r.Err != "" || r.Panic != "" {
				failed++
			}
			reps = append(reps, r)
		}
	}
	WriteScriptCoverage(out, reps, UnregisteredInScripts(fsys, scripts))
	if failed > 0 {
		return fmt.Errorf("engine: %d script playthrough runs failed", failed)
	}
	return nil
}
