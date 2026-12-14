// Package replay is the codec of the golden-replay files and their state-hash
// logs (docs/09-testing-strategy.md §3.3, §7). A replay is a JSON-lines file:
// the first line is the Header (format version, install fingerprint, rules,
// Sim/Cosmetic seeds and the boot options), every further line is one engine
// frame (its dt and the raw input snapshot polled in it). A hash log is a
// JSON-lines file of Checkpoints: the frame index, the total state hash and,
// optionally, one hash per named state component, so a divergence can be
// reported down to the first differing field.
//
// The package is a leaf codec (stdlib only); the engine records and replays
// the frames, cmd/joa-tools compares and bisects the logs.
package replay

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

// Version is the replay format version written by this package.
const Version = 1

// FileHash is one entry of the install fingerprint: a file the run reads and
// the SHA-256 of its bytes (hex); Missing marks a file that was absent.
type FileHash struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256,omitempty"`
	Missing bool   `json:"missing,omitempty"`
}

// Boot are the engine boot options a replay was recorded with; a run boots
// the same way.
type Boot struct {
	Mission         int    `json:"mission,omitempty"`
	Play            bool   `json:"play,omitempty"`
	Stage           string `json:"stage,omitempty"`
	Pose            string `json:"pose,omitempty"`
	Actor           string `json:"actor,omitempty"`
	Scheme          string `json:"scheme,omitempty"`
	FixedTick       bool   `json:"fixed_tick,omitempty"`
	Headless        bool   `json:"headless,omitempty"`
	HUD             bool   `json:"hud,omitempty"`
	SkipMovies      bool   `json:"skip_movies,omitempty"`
	NoAI            bool   `json:"no_ai,omitempty"`
	NoMissionScript bool   `json:"no_mission_script,omitempty"`
	MissionScript   string `json:"mission_script,omitempty"`
	Width           int    `json:"width,omitempty"`
	Height          int    `json:"height,omitempty"`
}

// Header is the first line of a replay file.
type Header struct {
	Version      int             `json:"version"`
	Fingerprint  []FileHash      `json:"fingerprint"`
	Rules        json.RawMessage `json:"rules,omitempty"`
	SimSeed      uint32          `json:"sim_seed"`
	CosmeticSeed uint32          `json:"cosmetic_seed"`
	Boot         Boot            `json:"boot"`
}

// Pad is one joystick poll.
type Pad struct {
	X       float32 `json:"x,omitempty"`
	Y       float32 `json:"y,omitempty"`
	Hat     int     `json:"hat"`
	Buttons []bool  `json:"b,omitempty"`
}

// Input is one raw input snapshot. Keys and buttons are the platform enum
// values, sorted ascending.
type Input struct {
	Down         []int   `json:"kd,omitempty"`
	Pressed      []int   `json:"kp,omitempty"`
	MouseDown    []int   `json:"md,omitempty"`
	MousePressed []int   `json:"mp,omitempty"`
	MouseX       float64 `json:"mx,omitempty"`
	MouseY       float64 `json:"my,omitempty"`
	MouseDX      float64 `json:"dx,omitempty"`
	MouseDY      float64 `json:"dy,omitempty"`
	ScrollX      float64 `json:"sx,omitempty"`
	ScrollY      float64 `json:"sy,omitempty"`
	Focused      bool    `json:"f,omitempty"`
	Close        bool    `json:"c,omitempty"`
	Pad          *Pad    `json:"pad,omitempty"`
}

// Frame is one engine iteration: the frame duration in nanoseconds and the
// input polled in it.
type Frame struct {
	DTNanos int64 `json:"dt"`
	In      Input `json:"in"`
}

// File is a whole replay.
type File struct {
	Header Header
	Frames []Frame
}

// ErrVersion reports a replay written by an unknown format version.
var ErrVersion = errors.New("replay: unsupported format version")

// Writer streams a replay: the header first, then one frame per call.
type Writer struct {
	w   *bufio.Writer
	enc *json.Encoder
}

// NewWriter writes h and returns a Writer for the frames.
func NewWriter(w io.Writer, h Header) (*Writer, error) {
	if h.Version == 0 {
		h.Version = Version
	}
	bw := bufio.NewWriter(w)
	enc := json.NewEncoder(bw)
	if err := enc.Encode(h); err != nil {
		return nil, err
	}
	return &Writer{w: bw, enc: enc}, nil
}

// Frame appends one frame.
func (w *Writer) Frame(f Frame) error { return w.enc.Encode(f) }

// Flush writes buffered frames.
func (w *Writer) Flush() error { return w.w.Flush() }

