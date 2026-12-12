package platform

import (
	"fmt"
	"sync"
)

// FakeStart records one Device.Start call.
type FakeStart struct {
	Src    int
	Clip   ClipID
	Params SourceParams
}

// FakeStreamStart records one Device.StartStream call.
type FakeStreamStart struct {
	Src      int
	Channels int
	Rate     uint32
	Params   SourceParams
}

// FakeDevice is a deterministic in-memory Device for tests and headless runs
// that still want the mixer logic: it records every call and keeps a source
// busy until Finish or Stop. It produces no sound.
type FakeDevice struct {
	mu sync.Mutex

	Linear   bool
	ModelSet bool
	Listener struct{ Pos, At, Up [3]float32 }
	Clips    []PCMClip
	Starts   []FakeStart
	Stops    []int
	Gains    [NumSources]float32
	// Positions is the last SetPosition per source.
	Positions [NumSources][3]float32
	busy      [NumSources]bool
	Closed    bool
	// StreamStarts records StartStream calls; Streamed holds the queued chunks
	// per source (QueueStream appends, FinishStream plays them out).
	StreamStarts []FakeStreamStart
	Streamed     [NumSources][][]int16
	// UploadErr makes Upload fail (tests).
	UploadErr error
}

// NewFakeDevice returns an empty FakeDevice.
func NewFakeDevice() *FakeDevice { return &FakeDevice{} }

func (d *FakeDevice) Close() error { d.Closed = true; return nil }

func (d *FakeDevice) SetDistanceModel(linear bool) { d.Linear, d.ModelSet = linear, true }

func (d *FakeDevice) SetListener(pos, at, up [3]float32) {
	d.Listener.Pos, d.Listener.At, d.Listener.Up = pos, at, up
}

func (d *FakeDevice) Upload(c PCMClip) (ClipID, error) {
	if d.UploadErr != nil {
		return 0, d.UploadErr
	}
	d.Clips = append(d.Clips, c)
	return ClipID(len(d.Clips)), nil // ids start at 1
}

func (d *FakeDevice) Start(src int, clip ClipID, p SourceParams) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Starts = append(d.Starts, FakeStart{Src: src, Clip: clip, Params: p})
	d.busy[src] = true
	d.Gains[src] = p.Gain
}

func (d *FakeDevice) Stop(src int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Streamed[src] = nil
	if d.busy[src] {
		d.Stops = append(d.Stops, src)
	}
	d.busy[src] = false
}

func (d *FakeDevice) Busy(src int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.busy[src]
}

func (d *FakeDevice) SetGain(src int, g float32) { d.Gains[src] = g }

// SetPosition records the source position.
func (d *FakeDevice) SetPosition(src int, pos [3]float32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Positions[src] = pos
}

func (d *FakeDevice) StartStream(src int, channels int, rate uint32, p SourceParams) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.StreamStarts = append(d.StreamStarts, FakeStreamStart{Src: src, Channels: channels, Rate: rate, Params: p})
	d.Streamed[src] = nil
	d.busy[src] = false
	d.Gains[src] = p.Gain
}

func (d *FakeDevice) QueueStream(src int, samples []int16) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Streamed[src] = append(d.Streamed[src], append([]int16(nil), samples...))
	d.busy[src] = true
	return nil
}

func (d *FakeDevice) StreamQueued(src int) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.Streamed[src])
}

// StreamedSamples is the total number of samples queued on src so far in
// the current stream.
func (d *FakeDevice) StreamedSamples(src int) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, c := range d.Streamed[src] {
		n += len(c)
	}
	return n
}

// Finish marks a source as having played to its end.
func (d *FakeDevice) Finish(src int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.busy[src] = false
}

// StartsOf returns the recorded starts on one source, oldest first.
func (d *FakeDevice) StartsOf(src int) []FakeStart {
	var out []FakeStart
	for _, s := range d.Starts {
		if s.Src == src {
			out = append(out, s)
		}
	}
	return out
}

func (d *FakeDevice) String() string { return fmt.Sprintf("FakeDevice{%d starts}", len(d.Starts)) }

// NullDevice is the no-op Device used when no audio output is available
// (non-darwin builds, device open failure). Sources never stay busy.
type NullDevice struct{ next ClipID }

func (NullDevice) Close() error                      { return nil }
func (NullDevice) SetDistanceModel(bool)             {}
func (NullDevice) SetListener(_, _, _ [3]float32)    {}
func (n *NullDevice) Upload(PCMClip) (ClipID, error) { n.next++; return n.next, nil }
func (NullDevice) Start(int, ClipID, SourceParams)   {}
func (NullDevice) Stop(int)                          {}
func (NullDevice) Busy(int) bool                     { return false }
func (NullDevice) SetGain(int, float32)              {}
func (NullDevice) SetPosition(int, [3]float32)       {}

func (NullDevice) StartStream(int, int, uint32, SourceParams) {}
func (NullDevice) QueueStream(int, []int16) error             { return nil }
func (NullDevice) StreamQueued(int) int                       { return 0 }
