package savecompat

import (
	"math"
)

// Fresh-start synthesis helpers for sections 16, 17 and 19
// (docs/ghidra/i13-save-remaining.md). They are pure: the engine feeds them the
// facts it knows (script calls, .day parameters, stage files).

// ---------------------------------------------------------------- section 17

// Objective banner list (object 0xA4D618, writer 0x4843D0): capacities of the
// arrays inside the original record.
const (
	ObjectiveShortCap = 20 // +0x157 i16 x20, +0x1A7 i16 x20, +0x1F9 u32 x20
	ObjectiveRecnoCap = 40 // +0x299 i32 x40
	// ObjectiveShownMs is how long a banner stays up (0x704810: state 3 -> 2).
	ObjectiveShownMs = 12000
)

// Banner states of +0x14F.
const (
	BannerHidden  = 0
	BannerFadeIn  = 1
	BannerFadeOut = 2
	BannerShown   = 3
)

// Notification kinds of +0x1A7[i].
const (
	NoteWin    = 0
	NoteLose   = 1
	NoteNormal = 2
)

// ObjectiveList is section 17: the list of enabled end conditions and the
// banner state machine of the objective UI. Add and SetEnabled replay the
// array semantics of the original (0x471E20, 0x7072C0, 0x707400), including the
// stale tail slots that removing an entry leaves behind and that +0x1A7 is not
// shifted on removal [C: reproduces Mission2-AutoSave exactly].
type ObjectiveList struct {
	Visible uint8 // +0x14D banner visible
	Pinned  uint8 // +0x14E user pinned
	State   int32 // +0x14F
	Stamp   int32 // +0x153 game clock ms of the last state change
	Count   uint16
	TextLen [ObjectiveShortCap]int16  // +0x157 strlen(text)+1, 0 = none
	Kind    [ObjectiveShortCap]int16  // +0x1A7
	Time    [ObjectiveShortCap]uint32 // +0x1F9 clock ms of the notification
	Recno   [ObjectiveRecnoCap]int32  // +0x299 end-condition recno of entry i
}

// Add is add_end_condition (0x471E20): recno is appended at the end of the list.
func (o *ObjectiveList) Add(recno int) {
	n := int(o.Count)
	if n >= ObjectiveRecnoCap {
		return
	}
	o.Recno[n] = int32(recno)
	if n < ObjectiveShortCap {
		o.TextLen[n], o.Time[n] = 0, 0
	}
	o.Count++
}

func (o *ObjectiveList) find(recno int) int {
	for i := 0; i < int(o.Count) && i < ObjectiveRecnoCap; i++ {
		if o.Recno[i] == int32(recno) {
			return i
		}
	}
	return -1
}

// SetEnabled is set_end_condition_enabled: disabling removes the entry (0x7072C0:
// the slot is zeroed, then +0x299, +0x157 and +0x1F9 are shifted left; +0x1A7
// and the last slot keep their stale values), enabling an entry that is not in
// the list inserts it at the front (0x707400, everything including +0x1A7 shifts
// right, kind 2) and starts the banner (state 1 at clock ms). textLen is
// strlen(notification text)+1.
func (o *ObjectiveList) SetEnabled(recno int, on bool, textLen int, clockMs uint32) {
	o.SetEnabledText(recno, on, textLen, clockMs, true)
}

// SetEnabledText is SetEnabled with the 0x707400 text gate: writeText false
// is DAT_00A58FA7 == 6 with the step record +0x19A == 1 (dis 0x7074E4 / 0x707501), where
// the insert writes only the recno and the new front slot keeps the text
// length, time and kind it held before the call (after the right shift that
// is a copy of the entry now at index 1, or the stale slot 0 of an empty list).
func (o *ObjectiveList) SetEnabledText(recno int, on bool, textLen int, clockMs uint32, writeText bool) {
	i := o.find(recno)
	if !on {
		if i < 0 {
			return
		}
		n := int(o.Count)
		o.Recno[i] = 0
		if i < ObjectiveShortCap {
			o.TextLen[i], o.Time[i] = 0, 0
		}
		for k := i; k < n-1 && k+1 < ObjectiveRecnoCap; k++ {
			o.Recno[k] = o.Recno[k+1]
			if k+1 < ObjectiveShortCap {
				o.TextLen[k], o.Time[k] = o.TextLen[k+1], o.Time[k+1]
			}
		}
		o.Count--
		return
	}
	if i >= 0 || int(o.Count) >= ObjectiveShortCap {
		return
	}
	for k := int(o.Count); k > 0; k-- {
		o.Recno[k] = o.Recno[k-1]
		o.TextLen[k], o.Kind[k], o.Time[k] = o.TextLen[k-1], o.Kind[k-1], o.Time[k-1]
	}
	o.Recno[0] = int32(recno)
	if writeText {
		o.TextLen[0], o.Kind[0], o.Time[0] = int16(textLen), NoteNormal, clockMs
	}
	o.Count++
	// 0x707400 tail (dis 0x707570..0x70760F): a hidden banner fades in
	// (state 1, visible, stamp now, unpinned); a fading-out one returns to
	// state 1 keeping its alpha (stamp = ftol(now - (255 - age/3000*255) *
	// 2000/255), visible, unpinned); states 1 and 3 keep state, stamp and pin.
	o.Settle(clockMs)
	switch o.State {
	case BannerHidden:
		o.Visible, o.Pinned, o.State, o.Stamp = 1, 0, BannerFadeIn, int32(clockMs)
	case BannerFadeOut:
		// x87 extended precision on fild'ed int64 values (float64 here).
		age := float64(int64(clockMs) - int64(o.Stamp))
		o.Stamp = int32(float64(clockMs) - (255-age/3000*255)*2000/255)
		o.Visible, o.Pinned, o.State = 1, 0, BannerFadeIn
	}
}

