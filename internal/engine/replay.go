package engine

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"hash/fnv"
	"io"
	"math"
	"os"
	"sort"
	"time"

	"joanofarc/internal/entities"
	"joanofarc/internal/format/replay"
	"joanofarc/internal/platform"
	"joanofarc/internal/rules"
)

// Golden replays (docs/09-testing-strategy.md §3.3): the recorder writes the
// header (format version, install fingerprint, rules, seeds, boot options)
// and, per engine frame, the frame's dt and the raw polled input. RunReplay
// boots the same way headless, feeds the frames back through the same loop
// steps as Run and takes a state hash every N frames.

// fingerprintFiles are the install files a run depends on; their SHA-256
// make up the replay's install fingerprint.
var fingerprintFiles = []string{
	"Resource/STD.SET",
	"Resource/INTERFAC.SET",
	"Resource/GAMEPLAY.RES",
	"Resource/CURSOR.RES",
	"unit/unit.res",
	"item/item.res",
	"Resource/animscr.res",
}

// Fingerprint hashes the fingerprint files of the mounted install (all
// missing without game data).
func (e *Engine) Fingerprint() []replay.FileHash {
	out := make([]replay.FileHash, 0, len(fingerprintFiles))
	for _, p := range fingerprintFiles {
		h := replay.FileHash{Path: p}
		var b []byte
		var err error
		if e.FS != nil && e.FS.Exists(p) {
			b, err = e.FS.ReadFile(p)
		}
		if e.FS == nil || b == nil || err != nil {
			h.Missing = true
		} else {
			s := sha256.Sum256(b)
			h.SHA256 = hex.EncodeToString(s[:])
		}
		out = append(out, h)
	}
	return out
}

// replayBoot is the replay header's view of the boot options.
func replayBoot(o BootOptions) replay.Boot {
	return replay.Boot{Mission: o.Mission, Play: o.Play, Stage: o.Stage, Pose: o.Pose, Actor: o.Actor, Scheme: o.Scheme,
		FixedTick: o.FixedTick, Headless: o.Headless, HUD: o.HUD, SkipMovies: o.SkipMovies, NoAI: o.NoAI,
		NoMissionScript: o.NoMissionScript, MissionScript: o.MissionScript, Width: o.Width, Height: o.Height}
}

// BootOptionsFromReplay returns the boot options of a replay header: always
// headless (the frames are fed through the HeadlessWindow input queue), with
// the recorded seeds and rules.
func BootOptionsFromReplay(h replay.Header) (BootOptions, error) {
	b := h.Boot
	o := BootOptions{Mission: b.Mission, Play: b.Play, Stage: b.Stage, Pose: b.Pose, Actor: b.Actor, Scheme: b.Scheme,
		FixedTick: b.FixedTick, Headless: true, HUD: b.HUD, SkipMovies: b.SkipMovies, NoAI: b.NoAI,
		NoMissionScript: b.NoMissionScript, MissionScript: b.MissionScript, Width: b.Width, Height: b.Height,
		SimSeed: h.SimSeed, CosmeticSeed: h.CosmeticSeed}
	if len(h.Rules) > 0 {
		var r rules.Rules
		if err := json.Unmarshal(h.Rules, &r); err != nil {
			return o, fmt.Errorf("engine: replay rules: %w", err)
		}
		o.Rules = &r
	}
	return o, nil
}

// replayRecorder streams the frames of a live run.
type replayRecorder struct {
	f   *os.File
	w   *replay.Writer
	raw platform.InputSnapshot // the frame's input as polled, before handleEvents
	err error
}

// startReplayRecord opens path and writes the header; frames follow from
// StepFrame.
func (e *Engine) startReplayRecord(path string, o BootOptions) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	rj, err := json.Marshal(e.Rules)
	if err != nil {
		f.Close()
		return err
	}
	w, err := replay.NewWriter(f, replay.Header{Version: replay.Version, Fingerprint: e.Fingerprint(), Rules: rj,
		SimSeed: e.seedSim, CosmeticSeed: e.seedCos, Boot: replayBoot(o)})
	if err != nil {
		f.Close()
		return err
	}
	e.rec = &replayRecorder{f: f, w: w}
	return nil
}