// Write encodes a whole replay.
func Write(w io.Writer, f *File) error {
	rw, err := NewWriter(w, f.Header)
	if err != nil {
		return err
	}
	for _, fr := range f.Frames {
		if err := rw.Frame(fr); err != nil {
			return err
		}
	}
	return rw.Flush()
}

// Read decodes a replay.
func Read(r io.Reader) (*File, error) {
	dec := json.NewDecoder(bufio.NewReader(r))
	f := &File{}
	if err := dec.Decode(&f.Header); err != nil {
		return nil, fmt.Errorf("replay: header: %w", err)
	}
	if f.Header.Version != Version {
		return nil, fmt.Errorf("%w %d", ErrVersion, f.Header.Version)
	}
	for {
		var fr Frame
		if err := dec.Decode(&fr); err == io.EOF {
			return f, nil
		} else if err != nil {
			return nil, fmt.Errorf("replay: frame %d: %w", len(f.Frames), err)
		}
		f.Frames = append(f.Frames, fr)
	}
}

// FingerprintDiff lists the entries of want that got does not match.
func FingerprintDiff(want, got []FileHash) []string {
	m := make(map[string]FileHash, len(got))
	for _, g := range got {
		m[g.Path] = g
	}
	var out []string
	for _, w := range want {
		g, ok := m[w.Path]
		switch {
		case !ok:
			out = append(out, w.Path+": not hashed")
		case g.Missing != w.Missing || g.SHA256 != w.SHA256:
			out = append(out, fmt.Sprintf("%s: %s -> %s", w.Path, shaOrMissing(w), shaOrMissing(g)))
		}
	}
	return out
}

func shaOrMissing(h FileHash) string {
	if h.Missing {
		return "missing"
	}
	return h.SHA256
}

// Checkpoint is one state hash: Tick is the number of frames run.
type Checkpoint struct {
	Tick   int               `json:"tick"`
	Hash   string            `json:"hash"`
	Fields map[string]string `json:"fields,omitempty"`
}

// WriteLog encodes a hash log.
func WriteLog(w io.Writer, cps []Checkpoint) error {
	bw := bufio.NewWriter(w)
	enc := json.NewEncoder(bw)
	for _, c := range cps {
		if err := enc.Encode(c); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// ReadLog decodes a hash log.
func ReadLog(r io.Reader) ([]Checkpoint, error) {
	dec := json.NewDecoder(bufio.NewReader(r))
	var out []Checkpoint
	for {
		var c Checkpoint
		if err := dec.Decode(&c); err == io.EOF {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("replay: hash log line %d: %w", len(out)+1, err)
		}
		out = append(out, c)
	}
}

// Divergence describes the first checkpoint at which two logs differ.
type Divergence struct {
	Tick int
	A, B Checkpoint
	// Fields are the component names whose hashes differ, sorted; empty
	// when the logs carry no per-field hashes.
	Fields []string
	// Missing is set when one log has the tick and the other does not.
	Missing bool
	// LastEqual is the last common tick with equal hashes (-1 when none).
	LastEqual int
}

// Bisect finds the first tick present in both logs whose hashes differ. The
// simulation is deterministic, so once two runs diverge they stay diverged:
// the common ticks are binary-searched for the first unequal hash. A tick
// present in only one log ends the comparison there. It returns nil when the
// logs agree.
func Bisect(a, b []Checkpoint) *Divergence {
	ma := index(a)
	mb := index(b)
	var common []int
	for t := range ma {
		if _, ok := mb[t]; ok {
			common = append(common, t)
		}
	}
	sort.Ints(common)
	first := sort.Search(len(common), func(i int) bool {
		t := common[i]
		return ma[t].Hash != mb[t].Hash
	})
	last := -1
	if first > 0 {
		last = common[first-1]
	}
	if first < len(common) {
		t := common[first]
		d := &Divergence{Tick: t, A: ma[t], B: mb[t], LastEqual: last}
		d.Fields = diffFields(ma[t].Fields, mb[t].Fields)
		return d
	}
	// Same hashes on every common tick: a tick beyond the shorter log.
	for _, l := range [2][]Checkpoint{a, b} {
		for _, c := range l {
			if _, inA := ma[c.Tick]; !inA {
				return &Divergence{Tick: c.Tick, B: c, Missing: true, LastEqual: last}
			}
			if _, inB := mb[c.Tick]; !inB {
				return &Divergence{Tick: c.Tick, A: c, Missing: true, LastEqual: last}
			}
		}
	}
	return nil
}

func index(l []Checkpoint) map[int]Checkpoint {
	m := make(map[int]Checkpoint, len(l))
	for _, c := range l {
		m[c.Tick] = c
	}
	return m
}

func diffFields(a, b map[string]string) []string {
	var out []string
	for k, v := range a {
		if b[k] != v {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
