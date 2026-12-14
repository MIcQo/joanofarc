package platform

import "math"

// Mixer layout (i7 section 1): 12 SFX slots (0x4CF690, i = 1..12), one music
// source and three environment sources. Device source indexes are
// 0..SFXSlots-1 for SFX, MusicSource, then EnvSource0..EnvSource0+EnvChannels-1.
const (
	SFXSlots    = 12
	MusicSource = SFXSlots
	EnvSource0  = SFXSlots + 1
	EnvChannels = 3
	NumSources  = EnvSource0 + EnvChannels
)

// PCMClip is interleaved signed 16-bit mono or stereo audio.
type PCMClip struct {
	Samples  []int16
	Channels int
	Rate     uint32
}

// ClipID names an uploaded clip (an AL buffer in the OpenAL device).
type ClipID int

// SourceParams are the per-play source settings (i7 section 1: ref distance =
// MIN_DIST, max distance = MAX_DIST, rolloff = ROLLOFF, looping = LOOP_FLAG,
// SOURCE_RELATIVE 0 for SFX, 1 for music).
type SourceParams struct {
	Pos      [3]float32
	Gain     float32
	RefDist  float32
	MaxDist  float32
	Rolloff  float32
	Loop     bool
	Relative bool
}

// Device is the low-level audio device (OpenAL on darwin with cgo, a null
// device elsewhere, FakeDevice in tests). Source indexes are fixed
// (see NumSources); a source is Busy from Start until its clip ends or Stop.
type Device interface {
	Close() error
	// SetDistanceModel selects AL_LINEAR_DISTANCE_CLAMPED (true) or AL_NONE.
	SetDistanceModel(linearClamped bool)
	SetListener(pos, at, up [3]float32)
	Upload(c PCMClip) (ClipID, error)
	Start(src int, clip ClipID, p SourceParams)
	Stop(src int)
	Busy(src int) bool
	SetGain(src int, gain float32)
	// SetPosition moves a playing source (0x59FB40 on a slot: projectile
	// sounds follow their projectile).
	SetPosition(src int, pos [3]float32)

	// StartStream prepares src for a queued-buffer PCM stream (movie audio,
	// the decoded-on-the-fly counterpart of Start): the source is stopped and
	// cleared, p applied, and playback begins when samples are queued.
	StartStream(src int, channels int, rate uint32, p SourceParams)
	// QueueStream appends interleaved signed 16-bit samples to the stream on
	// src and (re)starts playback if the source ran dry (underrun).
	QueueStream(src int, samples []int16) error
	// StreamQueued is the number of queued chunks the source has not finished
	// playing yet (processed ones are released first).
	StreamQueued(src int) int
}

// SFXParams describe one effect play.
type SFXParams struct {
	// SoundID is the SOUND row id stored in the slot (+4).
	SoundID int
	// Pos is the world position; ignored when AtListener.
	Pos        [3]float32
	AtListener bool    // 2D: play at the listener position (0x4CF0F0, 0x4CEEF0)
	Gain       float32 // SOUND.GAIN (multiplied by the sfx volume)
	RefDist    float32 // MIN_DIST
	MaxDist    float32 // MAX_DIST
	Rolloff    float32 // ROLLOFF
	Loop       bool    // LOOP_FLAG
	// Steal makes a full pool stop the slot farthest from the listener and
	// reuse it (positional path 0x4C0680 only); other paths fail when full.
	Steal bool
}

// SlotState is a read-only view of one SFX slot.
type SlotState struct {
	Active  bool
	SoundID int
	Pos     [3]float32
	Clip    ClipID
	Gain    float32
}

// Mixer owns the 12 SFX slots, the music source, the env sources, the
// listener, the option volumes and the focus mute. It is not safe for
// concurrent use; the game loop owns it.
type Mixer struct {
	dev   Device
	slots [SFXSlots]SlotState

	listener [3]float32
	at, up   [3]float32

	music, env, sfx int  // option volumes 0..100 (CONFIG +0x3A, +0x3C, +0x41)
	muted           bool // focus loss: Deactivate 0x603EB0 zeroes the volumes

	musicActive bool
	streaming   bool // the music source carries a queued PCM stream (movie audio)
	musicFade   float32
	envActive   [EnvChannels]bool
	envFade     [EnvChannels]float32

	linear bool         // the distance model passed to NewMixer
	trace  *AudioTracer // nil: no -audio-trace (audio_trace.go)
}

