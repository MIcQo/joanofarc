package savecompat

import (
	"bytes"
	"math"
	"testing"
)

// TestObjectiveListReplayM2: the _des script of S3L1 adds 13 end conditions and
// then disables 1-5 and 10-13: the list is Mission2-AutoSave's section 17
// (docs/ghidra/i13 §2): count 4, [6 7 8 9 0 13 x8 0 ...] with the stale tail.
func TestObjectiveListReplayM2(t *testing.T) {
	var o ObjectiveList
	for r := 1; r <= 13; r++ {
		o.Add(r)
	}
	for _, r := range []int{1, 2, 3, 4, 5} {
		o.SetEnabled(r, false, 0, 0)
	}
	for _, r := range []int{6, 7, 8, 9} { // already enabled: no-ops
		o.SetEnabled(r, true, 10, 5000)
	}
	for _, r := range []int{10, 11, 12, 13} {
		o.SetEnabled(r, false, 0, 0)
	}
	want := [ObjectiveRecnoCap]int32{6, 7, 8, 9, 0, 13, 13, 13, 13, 13, 13, 13, 13}
	if o.Recno != want || o.Count != 4 || o.Visible != 0 || o.State != 0 {
		t.Fatalf("recno %v count %d visible %d state %d", o.Recno, o.Count, o.Visible, o.State)
	}
	h := o.Hud()
	if len(h.Recs[8]) != 160 || !bytes.Equal(h.Recs[8][:8], []byte{6, 0, 0, 0, 7, 0, 0, 0}) {
		t.Fatalf("recno record % x", h.Recs[8][:16])
	}
	recs, err := HudRecs(h)
	if err != nil {
		t.Fatal(err)
	}
	back, ok := ObjectiveListFromHud(recs)
	if !ok || back != o {
		t.Fatalf("round trip: %v %+v", ok, back)
	}
}

// TestObjectiveListEnableInsertsFront: enabling an objective that is not listed
// inserts it at the front (kind 2, text length, clock) and starts the banner,
// which stays shown for 12 s and then fades out unless pinned.
func TestObjectiveListEnableInsertsFront(t *testing.T) {
	var o ObjectiveList
	for r := 1; r <= 3; r++ {
		o.Add(r)
	}
	o.SetEnabled(2, false, 0, 0)
	o.SetEnabled(2, true, 21, 1000)
	if o.Count != 3 || o.Recno[0] != 2 || o.Recno[1] != 1 || o.Recno[2] != 3 || o.TextLen[0] != 21 || o.Kind[0] != NoteNormal || o.Time[0] != 1000 {
		t.Fatalf("%+v", o)
	}
	if o.Visible != 1 || o.State != BannerFadeIn || o.Stamp != 1000 {
		t.Fatalf("banner %d/%d/%d", o.Visible, o.State, o.Stamp)
	}
	o.Settle(5000)
	if o.State != BannerShown {
		t.Errorf("state %d at 4 s", o.State)
	}
	// 0x704810: shown until 12000 ms after the fade-in start, then a fade-out
	// whose alpha truncates to 0 at 2989 ms (the old port hid it at 12000).
	o.Settle(1000 + ObjectiveShownMs)
	if o.Visible != 1 || o.State != BannerFadeOut || o.Stamp != 1000+ObjectiveShownMs {
		t.Errorf("banner %d/%d/%d at %d ms, want fading out", o.Visible, o.State, o.Stamp, ObjectiveShownMs)
	}
	o.Settle(1000 + ObjectiveShownMs + 2989)
	if o.Visible != 0 || o.State != BannerHidden {
		t.Errorf("banner %d/%d after the fade-out", o.Visible, o.State)
	}
}

// The banner timeline of 0x704810 (fade-in 2000, shown to 12000, fade-out
// 2989) is the same stepped at 2 ms and at 33 ms.
func TestObjectiveBannerTimelineFrameLength(t *testing.T) {
	at := func(step uint32) map[uint32]int {
		var o ObjectiveList
		o.Add(1)
		o.SetEnabled(1, false, 0, 0)
		o.SetEnabled(1, true, 5, 1000)
		got := map[uint32]int{}
		for now := uint32(1000); now <= 17000; now += step {
			o.Settle(now)
			if now%66 == 0 {
				got[now] = int(o.State)*2 + int(o.Visible)
			}
		}
		return got
	}
	a, b := at(2), at(33)
	for k, v := range b {
		if a[k] != v {
			t.Fatalf("at %d ms: 2 ms gives %d, 33 ms %d", k, a[k], v)
		}
	}
	var o ObjectiveList
	o.Add(1)
	o.SetEnabled(1, false, 0, 0)
	o.SetEnabled(1, true, 5, 0)
	for _, c := range []struct {
		now   uint32
		state int
		vis   uint8
	}{{1999, BannerFadeIn, 1}, {2000, BannerShown, 1}, {11999, BannerShown, 1}, {12000, BannerFadeOut, 1}, {14988, BannerFadeOut, 1}, {14989, BannerHidden, 0}} {
		o.Settle(c.now)
		if int(o.State) != c.state || o.Visible != c.vis {
			t.Fatalf("at %d: state %d visible %d, want %d %d", c.now, o.State, o.Visible, c.state, c.vis)
		}
	}
}