// recordFrame appends the finished frame (StepFrame's deferred call).
func (r *replayRecorder) recordFrame(dt time.Duration) {
	if r.err == nil {
		r.err = r.w.Frame(replay.Frame{DTNanos: int64(dt), In: encodeInput(r.raw)})
	}
	r.raw = platform.InputSnapshot{}
}

func (r *replayRecorder) close() error {
	if r == nil {
		return nil
	}
	if err := r.w.Flush(); r.err == nil {
		r.err = err
	}
	if err := r.f.Close(); r.err == nil {
		r.err = err
	}
	return r.err
}

func sortedKeys[K ~int](m map[K]bool) []int {
	var out []int
	for k, v := range m {
		if v {
			out = append(out, int(k))
		}
	}
	sort.Ints(out)
	return out
}

func encodeInput(s platform.InputSnapshot) replay.Input {
	in := replay.Input{Down: sortedKeys(s.KeysDown), Pressed: sortedKeys(s.KeysPressed),
		MouseDown: sortedKeys(s.MouseDown), MousePressed: sortedKeys(s.MousePressed),
		MouseX: s.MouseX, MouseY: s.MouseY, MouseDX: s.MouseDX, MouseDY: s.MouseDY,
		ScrollX: s.ScrollX, ScrollY: s.ScrollY, Focused: s.Focused, Close: s.CloseRequested}
	if s.Pad.Present {
		in.Pad = &replay.Pad{X: s.Pad.X, Y: s.Pad.Y, Hat: s.Pad.Hat, Buttons: append([]bool(nil), s.Pad.Buttons...)}
	}
	return in
}

func decodeInput(in replay.Input) platform.InputSnapshot {
	s := platform.InputSnapshot{MouseX: in.MouseX, MouseY: in.MouseY, MouseDX: in.MouseDX, MouseDY: in.MouseDY,
		ScrollX: in.ScrollX, ScrollY: in.ScrollY, Focused: in.Focused, CloseRequested: in.Close}
	keys := func(l []int) map[platform.Key]bool {
		m := make(map[platform.Key]bool, len(l))
		for _, k := range l {
			m[platform.Key(k)] = true
		}
		return m
	}
	btns := func(l []int) map[platform.MouseButton]bool {
		m := make(map[platform.MouseButton]bool, len(l))
		for _, k := range l {
			m[platform.MouseButton(k)] = true
		}
		return m
	}
	s.KeysDown, s.KeysPressed = keys(in.Down), keys(in.Pressed)
	s.MouseDown, s.MousePressed = btns(in.MouseDown), btns(in.MousePressed)
	if in.Pad != nil {
		s.Pad = platform.PadState{Present: true, X: in.Pad.X, Y: in.Pad.Y, Hat: in.Pad.Hat, Buttons: append([]bool(nil), in.Pad.Buttons...)}
	}
	return s
}

// RunReplay feeds the frames of f into e (booted with BootOptionsFromReplay)
// and returns a checkpoint every `every` frames (and after the last one).
// Each frame repeats Run's steps: the original loop drains events before the
// frame (pumpEvents), the fixed loop polls inside StepFrame. fields adds the
// per-component hashes. Frames past a quit are not run.
func RunReplay(e *Engine, f *replay.File, every int, fields bool) ([]replay.Checkpoint, error) {
	hw, ok := e.Window.(*platform.HeadlessWindow)
	if !ok {
		return nil, fmt.Errorf("engine: replay runs need a headless window")
	}
	if every < 1 {
		every = 1
	}
	var out []replay.Checkpoint
	for i, fr := range f.Frames {
		if e.QuitRequested {
			break
		}
		hw.EnqueueInput(decodeInput(fr.In))
		if e.OriginalLoop {
			e.pumpEvents()
		}
		e.StepFrame(time.Duration(fr.DTNanos))
		if n := i + 1; n%every == 0 || n == len(f.Frames) {
			out = append(out, e.Checkpoint(n, fields))
		}
	}
	return out, nil
}