// Notify is the finish notification of set_end_condition_finish (0x707960
// WIN, kind NoteWin; 0x707B20 LOSE, kind NoteLose) [C i63 Q3.4]: every entry
// of recno gets textLen, the kind and the time; the stamp becomes now; a
// hidden banner fades in (state 1, visible, unpinned); a fading-out banner
// returns to state 1 at full alpha (stamp = now - 2000: the fade-out age is 0
// because the stamp was just set) and unpins; states 1 and 3 keep their state
// with the stamp now. The banner is settled to now first.
func (o *ObjectiveList) Notify(recno int, kind int16, textLen int, now uint32) {
	o.Settle(now)
	for i := 0; i < int(o.Count) && i < ObjectiveShortCap; i++ {
		if o.Recno[i] == int32(recno) {
			o.TextLen[i], o.Kind[i], o.Time[i] = int16(textLen), kind, now
		}
	}
	o.Stamp = int32(now)
	switch o.State {
	case BannerHidden:
		o.State, o.Visible, o.Pinned = BannerFadeIn, 1, 0
	case BannerFadeOut:
		o.State, o.Visible, o.Pinned = BannerFadeIn, 1, 0
		o.Stamp = int32(now) - ObjectiveFadeInMs
	}
}

// Key is the banner key, action 0x2E in 0x42E1A0 (dis 0x42E679..0x42E751)
// [C i63 Q3.4], applied after settling to now: hidden -> visible, fade-in
// with the stamp now; shown -> fade-out with the stamp now; fade-in ->
// fade-out and fade-out -> fade-in keeping the alpha (stamps
// now - (255 - age/2000*255)/255*3000 and now - (255 - age/3000*255)*2000/255);
// the banner is always pinned (+0x14E = 1, not a toggle).
func (o *ObjectiveList) Key(now uint32) {
	o.Settle(now)
	age := float32(int64(now) - int64(o.Stamp))
	n := float32(now)
	switch o.State {
	case BannerHidden:
		o.Visible, o.Stamp, o.State = 1, int32(now), BannerFadeIn
	case BannerShown:
		o.Stamp, o.State = int32(now), BannerFadeOut
	case BannerFadeIn:
		o.Stamp, o.State = int32(n-(255-age/2000*255)/255*3000), BannerFadeOut
	case BannerFadeOut:
		o.Stamp, o.State, o.Visible = int32(n-(255-age/3000*255)*2000/255), BannerFadeIn, 1
	}
	o.Pinned = 1
}

// Banner fade lengths of 0x704810 [C: i52; dis 0x70493C-0x704A72, consts
// 0x9CFB6C 2000.0, 0x9CFB68 255.0, 0x9CFB64 3000.0]: the fade-in alpha
// trunc(min(255, t/2000*255)) reaches 255 at t = 2000 (state 1 -> 3, the
// stamp kept); the fade-out alpha trunc(255 - t/3000*255) truncates to 0 from
// t = 2989 ms (t > 2988.2), when the banner is hidden.
const (
	ObjectiveFadeInMs  = 2000
	ObjectiveFadeOutMs = 2989
)

// Settle advances the banner state machine to clock now (0x704810): fade-in
// (1) for 2000 ms; shown (3) while pinned or until now - stamp > 11999 (the
// stamp of the fade-in start), when it fades out (2) with stamp = the
// transition time; hidden (0, Visible 0) once the fade-out alpha truncates to
// 0. [PORT] the original stamps the frame that crossed 11999; the port uses
// stamp + 12000, so the result does not depend on the frame length.
func (o *ObjectiveList) Settle(now uint32) {
	if o.Visible == 0 {
		o.State = BannerHidden
		return
	}
	age := func() int64 { return int64(now) - int64(o.Stamp) }
	switch o.State {
	case BannerFadeIn, BannerHidden:
		if age() < ObjectiveFadeInMs {
			o.State = BannerFadeIn
			return
		}
		o.State = BannerShown
		fallthrough
	case BannerShown:
		if o.Pinned != 0 || age() < ObjectiveShownMs {
			return
		}
		o.State, o.Stamp = BannerFadeOut, o.Stamp+ObjectiveShownMs
		fallthrough
	case BannerFadeOut:
		if age() >= ObjectiveFadeOutMs {
			o.Visible, o.State = 0, BannerHidden
		}
	}
}