// TestRollWeather: the roll draws rand(100) per kind and, when it is below the
// probability, rand(window)+calStart; snow with probability 0 draws but never
// schedules (all shipped .day files).
func TestRollWeather(t *testing.T) {
	var draws []int
	seq := []int{50, 1000, 7}
	rand := func(n int) int {
		draws = append(draws, n)
		v := seq[0]
		seq = seq[1:]
		return v
	}
	p := WeatherParams{RainProbability: 90, RainPercentage: 70}
	r := RollWeather(p, rand, 0, 1440)
	if r.RainStart != 1000 || r.SnowStart != 0 || len(draws) != 3 || draws[0] != 100 || draws[1] != 1440 || draws[2] != 100 {
		t.Fatalf("%+v draws %v", r, draws)
	}
	w := LightWords(p, r)
	if w[0] != math.Float32bits(90) || w[1] != 0x3F333333 || w[2] != math.Float32bits(1000) || w[3] != 0 || w[4] != 0 {
		t.Fatalf("words %x", w)
	}
	// probability 0 (S3): the words are DefaultLightWords
	if got := LightWords(WeatherParams{RainPercentage: 70}, WeatherRoll{}); got != DefaultLightWords {
		t.Errorf("S3 words % x, defaults % x", got, DefaultLightWords)
	}
	// roll fails: rain not scheduled
	seq = []int{95, 3}
	if r := RollWeather(p, rand, 0, 1440); r.RainStart != 0 {
		t.Errorf("start %v with a failed roll", r.RainStart)
	}
}

func TestWeatherDefaultsRec(t *testing.T) {
	b := WeatherDefaultsRec()
	if len(b) != 0x194 || !bytes.Equal(b[:0x12C], make([]byte, 0x12C)) || get32(b, 0x12C) != lightStageDefaults[0] || get32(b, 0x18C) != 0 {
		t.Fatalf("defaults record % x", b[0x12C:0x15C])
	}
}

// TestTriggerConstructors: the 0x100 trigger carries the item's modify slot,
// the runtime gate its radius 1.0 and fire clock twice.
func TestTriggerConstructors(t *testing.T) {
	a := NewAnimTrigger(13, 3868, 10147, -462, 2000)
	g := NewGateTrigger(19, 135, 5164646)
	snap := TriggerFromView([]Trigger{a, g})
	raw, err := MarshalTriggerSection(snap)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseTriggerSection(raw)
	if err != nil {
		t.Fatal(err)
	}
	x, y := back.Recs[0], back.Recs[1]
	if x.Type != 0x100 || x.Arg != 2 || x.ID != 13 || x.I0A != 1 || x.B12 != 1 || x.I26 != 1 || x.Float(0) != 3868 || x.Float(3) != 2000 {
		t.Errorf("anim %+v", x)
	}
	if y.Type != 0x20 || y.Arg != 2 || y.ID != 19 || y.I0E != 135 || y.Float(3) != 1 || y.Float(0) != 0 || y.I26 != 5164646 || y.I2A != 5164646 {
		t.Errorf("gate %+v", y)
	}
}