// NewMixer wraps dev. linearDistance is CONFIG+0x43 ("3D Sound"): true selects
// AL_LINEAR_DISTANCE_CLAMPED, false AL_NONE (0x454000(DAT_00A57FFB != 0 ? 2 : 0)).
// Defaults match CONFIG.DAT: music 77, env 39, sfx 100.
func NewMixer(dev Device, linearDistance bool) *Mixer {
	m := &Mixer{dev: dev, music: 77, env: 39, sfx: 100, musicFade: 1, linear: linearDistance,
		at: [3]float32{1, 0, 0}, up: [3]float32{0, 0, 1}}
	for i := range m.envFade {
		m.envFade[i] = 1
	}
	dev.SetDistanceModel(linearDistance)
	return m
}

// Device returns the underlying device (tests).
func (m *Mixer) Device() Device { return m.dev }

// Close stops everything and closes the device.
func (m *Mixer) Close() error {
	for i := 0; i < NumSources; i++ {
		m.dev.Stop(i)
	}
	return m.dev.Close()
}

// Upload registers a clip with the device.
func (m *Mixer) Upload(c PCMClip) (ClipID, error) { return m.dev.Upload(c) }

// SetListener applies the camera listener (0x5A0110: position and the
// at/up orientation vectors).
func (m *Mixer) SetListener(pos, at, up [3]float32) {
	m.listener, m.at, m.up = pos, at, up
	m.dev.SetListener(pos, at, up)
}

// ListenerPos is the current listener position.
func (m *Mixer) ListenerPos() [3]float32 { return m.listener }

// ListenerFromCamera is 0x5A0110 for the 10-dword camera block: yaw/pitch in
// radians, pos the camera target (+4) and dist the camera distance (+0x1C):
// at = (cos p cos y, cos p sin y, -sin p), up = (sin p cos y, sin p sin y,
// cos p), position = target - dist*at.
func ListenerFromCamera(target [3]float32, dist, yaw, pitch float32) (pos, at, up [3]float32) {
	cy, sy := float32(math.Cos(float64(yaw))), float32(math.Sin(float64(yaw)))
	cp, sp := float32(math.Cos(float64(pitch))), float32(math.Sin(float64(pitch)))
	at = [3]float32{cp * cy, cp * sy, -sp}
	up = [3]float32{sp * cy, sp * sy, cp}
	for i := range pos {
		pos[i] = target[i] - dist*at[i]
	}
	return
}

// Volumes returns the music, env and sfx option volumes.
func (m *Mixer) Volumes() (music, env, sfx int) { return m.music, m.env, m.sfx }

// SetVolumes applies the option volumes (0..100). Active SFX slots are
// re-volumed to exactly v*0.01 without their row GAIN, as 0x45F6B0 does [C].
func (m *Mixer) SetVolumes(music, env, sfx int) {
	m.music, m.env = clampVol(music), clampVol(env)
	m.sfx = clampVol(sfx)
	for i := range m.slots {
		if m.slots[i].Active {
			m.slots[i].Gain = float32(m.sfx) * 0.01 // unmuted gain is what a focus regain restores
			m.dev.SetGain(i, m.vol(m.sfx)*0.01)
		}
	}
	m.pushStreams()
}

// SetMuted is the focus change: Deactivate (0x603EB0) sets music, env and the
// sound system's mute flag; Activate (0x603F20) restores the saved volumes.
// The SFX mute is [H] (i57 r11): 0x5A1D80 sets a sound-system flag that zeroes source
// gains (0x59F700), which the decompile does not show being cleared per play.
func (m *Mixer) SetMuted(muted bool) {
	if m.muted == muted {
		return
	}
	m.muted = muted
	for i := range m.slots {
		if m.slots[i].Active {
			g := m.slots[i].Gain
			if muted {
				g = 0
			}
			m.dev.SetGain(i, g)
		}
	}
	m.pushStreams()
}

func clampVol(v int) int { return max(0, min(100, v)) }

// vol is an option volume with the focus mute applied.
func (m *Mixer) vol(v int) float32 {
	if m.muted {
		return 0
	}
	return float32(v)
}

// SFXGain is the AL gain of a play: volume(0..100) * GAIN * 0.01 (0x4C0680).
func (m *Mixer) SFXGain(rowGain float32) float32 { return float32(m.sfx) * rowGain * 0.01 }