// Hud encodes the list as the nine section 17 records.
func (o *ObjectiveList) Hud() HudView {
	var v HudView
	rec := func(i int) []byte { v.Recs[i] = make([]byte, FixedSectionRecSizes[17][i]); return v.Recs[i] }
	rec(0)[0] = o.Visible
	rec(1)[0] = o.Pinned
	put32(rec(2), 0, uint32(o.State))
	put32(rec(3), 0, uint32(o.Stamp))
	b4, b5, b7, b8 := rec(4), rec(5), rec(7), rec(8)
	put16(rec(6), 0, o.Count)
	for i := 0; i < ObjectiveShortCap; i++ {
		put16(b4, 2*i, uint16(o.TextLen[i]))
		put16(b5, 2*i, uint16(o.Kind[i]))
		put32(b7, 4*i, o.Time[i])
	}
	for i := 0; i < ObjectiveRecnoCap; i++ {
		put32(b8, 4*i, uint32(o.Recno[i]))
	}
	return v
}

// ObjectiveListFromHud decodes the nine section 17 records.
func ObjectiveListFromHud(recs [][]byte) (ObjectiveList, bool) {
	var o ObjectiveList
	if len(recs) != len(FixedSectionRecSizes[17]) {
		return o, false
	}
	for i, sz := range FixedSectionRecSizes[17] {
		if len(recs[i]) != sz {
			return o, false
		}
	}
	o.Visible, o.Pinned = recs[0][0], recs[1][0]
	o.State, o.Stamp = int32(get32(recs[2], 0)), int32(get32(recs[3], 0))
	o.Count = uint16(le16at(recs[6], 0))
	for i := 0; i < ObjectiveShortCap; i++ {
		o.TextLen[i], o.Kind[i], o.Time[i] = le16at(recs[4], 2*i), le16at(recs[5], 2*i), get32(recs[7], 4*i)
	}
	for i := 0; i < ObjectiveRecnoCap; i++ {
		o.Recno[i] = int32(get32(recs[8], 4*i))
	}
	return o, true
}

// ---------------------------------------------------------------- section 16

// WeatherParams are the rain and snow parameters of the world .day file
// (parsed by 0x4A7450).
type WeatherParams struct {
	RainProbability float32 // percent
	RainPercentage  float32 // percent, saved /100
	SnowProbability float32
	SnowPercentage  float32
}

// WeatherRoll is the result of the weather roll at a mission start.
type WeatherRoll struct {
	RainStart, SnowStart float32 // minute of day, 0 = none scheduled
}

// RollWeather is the roll of 0x4A5020 / 0x4A5630 (docs/ghidra/i13 §1.2): per
// weather kind `rand(100) < probability` schedules a start minute
// `rand(ftol(calEnd-calStart)) + calStart`. rand is the original's
// random(n) (0x590540); both kinds always draw their first number. The seed of
// the original's process-wide RNG at a mission start is not saved anywhere, so
// the start minute is only reproducible in distribution [H, open question].
func RollWeather(p WeatherParams, rand func(n int) int, calStart, calEnd float32) WeatherRoll {
	var r WeatherRoll
	span := int(calEnd - calStart)
	if float32(rand(100)) < p.RainProbability && span > 0 {
		r.RainStart = float32(rand(span)) + calStart
	}
	if float32(rand(100)) < p.SnowProbability && span > 0 {
		r.SnowStart = float32(rand(span)) + calStart
	}
	return r
}

// LightWords are the eight dwords of section 16 (obj +0x58C..+0x5A8): rain
// probability, rain percentage / 100, rain start, rain remaining (0 after a
// roll, the loader clears it), then the same four for snow.
func LightWords(p WeatherParams, r WeatherRoll) [8]uint32 {
	f := math.Float32bits
	pct := func(v float32) float32 { return float32(float64(v) / 100) }
	return [8]uint32{f(p.RainProbability), f(pct(p.RainPercentage)), f(r.RainStart), 0,
		f(p.SnowProbability), f(pct(p.SnowPercentage)), f(r.SnowStart), 0}
}

