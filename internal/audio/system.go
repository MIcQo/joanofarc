// Package audio is the original sound system on top of platform.Mixer
// (milestone M10, docs/ghidra/i7-audio.md): SOUND-row playback with the
// WF_RANDMAX variant rule, the 0x800 delayed event queue (0x4C0680), footsteps,
// stage sound triggers, dialog voices and the music/ambience directors.
//
// Confidence tags follow i7: [C] code read, [S] strong, [H] inferred, [PORT] port-side deviation. Every [H]
// decision is marked in a comment so it can be replaced when settled.
package audio

import (
	"log/slog"
	"math"
	"strings"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// PCMSource decodes a bank entry by key (resources.SoundBank satisfies it).
type PCMSource interface {
	Decode(key string) (*resources.PCM, error)
}

// Table is the SOUND table (resources.STDSet satisfies it).
type Table interface {
	SoundByID(id int) (resources.SoundRow, bool)
	SoundByCode(code string) (resources.SoundRow, bool)
	SoundVariant(id int, unitID int16) (resources.SoundRow, bool)
}

// Config wires a System.
type Config struct {
	Mixer *platform.Mixer
	Table Table
	Bank  PCMSource
	Log   *slog.Logger
}

// System plays SOUND rows. It is driven by the game loop (Advance each
// simulation step) and is not safe for concurrent use.
type System struct {
	// sfxOff is CONFIG +0x40 == 0: every SFX play call is refused (0x59EBD0,
	// 0x59E400, 0x59E460).
	sfxOff bool
	mix    *platform.Mixer
	tab    Table
	bank   PCMSource
	log    *slog.Logger

	clips  map[string]platform.ClipID
	failed map[string]bool

	now      int64 // game clock in ms (DAT_00A500BA)
	seq      int
	events   []*event
	mainChar int32 // DAT_00A5B9E8, -1 = none
	blocked  bool  // 0x4CF0F0 returns 0 in game mode 12 (loading)

	// footstep stamps: unit+0x1D6 (land) and unit+0x1D0 (water), game ms.
	landStamp  map[int16]int64
	waterStamp map[int16]int64

	// Footsteps counts the footstep events posted (diagnostics and tests).
	Footsteps int
}

// event is one entry of the original's event list (0x4EEF00) of kind 0x800.
type event struct {
	row    resources.SoundRow
	pos    [3]float32
	radius float32 // entry+0x1F: max audible radius, 0 = unlimited
	due    int64
	// persistent entries (stage triggers, t0 = t1 = 0) are never consumed:
	// they are retried every step and the duplicate-position test keeps a
	// running emitter from stacking [C structure of 0x450EA0 / H consumer].
	persistent bool
	seq        int
}

// New returns a System. Mixer, Table and Bank must be set.
func New(cfg Config) *System {
	log := cfg.Log
	if log == nil {
		log = slog.Default()
	}
	return &System{
		mix: cfg.Mixer, tab: cfg.Table, bank: cfg.Bank, log: log,
		clips: map[string]platform.ClipID{}, failed: map[string]bool{},
		mainChar: -1, landStamp: map[int16]int64{}, waterStamp: map[int16]int64{},
	}
}

// Mixer returns the mixer.
func (s *System) Mixer() *platform.Mixer { return s.mix }

// Now is the audio game clock in ms.
func (s *System) Now() int64 { return s.now }

// SetMainChar sets the controlled hero's unit id (MAIN_CHAR rows, footsteps).
func (s *System) SetMainChar(id int) { s.mainChar = int32(id) }

// SetLoading marks game mode 12, in which the 2D players fail (0x4CF0F0).
func (s *System) SetLoading(on bool) { s.blocked = on }

// SetOptions applies the CONFIG volumes: music +0x3A, env +0x3C, sfx +0x41.
func (s *System) SetOptions(music, env, sfx int) { s.mix.SetVolumes(music, env, sfx) }

// SetSFXEnabled applies the SFX master switch (CONFIG +0x40).
func (s *System) SetSFXEnabled(on bool) { s.sfxOff = !on }

// SetFocus is window activation: focus loss mutes (0x603EB0), focus gain
// restores the volumes (0x603F20).
func (s *System) SetFocus(focused bool) { s.mix.SetMuted(!focused) }

// SetCamera is the per-frame listener update from the camera block (0x5A0110).
func (s *System) SetCamera(target [3]float32, dist, yaw, pitch float32) {
	s.mix.SetListener(platform.ListenerFromCamera(target, dist, yaw, pitch))
}

// Advance runs dtMs of game time: due events are played (0x4C0680) and
// finished slots reaped.
func (s *System) Advance(dtMs int) {
	if dtMs > 0 {
		s.now += int64(dtMs)
	}
	s.mix.Update()
	if len(s.events) == 0 {
		return
	}
	// Process in due order; one-shot entries are consumed, persistent ones kept.
	keep := s.events[:0]
	var due []*event
	for _, e := range s.events {
		if e.due <= s.now {
			due = append(due, e)
			if e.persistent {
				keep = append(keep, e)
			}
		} else {
			keep = append(keep, e)
		}
	}
	s.events = keep
	sortEvents(due)
	for _, e := range due {
		s.playEntry(e)
	}
}

func sortEvents(ev []*event) {
	// insertion sort: lists are tiny and equal due times keep post order
	for i := 1; i < len(ev); i++ {
		for j := i; j > 0 && (ev[j].due < ev[j-1].due || (ev[j].due == ev[j-1].due && ev[j].seq < ev[j-1].seq)); j-- {
			ev[j], ev[j-1] = ev[j-1], ev[j]
		}
	}
}

// clipFor lazily decodes and uploads a row's WAVE_FILE (0x4D09C0: load at first
// use into one buffer per SOUND row).
func (s *System) clipFor(row resources.SoundRow) (platform.ClipID, bool) {
	key := row.WaveKey()
	if id, ok := s.clips[key]; ok {
		return id, true
	}
	if s.failed[key] || s.bank == nil {
		return 0, false
	}
	pcm, err := s.bank.Decode(key)
	if err == nil {
		var id platform.ClipID
		id, err = s.mix.Upload(platform.PCMClip{Samples: pcm.Samples, Channels: pcm.Channels, Rate: pcm.SampleRate})
		if err == nil {
			s.clips[key] = id
			return id, true
		}
	}
	s.failed[key] = true
	s.log.Warn("sound unavailable", "code", row.SoundCode, "file", row.WaveFile, "err", err)
	return 0, false
}

// Prewarm decodes and uploads the clips of rows (loading screen: the first
// footstep or hit then does not read the sound bank). Missing files are
// remembered as failed like on first play.
func (s *System) Prewarm(rows []resources.SoundRow) {
	for _, r := range rows {
		if r.WaveFile != "" {
			s.clipFor(r)
		}
	}
}

// VoiceCached reports whether voice id already has an uploaded clip.
func (s *System) VoiceCached(id int) bool { _, ok := s.clips[voiceKey(id)]; return ok }

// CacheVoice uploads voice id's PCM ahead of its first play.
func (s *System) CacheVoice(id int, pcm *resources.PCM) {
	key := voiceKey(id)
	if _, ok := s.clips[key]; ok || pcm == nil {
		return
	}
	if clip, err := s.mix.Upload(platform.PCMClip{Samples: pcm.Samples, Channels: pcm.Channels, Rate: pcm.SampleRate}); err == nil {
		s.clips[key] = clip
	}
}

// ClearVoices evicts cached voice-bank clips (0x639030 on scenario unload) so a
// new mission's 0x4001+ ids never reuse the previous mission's clips.
func (s *System) ClearVoices() {
	for k := range s.clips {
		if strings.HasPrefix(k, "\x00voice") {
			delete(s.clips, k)
		}
	}
}

func rowParams(row resources.SoundRow, id int) platform.SFXParams {
	return platform.SFXParams{
		SoundID: id, Gain: row.Gain, RefDist: row.MinDist, MaxDist: row.MaxDist,
		Rolloff: row.Rolloff, Loop: row.LoopFlag != 0,
	}
}

// playEntry is the queued positional path 0x4C0680: duplicate-position skip,
// max-radius cull, steal-farthest, then the row's source setup.
func (s *System) playEntry(e *event) {
	// 0x4D00E0 only for entries whose expiry word (+0x2A) is 0, i.e. persistent
	// stage triggers; action sounds (expiry now+delay) skip the test (i7, i17).
	if s.sfxOff {
		return
	}
	if e.persistent && s.mix.ActiveAt(e.pos) {
		return
	}
	if e.radius != 0 && dist3(s.mix.ListenerPos(), e.pos) > float64(e.radius) {
		return
	}
	clip, ok := s.clipFor(e.row)
	if !ok {
		return
	}
	p := rowParams(e.row, e.row.ID)
	p.Pos, p.Steal = e.pos, true
	s.mix.PlaySFX(clip, p)
}

func dist3(a, b [3]float32) float64 {
	dx, dy, dz := float64(a[0]-b[0]), float64(a[1]-b[1]), float64(a[2]-b[2])
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func (s *System) post(row resources.SoundRow, pos [3]float32, radius float32, due int64, persistent bool) {
	s.seq++
	s.events = append(s.events, &event{row: row, pos: pos, radius: radius, due: due, persistent: persistent, seq: s.seq})
}

// PlayCode plays a SOUND_CODE as a 2D one-shot at the listener (0x4CEEF0 /
// 0x4CF0F0: scripts, UI). No variant offset, no stealing: it fails (false)
// when all 12 slots are busy.
func (s *System) PlayCode(code string) bool {
	row, ok := s.tab.SoundByCode(code)
	if !ok {
		return false
	}
	return s.PlayRow2D(row)
}

// PlayRow2D plays a row at the listener position (SOURCE_RELATIVE 0).
func (s *System) PlayRow2D(row resources.SoundRow) bool {
	if s.blocked || s.sfxOff {
		return false
	}
	clip, ok := s.clipFor(row)
	if !ok {
		return false
	}
	p := rowParams(row, row.ID)
	p.AtListener = true
	return s.mix.PlaySFX(clip, p) != 0
}

// PlayCodeAt is 0x494810 / 0x4950A0: a one-shot at a world position, no stealing.
// Both functions refuse playback during game mode 12 (loading) or with SFX off.
func (s *System) PlayCodeAt(code string, pos [3]float32) bool {
	if s.blocked || s.sfxOff {
		return false
	}
	row, ok := s.tab.SoundByCode(code)
	if !ok {
		return false
	}
	clip, ok := s.clipFor(row)
	if !ok {
		return false
	}
	p := rowParams(row, row.ID)
	p.Pos = pos
	return s.mix.PlaySFX(clip, p) != 0
}

// StartProjectileSound is 0x494810: a positional play of code at pos for a
// flying projectile (throw record +0x10 keeps the returned handle). It fails
// in game mode 12, with SFX off, for an unknown code or when no slot is free
// (0x45F450, no stealing). The row's LOOP_FLAG is honoured (ARROW loops), so
// the caller must stop the voice when the projectile is removed.
func (s *System) StartProjectileSound(code string, pos [3]float32) (Voice, bool) {
	if s.blocked || s.sfxOff {
		return Voice{}, false
	}
	row, ok := s.tab.SoundByCode(code)
	if !ok {
		return Voice{}, false
	}
	clip, ok := s.clipFor(row)
	if !ok {
		return Voice{}, false
	}
	p := rowParams(row, row.ID)
	p.Pos = pos
	slot := s.mix.PlaySFX(clip, p)
	return Voice{Slot: slot, ID: row.ID}, slot != 0
}

// MoveProjectileSound is the per-frame 0x4CF690 + 0x59FB40 of 0x4FCC00: the
// slot follows its projectile.
func (s *System) MoveProjectileSound(v Voice, pos [3]float32) {
	if s.ownsSlot(v) {
		s.mix.MoveSlot(v.Slot, pos)
	}
}

// StopProjectileSound is 0x4CEA40 on the record's slot when the throw record
// is destroyed (0x4551F0: hit, rest or TL expiry). [C: 0x4551F0 l.28-32,
// 0x4CEA40] The original stops the slot unconditionally (`if +0x10 != 0`),
// with no check of what the slot now holds: a slot reaped (0x470F80) and
// reused by another sound is stopped too.
func (s *System) StopProjectileSound(v Voice) {
	if v.Slot != 0 {
		s.mix.StopSlot(v.Slot)
	}
}

func (s *System) ownsSlot(v Voice) bool {
	if v.Slot == 0 {
		return false
	}
	st := s.mix.Slot(v.Slot)
	return st.Active && st.SoundID == v.ID
}

// FootstepEnv is the terrain state at a unit for footstep names.
type FootstepEnv struct {
	Water   bool   // unit z below the water height at the unit (0x469D10)
	Raining bool   // 0x41BF10(1)
	Terrain string // terrain texture name at the point
}

// Suffix is the footstep row suffix: WATER, else WET when raining, else GRASS /
// SNOW when the terrain texture name contains it, else GROUND (i7 section 4).
func (f FootstepEnv) Suffix() string {
	switch {
	case f.Water:
		return "WATER"
	case f.Raining:
		return "WET"
	}
	t := strings.ToLower(f.Terrain)
	switch {
	case strings.Contains(t, "grass"):
		return "GRASS"
	case strings.Contains(t, "snow"):
		return "SNOW"
	}
	return "GROUND"
}

// ActionSound is one SOUND column of an action row started by a unit
// (0x50DB80 called from 0x501190 / 0x5124B0): Code is the column text, DelayMs
// the matching SOUND_TIME column (-1 = footstep mode).
type ActionSound struct {
	Unit    int16
	Pos     [3]float32
	Code    string
	DelayMs int
	Env     FootstepEnv
	// Gated marks a SOUND/SOUND2 column of a ranged action (0x33/0x38) whose
	// caller evaluated the i17 Q1.20 gate: Pass false suppresses the column.
	Gated, Pass bool
}

// RangedBodyGate is the SOUND-column gate of actions 0x33/0x38 on the shooter's
// own type (0x525080 reads the Special column into +0x118): CANNON, FAUCONNEAU,
// CROSSBOW, BOMBARD, TREBUCHET and AUTOBOW pass; otherwise the equipped bow's
// item class (0x0B) decides (i17 Q1.20).
func RangedBodyGate(special string) bool {
	switch strings.ToUpper(strings.TrimSpace(special)) {
	case "CANNON", "FAUCONNEAU", "CROSSBOW", "BOMBARD", "TREBUCHET", "AUTOBOW":
		return true
	}
	return false
}

// RangedSoundGate is the full 0x50DB80 gate of a ranged action (0x33/0x38)
// [C i24 s6]. SOUND (second=false) passes for the six shooter Special names or
// when the equipped bow item type is "Normal Range Weapon" (item type 0x0B);
// SOUND2 passes for "Normal Crossbow Weapon" (0x0C). equippedType is the item
// type text of the equipped bow slot, "" without equipment.
func RangedSoundGate(special, equippedType string, second bool) bool {
	t := strings.TrimSpace(equippedType)
	if second {
		return strings.EqualFold(t, "Normal Crossbow Weapon")
	}
	return RangedBodyGate(special) || strings.EqualFold(t, "Normal Range Weapon")
}

// PostActionSound is 0x50DB80 for one sound column. A resolvable code is
// posted as a 0x800 event at now+DelayMs; an unresolvable one (the original's
// id -99) with DelayMs == -1 is a terrain footstep whose row code is
// Code + "_" + suffix. Rows flagged MAIN_CHAR only play for the controlled hero.
//
// Ranged-attack columns (0x33/0x38) are gated by the caller through Gated/Pass
// (RangedSoundGate).
func (s *System) PostActionSound(a ActionSound) {
	code := strings.TrimSpace(a.Code)
	if code == "" || (a.Gated && !a.Pass) {
		return
	}
	if row, ok := s.tab.SoundByCode(code); ok {
		if row.MainChar != 0 && int32(a.Unit) != s.mainChar {
			return
		}
		v, ok := s.tab.SoundVariant(row.ID, a.Unit) // base + int16(unit.id) % WF_RANDMAX
		if !ok {
			return
		}
		s.post(v, a.Pos, row.MaxDist, s.now+int64(max(a.DelayMs, 0)), false)
		return
	}
	if a.DelayMs != -1 || int32(a.Unit) != s.mainChar {
		return // footsteps: only the controlled hero (DAT_00A5B9E8)
	}
	row, ok := s.tab.SoundByCode(code + "_" + a.Env.Suffix()) // no variant offset
	if !ok {
		return
	}
	stamps := s.landStamp
	if a.Env.Water {
		stamps = s.waterStamp
	}
	// SOUNDTIME is the footstep cooldown: it must be < now - stamp, the stamp
	// being unit+0x1D6 (land) / +0x1D0 (water), 0 until first written [C].
	if int64(row.SoundTime) >= s.now-stamps[a.Unit] {
		return
	}
	stamps[a.Unit] = s.now
	s.Footsteps++
	// Footstep events post radius 0 (0x50DB80 id -99 path): never range-culled [C: i72 Q8a].
	s.post(row, a.Pos, 0, s.now, false)
}

// AddTrigger registers a stage CreateTrigger of type TRIGGER_PLAY_SOUND or
// TRIGGER_PLAY_AMB_SOUND (0x450EA0): a persistent 0x800/0x1000 event at pos
// with the given cull radius and sound code (looked up by name, 0x4D12F0).
// [C: 0x450EA0 l.118-147, 0x4EF090 l.275-280, 0x4C0680] The 0x1000 consumer was not located; both kinds are treated alike.
func (s *System) AddTrigger(code string, pos [3]float32, radius float32) bool {
	row, ok := s.tab.SoundByCode(strings.TrimSpace(code))
	if !ok {
		return false
	}
	s.post(row, pos, radius, 0, true)
	return true
}

// ClearTriggers drops all persistent stage triggers (stage change).
func (s *System) ClearTriggers() {
	keep := s.events[:0]
	for _, e := range s.events {
		if !e.persistent {
			keep = append(keep, e)
		}
	}
	s.events = keep
}

// Pending is the number of queued events (tests).
func (s *System) Pending() int { return len(s.events) }

// Voice identifies one playing dialog voice.
type Voice struct {
	Slot int
	ID   int
}

// PlayVoice plays a voice record 2D at the listener (0x4CF0F0, stereo, 10000 /
// 15000 / rolloff 1, gain 1). It fails (ok false) when all slots are busy.
func (s *System) PlayVoice(id int, pcm *resources.PCM, row resources.SoundRow) (Voice, bool) {
	key := voiceKey(id)
	clip, ok := s.clips[key]
	if s.blocked || (pcm == nil && !ok) { // a prewarmed voice needs no PCM
		return Voice{}, false
	}
	if !ok {
		var err error
		clip, err = s.mix.Upload(platform.PCMClip{Samples: pcm.Samples, Channels: pcm.Channels, Rate: pcm.SampleRate})
		if err != nil {
			s.log.Warn("voice unavailable", "id", id, "err", err)
			return Voice{}, false
		}
		s.clips[key] = clip
	}
	p := rowParams(row, id)
	p.AtListener = true
	slot := s.mix.PlaySFX(clip, p)
	return Voice{Slot: slot, ID: id}, slot != 0
}

func voiceKey(id int) string { return "\x00voice" + string(rune(id)) }

// VoicePlaying reports whether v is still running in its slot.
func (s *System) VoicePlaying(v Voice) bool {
	return v.Slot != 0 && s.mix.SlotPlaying(v.Slot) && s.mix.Slot(v.Slot).SoundID == v.ID
}

// StopVoice stops v if its slot still plays it (0x63B390 -> 0x4CECD0).
func (s *System) StopVoice(v Voice) {
	if s.VoicePlaying(v) {
		s.mix.StopSlot(v.Slot)
	}
}

// Close releases the mixer.
func (s *System) Close() error { return s.mix.Close() }