// TestObjectAndFacilityBuilders: the builders produce records the section 9/10
// writers and parsers round-trip, with the class layouts of the retail saves.
func TestObjectAndFacilityBuilders(t *testing.T) {
	box, err := NewObjectItem(ObjectItemSpec{Recno: 1, Type: 289, Class: 10, ModelPath: `Object\Models_Items\Accessories\Treasurebox\goldtreasurebox`,
		X: 3127, Y: 11365, Z: 517.004395, HD: -229.999924, Damage: 50, Defense: 30, Duration: 20, Open: true, Treasure: 160, Level: 1})
	if err != nil {
		t.Fatal(err)
	}
	gate, err := NewObjectItem(ObjectItemSpec{Recno: 2, Type: 731, Class: 1, Name: "Castle Bridge", ModelPath: `Object\Models_Unique\Scenario3\OrleansWalls\Bridge`, Nation: 2, HD: 179.999985, HP: 300})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewObjectItem(ObjectItemSpec{Class: 13}); err == nil {
		t.Error("class 13 (SWITCH) has no template")
	}
	if ObjectItemClassKnown(13) || !ObjectItemClassKnown(10) || !ObjectItemClassKnown(ItemClassLadder) {
		t.Error("class table")
	}
	// LADDER: the MISC base (0x416A50 + 0x4178E0) with class 11, the type's
	// ITEMTYPE index and .pro values, +0x7B = 2 (0x49EA90 l.221-224), no tail.
	ladder, err := NewObjectItem(ObjectItemSpec{Recno: 3, Type: 77, Class: ItemClassLadder, ItemTypeIdx: 9, Damage: 4, Defense: 5, Duration: 6,
		ModelPath: `Object\Models_Items\Ladder`})
	if err != nil {
		t.Fatal(err)
	}
	if le16at(ladder.Raw[:], 0x4A) != 11 || le16at(ladder.Raw[:], 0x4C) != 9 || get32(ladder.Raw[:], 0x4E) != 0 ||
		ladder.Raw[0x7B] != 2 || ladder.HasExtra || get32(ladder.Raw[:], 0x6E) != 4 || get32(ladder.Raw[:], 0x76) != 6 ||
		math.Float32frombits(get32(ladder.Raw[:], 0x6A)) != 1 {
		t.Errorf("ladder base % x", ladder.Raw[0x48:0x80])
	}
	wall, err := NewObjectItem(ObjectItemSpec{Recno: 4, Type: 78, Class: ItemClassWall, ItemTypeIdx: 3, ModelLevel: 2, Damage: 7, HP: 500})
	if err != nil {
		t.Fatal(err)
	}
	if le16at(wall.Raw[:], 0x4A) != ItemClassWall || le16at(wall.Raw[:], 0x4E) != 2 || get32(wall.Raw[:], 0x6E) != 7 || len(wall.Extra) != 0x2D {
		t.Errorf("wall base % x", wall.Raw[0x48:0x80])
	}
	if want := []byte{0xA0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0}; !bytes.Equal(box.Extra, want) {
		t.Errorf("container extra % x, retail % x", box.Extra, want)
	}
	if box.Raw[0x7B] != 2 || le16at(box.Raw[:], 6) != 289 || box.SubHead != nil || gate.SubHead == nil || gate.SubTail == nil || len(gate.Extra) != 0x19 {
		t.Errorf("item layout: 7b=%d type %d", box.Raw[0x7B], le16at(box.Raw[:], 6))
	}
	if math.Float32frombits(get32(gate.Raw[:], 0x5E)) != float32(179.999985*math.Pi/180) || get32(gate.SubRec[:], 0x1C) != get32(gate.Raw[:], 0x5E) {
		t.Error("rotation")
	}
	is := &ItemArraySnapshot{Slots: []ItemSlotSnapshot{{Live: true, Item: box}, {Live: true, Item: gate}, {Live: true, Item: ladder}, {Live: true, Item: wall}}}
	b, err := MarshalItemSection(is)
	if err != nil {
		t.Fatal(err)
	}
	if back, err := ParseItemSection(b, nil); err != nil || len(back.Slots) != 4 || back.Slots[2].Item.Raw != ladder.Raw {
		t.Fatalf("items do not round-trip: %v", err)
	}

	if c, ok := FacilityClassID("barrack"); !ok || c != 1 {
		t.Error("BARRACK")
	}
	if c, ok := FacilityClassID("SHOP"); !ok || c != 2 {
		t.Error("SHOP")
	}
	if c, ok := FacilityClassID("WORKSHOP"); !ok || c != 16 {
		t.Error("WORKSHOP is class 16")
	}
	if c, ok := FacilityClassID("RECRUIT"); !ok || c != 3 {
		t.Error("RECRUIT is class 3")
	}
	if DefaultItemExtraSizes[4] != 0x2D || DefaultItemExtraSizes[11] != -1 {
		t.Error("WALL (4: 0x2D) and LADDER (11: -1) extra sizes")
	}
	fb, err := NewFacility(FacilitySpec{Class: 1, Recno: 1, Name: "Additional Spawn 9", X: 10306.28, Y: 12666.96, HD: 180, Width: 128, Length: 128, Place: 11})
	if err != nil {
		t.Fatal(err)
	}
	fs, err := NewFacility(FacilitySpec{Class: 2, Recno: 2, Name: "Weapon Shop", X: 9373.37, Y: 8667.5, Width: 128, Length: 128, Height: 0, Place: 12})
	if err != nil {
		t.Fatal(err)
	}
	if math.Float32frombits(get32(fb.Raw[:], 0x31)) != float32(math.Pi) || math.Float32frombits(get32(fb.Raw[:], 0x35)) != float32(10306.28)-64 {
		t.Error("facility geometry")
	}
	fa := &FacilityArraySnapshot{Slots: []FacilitySlotSnapshot{{Live: true, Facility: fb}, {Live: true, Facility: fs}}}
	b, err = MarshalFacilitySection(fa)
	if err != nil {
		t.Fatal(err)
	}
	if back, err := ParseFacilitySection(b, nil); err != nil || len(back.Slots) != 2 || *back.Slots[1].Facility.Tail != 12 {
		t.Fatalf("facilities do not round-trip: %v", err)
	}
}