// WeatherDefaultsRec is a weather blend record (0x194) once the light system
// has ticked: zeros plus the 24 default dwords at +0x12C (0x617EE0). Before the
// first light tick (a first-frame autosave) both records are all zero.
func WeatherDefaultsRec() []byte {
	b := make([]byte, 0x194)
	for i, v := range lightStageDefaults {
		put32(b, 0x12C+4*i, v)
	}
	return b
}

// Weather blend record offsets (light +0x32C; 0x4C02B0, 0x4A7F70).
const (
	weatherOffColour = 0x168 // f32 x3 scatter colour deltas per minute
	weatherOffScat   = 0x178 // f32 x5 Rayleigh, Mie, Inscattering, G, DistanceModifier deltas
	weatherOffLeft   = 0x18C // f32 remaining minutes
	weatherOffRate   = 0x190 // f32 weather rate
)

// WeatherBlend is the in-flight part of a weather blend record: the eight
// per-minute scatter deltas (colour, then the five scatter parameters), the
// remaining minutes and the rate.
type WeatherBlend struct {
	Delta [8]float32
	Left  float32
	Rate  float32
}

// PutWeatherBlend writes w into the 0x194 record b. 0x4C02B0 (dis 0x4C02D4)
// and the expiry of 0x4A7F70 (dis 0x4A854C) memset the record and then let
// 0x617EE0 (ECX = record +0x12C) write the 24 default dwords over
// +0x12C..+0x18B, which hold the delta slots; so the deltas replace those
// defaults only while a blend runs (Left > 0).
func PutWeatherBlend(b []byte, w WeatherBlend) {
	putF32(b, weatherOffLeft, w.Left)
	putF32(b, weatherOffRate, w.Rate)
	if w.Left <= 0 {
		return
	}
	for i, d := range w.Delta {
		off := weatherOffColour + 4*i
		if i >= 3 {
			off = weatherOffScat + 4*(i-3)
		}
		putF32(b, off, d)
	}
}

// WeatherBlendOf reads the in-flight part of a 0x194 record (zero for a
// shorter one); the deltas are read only while Left > 0 (else the slots hold
// the 0x617EE0 defaults).
func WeatherBlendOf(b []byte) WeatherBlend {
	var w WeatherBlend
	if len(b) < 0x194 {
		return w
	}
	f := func(off int) float32 { return math.Float32frombits(get32(b, off)) }
	for i := range w.Delta {
		off := weatherOffColour + 4*i
		if i >= 3 {
			off = weatherOffScat + 4*(i-3)
		}
		w.Delta[i] = f(off)
	}
	w.Left, w.Rate = f(weatherOffLeft), f(weatherOffRate)
	if w.Left <= 0 {
		w.Delta = [8]float32{}
	}
	return w
}

// ---------------------------------------------------------------- section 19

// Trigger type bits (section 19 +0x00).
const (
	TriggerGate      = 0x20
	TriggerSound     = 0x800
	TriggerPlayAnim  = 0x100
	TriggerAmbSound  = 0x1000
	triggerFireStage = 1
)

// NewSoundTrigger is a TRIGGER_PLAY_SOUND (0x800) / TRIGGER_PLAY_AMB_SOUND
// (0x1000) record of a stage .stg (0x450EA0 -> 0x4EEF00).
func NewSoundTrigger(typ uint32, soundID int16, x, y, z, radius float32) Trigger {
	tr := Trigger{Type: typ, Arg: 4, ID: soundID, I0A: 3, B12: 1}
	tr.SetFloat(0, x)
	tr.SetFloat(1, y)
	tr.SetFloat(2, z)
	tr.SetFloat(3, radius)
	return tr
}

// NewAnimTrigger is a TRIGGER_PLAY_ANIMATION (0x100) record: its id is the
// modify slot of the target item (section 11 slot = item rec[+2]); the fire
// time +0x26 is 1 for stage-defined ones.
func NewAnimTrigger(modifySlot int16, x, y, z, radius float32) Trigger {
	tr := Trigger{Type: TriggerPlayAnim, Arg: 2, ID: modifySlot, I0A: 1, B12: 1, I26: triggerFireStage}
	tr.SetFloat(0, x)
	tr.SetFloat(1, y)
	tr.SetFloat(2, z)
	tr.SetFloat(3, radius)
	return tr
}

// NewGateTrigger is the runtime GATE trigger of add_gate_trigger (0x65C530,
// item slot, delay): `(0x20, 2, itemSlot, 1, mainChar, 1, 0,0,0, 1.0, ...,
// clock+delay, clock+delay)`.
func NewGateTrigger(itemSlot, mainChar int16, fireClock int32) Trigger {
	tr := Trigger{Type: TriggerGate, Arg: 2, ID: itemSlot, I0A: 1, I0E: mainChar, B12: 1, I26: fireClock, I2A: fireClock}
	tr.SetFloat(3, 1)
	return tr
}