// FreeSlot is 0x45F450: the first slot (1-based) whose source has no queued
// buffer, or 0 when all 12 are busy.
func (m *Mixer) FreeSlot() int {
	for i := range m.slots {
		if !m.slots[i].Active {
			return i + 1
		}
	}
	return 0
}

// FarthestSlot is 0x493340: the active slot whose position is farthest from
// the listener; ties go to the later slot (compare <=). 0 if none is active.
func (m *Mixer) FarthestSlot() int {
	best, bestD := 0, float64(-1)
	for i := range m.slots {
		if !m.slots[i].Active {
			continue
		}
		if d := dist3(m.slots[i].Pos, m.listener); d >= bestD {
			best, bestD = i+1, d
		}
	}
	return best
}

func dist3(a, b [3]float32) float64 {
	dx, dy, dz := float64(a[0]-b[0]), float64(a[1]-b[1]), float64(a[2]-b[2])
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// ActiveAt is the duplicate test 0x4D00E0: some active slot's source sits at
// exactly pos (the original also requires state != AL_STOPPED, which Update
// reaps).
func (m *Mixer) ActiveAt(pos [3]float32) bool {
	for i := range m.slots {
		if m.slots[i].Active && m.slots[i].Pos == pos {
			return true
		}
	}
	return false
}

// PlaySFX starts an effect and returns its 1-based slot, or 0 when the pool is
// full (and Steal is false) or the sound cannot start.
func (m *Mixer) PlaySFX(clip ClipID, p SFXParams) int {
	slot := m.FreeSlot()
	if slot == 0 && p.Steal {
		if slot = m.FarthestSlot(); slot != 0 {
			m.stopSlot(slot - 1) // 0x4CEA40: stop, unqueue, owner 0, id -1
		}
	}
	if slot == 0 {
		return 0
	}
	pos := p.Pos
	if p.AtListener {
		pos = m.listener
	}
	i := slot - 1
	gain := m.SFXGain(p.Gain) // slot keeps the unmuted gain so a focus regain restores it
	devGain := gain
	if m.muted {
		devGain = 0
	}
	m.slots[i] = SlotState{Active: true, SoundID: p.SoundID, Pos: pos, Clip: clip, Gain: gain}
	sp := SourceParams{Pos: pos, Gain: devGain, RefDist: p.RefDist, MaxDist: p.MaxDist, Rolloff: p.Rolloff, Loop: p.Loop}
	m.dev.Start(i, clip, sp)
	m.trace.start(m, "sfx", i, p.SoundID, clip, gain, sp)
	return slot
}

func (m *Mixer) stopSlot(i int) {
	m.trace.stop(i, m.slots[i].SoundID)
	m.dev.Stop(i)
	m.slots[i] = SlotState{}
}

// StopSlot stops a 1-based slot (e.g. a dialog voice).
func (m *Mixer) StopSlot(slot int) {
	if slot >= 1 && slot <= SFXSlots {
		m.stopSlot(slot - 1)
	}
}

// MoveSlot repositions an active 1-based slot (0x4CF690 + 0x59FB40).
func (m *Mixer) MoveSlot(slot int, pos [3]float32) {
	if slot < 1 || slot > SFXSlots || !m.slots[slot-1].Active {
		return
	}
	m.slots[slot-1].Pos = pos
	m.dev.SetPosition(slot-1, pos)
}

// Slot returns the state of a 1-based slot.
func (m *Mixer) Slot(slot int) SlotState {
	if slot < 1 || slot > SFXSlots {
		return SlotState{}
	}
	return m.slots[slot-1]
}

// SlotPlaying reports whether the 1-based slot still has a running source.
func (m *Mixer) SlotPlaying(slot int) bool {
	return slot >= 1 && slot <= SFXSlots && m.slots[slot-1].Active && m.dev.Busy(slot-1)
}

// Update reaps finished sources so their slots become free again. [C: 0x470F80, 0x4E5FC0 l.122-123, 0x45F450, 0x59FD60, 0x493340] The
// original frees a slot by unqueueing the finished buffer (0x59F4B0) from a
// per-frame path that was not located; without a reaper non-positional plays
// would fail after 12 completed sounds.
func (m *Mixer) Update() {
	for i := range m.slots {
		if m.slots[i].Active && !m.dev.Busy(i) {
			m.stopSlot(i)
		}
	}
	if m.musicActive && !m.streaming && !m.dev.Busy(MusicSource) {
		m.musicActive = false
	}
	for c := range m.envActive {
		if m.envActive[c] && !m.dev.Busy(EnvSource0+c) {
			m.envActive[c] = false
		}
	}
}

// PlayMusic starts the music source (SOURCE_RELATIVE 1) at full fade.
func (m *Mixer) PlayMusic(clip ClipID, loop bool) {
	m.musicActive, m.musicFade = true, 1
	sp := SourceParams{Gain: m.vol(m.music) * 0.01, Relative: true, Loop: loop, RefDist: 1, MaxDist: 1, Rolloff: 0}
	m.dev.Start(MusicSource, clip, sp)
	m.trace.start(m, "music", MusicSource, -1, clip, sp.Gain, sp)
}

// PlayStream starts a queued-buffer PCM stream on the music source (movie
// audio shares the music helper family in the original, 0x684650 / ui-flow
// audit 1.2). Feed it with QueueStream; stop it with StopStream.
func (m *Mixer) PlayStream(channels int, rate uint32) {
	m.musicActive, m.musicFade, m.streaming = true, 1, true
	m.dev.StartStream(MusicSource, channels, rate, SourceParams{Gain: m.vol(m.music) * 0.01, Relative: true, RefDist: 1, MaxDist: 1})
}

// QueueStream appends interleaved s16 samples to the running stream.
func (m *Mixer) QueueStream(samples []int16) error {
	if !m.streaming || len(samples) == 0 {
		return nil
	}
	return m.dev.QueueStream(MusicSource, samples)
}

// StreamQueued is the number of stream chunks still waiting to play.
func (m *Mixer) StreamQueued() int { return m.dev.StreamQueued(MusicSource) }

// Streaming reports whether a PCM stream owns the music source.
func (m *Mixer) Streaming() bool { return m.streaming }

// StopStream stops the PCM stream and releases its queued chunks.
func (m *Mixer) StopStream() {
	if !m.streaming {
		return
	}
	m.streaming, m.musicActive = false, false
	m.dev.Stop(MusicSource)
}

// StopMusic stops the music source.
func (m *Mixer) StopMusic() {
	m.musicActive, m.streaming = false, false
	m.dev.Stop(MusicSource)
}

// MusicPlaying reports whether the music source is running.
func (m *Mixer) MusicPlaying() bool { return m.musicActive && m.dev.Busy(MusicSource) }

// SetMusicFade scales the music gain (0..1) on top of the option volume:
// gain = vol*0.01*fade (0x59B1C0).
func (m *Mixer) SetMusicFade(f float32) {
	m.musicFade = f
	m.pushStreams()
}

// PlayEnv starts environment channel c (0..2).
func (m *Mixer) PlayEnv(c int, clip ClipID, loop bool) {
	if c < 0 || c >= EnvChannels {
		return
	}
	m.envActive[c], m.envFade[c] = true, 1
	sp := SourceParams{Gain: m.vol(m.env) * 0.01, Relative: true, Loop: loop, RefDist: 1, MaxDist: 1}
	m.dev.Start(EnvSource0+c, clip, sp)
	m.trace.start(m, "env", EnvSource0+c, -1, clip, sp.Gain, sp)
}

// StopEnv stops environment channel c.
func (m *Mixer) StopEnv(c int) {
	if c < 0 || c >= EnvChannels {
		return
	}
	m.envActive[c] = false
	m.dev.Stop(EnvSource0 + c)
}

// EnvPlaying reports whether channel c is running.
func (m *Mixer) EnvPlaying(c int) bool {
	return c >= 0 && c < EnvChannels && m.envActive[c] && m.dev.Busy(EnvSource0+c)
}

// SetEnvFade scales environment channel c (0..1) on top of the env volume.
func (m *Mixer) SetEnvFade(c int, f float32) {
	if c < 0 || c >= EnvChannels {
		return
	}
	m.envFade[c] = f
	m.pushStreams()
}

func (m *Mixer) pushStreams() {
	if m.musicActive {
		m.dev.SetGain(MusicSource, m.vol(m.music)*0.01*m.musicFade)
	}
	for c := range m.envActive {
		if m.envActive[c] {
			m.dev.SetGain(EnvSource0+c, m.vol(m.env)*0.01*m.envFade[c])
		}
	}
}