// Checkpoint hashes the simulation state after tick frames (StateHash).
func (e *Engine) Checkpoint(tick int, fields bool) replay.Checkpoint {
	parts := e.stateParts()
	total := fnv.New64a()
	c := replay.Checkpoint{Tick: tick}
	if fields {
		c.Fields = make(map[string]string, len(parts))
	}
	for _, p := range parts {
		total.Write([]byte(p.name))
		total.Write(p.sum)
		if fields {
			c.Fields[p.name] = hex.EncodeToString(p.sum)
		}
	}
	c.Hash = hex.EncodeToString(total.Sum(nil))
	return c
}

type statePart struct {
	name string
	sum  []byte
}

// stateParts are the hashed state components in a fixed order: clocks and
// mode, both RNG streams, and with a play session the hero, the command
// points, every live unit record (typed fields and raw bytes), its combat
// state and every live item record.
func (e *Engine) stateParts() []statePart {
	var out []statePart
	add := func(name string, fn func(h hash.Hash)) {
		h := fnv.New64a()
		fn(h)
		out = append(out, statePart{name, h.Sum(nil)})
	}
	put := func(h hash.Hash, vs ...any) {
		for _, v := range vs {
			switch x := v.(type) {
			case float32:
				binary.Write(h, binary.LittleEndian, math.Float32bits(x))
			case int:
				binary.Write(h, binary.LittleEndian, int64(x))
			default:
				binary.Write(h, binary.LittleEndian, x)
			}
		}
	}
	add("clock", func(h hash.Hash) {
		put(h, e.Clock.Tick, e.Clock.RealTimeMS, e.Clock.GameTimeMS, e.Clock.TimeScale)
	})
	add("mode", func(h hash.Hash) { put(h, int(e.Modes.Current())) })
	add("rng.sim", func(h hash.Hash) { put(h, e.RNG.Sim.Seed()) })
	add("rng.cosmetic", func(h hash.Hash) { put(h, e.RNG.Cosmetic.Seed()) })
	ps := e.playSession()
	if ps == nil {
		return out
	}
	add("hero", func(h hash.Hash) {
		put(h, ps.recno, ps.pos[0], ps.pos[1], ps.pos[2], ps.heading, ps.Ticks)
	})
	add("command_points", func(h hash.Hash) { put(h, ps.cmd.Cur, ps.cmd.Max) })
	if ps.mp == nil || ps.mp.ents == nil {
		return out
	}
	ps.mp.ents.Units.ForEachLive(func(rec int32, u *entities.Unit) {
		add(fmt.Sprintf("unit[%d]", rec), func(h hash.Hash) {
			put(h, u.X, u.Y, u.Z, u.Heading, u.HP, u.BaseMaxHP, u.Energy, u.MaxEnergy, u.XP, u.ActionID, u.InvincibilityTimer)
			h.Write(u.Raw[:])
			if ps.cb != nil {
				if cu := ps.cb.units[int(rec)]; cu != nil {
					put(h, cu.hp, cu.ep, cu.action, cu.invinc, cu.str, cu.dex, cu.def)
				}
			}
		})
	})
	ps.mp.ents.Items.ForEachLive(func(rec int32, it *entities.Item) {
		add(fmt.Sprintf("item[%d]", rec), func(h hash.Hash) { h.Write(it.Raw[:]) })
	})
	return out
}

// playSession is the running -play session, nil outside a mission.
func (e *Engine) playSession() *playSession {
	if e.preview == nil {
		return nil
	}
	return e.preview.play
}

// ReadReplayFile reads a replay from path.
func ReadReplayFile(path string) (*replay.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return replay.Read(f)
}

// WriteCheckpoints writes a hash log to w.
func WriteCheckpoints(w io.Writer, cps []replay.Checkpoint) error { return replay.WriteLog(w, cps) }

// ReplayFingerprintDiff lists the fingerprint files of f that differ in e's
// install.
func ReplayFingerprintDiff(f *replay.File, e *Engine) []string {
	return replay.FingerprintDiff(f.Header.Fingerprint, e.Fingerprint())
}
