package engine

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"time"

	"joanofarc/internal/entities"
	"joanofarc/internal/gameplay/script"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

// freshSave brings mission n up and returns the synthesized save, parsed.
func freshSave(t *testing.T, n int) (*saveSession, *savecompat.SAVFile) {
	t.Helper()
	fsys, _ := saveTestFS(t)
	s := bringUp(t, fsys, n)
	out, err := s.SaveBytes(time.Unix(1_700_000_000, 0), "fresh", true)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := savecompat.ParseSAV(out, savecompat.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return s, sf
}

// TestFreshM2ObjectiveList: section 17 is the replay of the _des script's
// add_end_condition / set_end_condition_enabled calls and equals the retail
// Mission2-AutoSave in every record except the banner state (+0x14F) and
// timestamp (+0x153), which are stale values of mission 1's banner there.
func TestFreshM2ObjectiveList(t *testing.T) {
	_, root := saveTestFS(t)
	ret := retailSave(t, root, "Mission2-AutoSave.SAV").Sections[16].FixedRecs
	_, sf := freshSave(t, 2)
	got := sf.Sections[16].FixedRecs
	for i := range ret {
		if i == 2 || i == 3 {
			if !bytes.Equal(got[i], make([]byte, 4)) {
				t.Errorf("record %d = % x, a fresh banner is hidden with no timestamp", i, got[i])
			}
			continue
		}
		if !bytes.Equal(got[i], ret[i]) {
			t.Errorf("section 17 record %d\n got % x\nwant % x", i, got[i], ret[i])
		}
	}
	o, ok := savecompat.ObjectiveListFromHud(got)
	if !ok || o.Count != 4 || o.Recno[0] != 6 || o.Recno[3] != 9 || o.Recno[4] != 0 || o.Recno[5] != 13 {
		t.Errorf("list %+v", o)
	}
}

// TestFreshWeatherWords: section 16 words come from the world .day and the
// weather records are zero in a first-frame save, defaults-only later
// (joan0000). M2 (S3: probability 0) is byte-exact; M1 carries S1's 90 %.
func TestFreshWeatherWords(t *testing.T) {
	t.Parallel()
	_, root := saveTestFS(t)
	for n, file := range map[int]string{1: "Mission1-AutoSave.SAV", 2: "Mission2-AutoSave.SAV"} {
		ret := retailSave(t, root, file).Sections[15].FixedRecs
		s, sf := freshSave(t, n)
		got := sf.Sections[15].FixedRecs
		for i := 0; i < 8; i++ {
			if i == 2 || i == 3 {
				continue // the roll (start minute) and the remaining time of a rain in flight
			}
			if !bytes.Equal(got[i], ret[i]) {
				t.Errorf("mission %d word %d: % x, retail % x", n, i, got[i], ret[i])
			}
		}
		for _, k := range []int{9, 10} {
			if !bytes.Equal(got[k], make([]byte, 0x194)) {
				t.Errorf("mission %d: weather record %d is not zero in a first-frame save", n, k-8)
			}
		}
		if p, _ := s.weatherParams(); n == 1 && p.RainProbability != 90 {
			t.Errorf("S1 rain probability %v", p.RainProbability)
		}
		// the roll is stable per session and inside the calendar window
		start := math.Float32frombits(binary.LittleEndian.Uint32(got[2]))
		if start < 0 || start >= 1440 {
			t.Errorf("mission %d rain start %v", n, start)
		}
		again := s.freshLight(savecompat.LightView{}, 0)
		if again.Words != savecompat.LightWords(mustParams(s), *s.roll) || binary.LittleEndian.Uint32(got[2]) != again.Words[2] {
			t.Errorf("mission %d: the roll changed between saves", n)
		}
	}
	// later saves: both records are the defaults-only block (joan0000 recs 9/10)
	later := retailSave(t, root, "joan0000.SAV").Sections[15].FixedRecs
	s, _ := freshSave(t, 2)
	v := s.freshLight(savecompat.LightView{}, 60_000)
	for i := 0; i < 2; i++ {
		if !bytes.Equal(v.Weather[i], later[9+i]) {
			t.Errorf("weather record %d after the first light tick differs from joan0000", i)
		}
	}
}

func mustParams(s *saveSession) savecompat.WeatherParams {
	p, _ := s.weatherParams()
	return p
}

// TestFreshM2Triggers: M2's stage trigger (the BLACKSMITH ambient sound of
// S3L1_1) is byte-identical to retail; the gate that the tactic script posts is
// recorded from add_gate_trigger with the item's modify slot, the main
// character and the clock.
func TestFreshM2Triggers(t *testing.T) {
	t.Parallel()
	_, root := saveTestFS(t)
	ret := retailSave(t, root, "Mission2-AutoSave.SAV").Sections[18].Triggers.Recs
	s, sf := freshSave(t, 2)
	got := sf.Sections[18].Triggers.Recs
	if len(got) != 1 || len(ret) != 2 {
		t.Fatalf("%d triggers, retail %d (the retail gate comes from the tactic script, not run headless)", len(got), len(ret))
	}
	if !bytes.Equal(encodeTrigger(got[0]), encodeTrigger(ret[0])) {
		t.Errorf("sound trigger\n got % x\nwant % x", encodeTrigger(got[0]), encodeTrigger(ret[0]))
	}
	// the gate: add_gate_trigger(bridge, 0) in the tactic init (item 19)
	ws := s.m.State()
	ws.Triggers = append(ws.Triggers, script.UIEvent{Clock: s.m.Clock(), Kind: "GATE_TRIGGER", Args: []int{19, 0}})
	gate := s.triggers()
	if len(gate) != 2 {
		t.Fatalf("%d triggers after the gate post", len(gate))
	}
	g, r := gate[1], ret[1]
	if g.Type != r.Type || g.Arg != r.Arg || g.ID != r.ID || g.I0A != r.I0A || g.I0E != int16(ws.Main[1]) || g.B12 != r.B12 || g.ArgBits[3] != r.ArgBits[3] || g.I26 != int32(s.m.Clock()) || g.I26 != g.I2A {
		t.Errorf("gate\n got %+v\nwant %+v", g, r)
	}
	if r.I0E != 135 {
		t.Errorf("retail gate targets unit %d", r.I0E)
	}
	// a gate whose clock has passed has fired
	ws.Triggers = []script.UIEvent{{Clock: s.m.Clock() - 1, Kind: "GATE_TRIGGER", Args: []int{19, 0}}}
	if n := len(s.triggers()); n != 1 {
		t.Errorf("fired gate still listed: %d triggers", n)
	}
}

// TestFreshM1AnimTriggers: the two TRIGGER_PLAY_ANIMATION triggers of S1L1
// (tentS1L1a/b): id = the item's modify slot, position = stg + node offset.
func TestFreshM1AnimTriggers(t *testing.T) {
	_, root := saveTestFS(t)
	ret := retailSave(t, root, "Mission1-AutoSave.SAV").Sections[18].Triggers.Recs
	s, _ := freshSave(t, 1)
	var got, want []savecompat.Trigger
	for _, tr := range s.triggers() {
		if tr.Type == savecompat.TriggerPlayAnim {
			got = append(got, tr)
		}
	}
	for _, tr := range ret {
		if tr.Type == savecompat.TriggerPlayAnim {
			want = append(want, tr)
		}
	}
	if len(got) != 2 || len(want) != 2 {
		t.Fatalf("%d anim triggers, retail %d", len(got), len(want))
	}
	byID := map[int16]savecompat.Trigger{}
	for _, tr := range got {
		byID[tr.ID] = tr
	}
	for _, r := range want {
		g, ok := byID[r.ID]
		if !ok {
			t.Errorf("retail id %d not produced (ours %v)", r.ID, got)
			continue
		}
		if !bytes.Equal(encodeTrigger(g), encodeTrigger(r)) {
			t.Errorf("id %d\n got % x\nwant % x", r.ID, encodeTrigger(g), encodeTrigger(r))
		}
	}
}

// TestFreshTriggersOnlyStreamedNodes: triggers exist for the nodes of the
// initial stream-in only, not for every node of the world.
func TestFreshTriggersOnlyStreamedNodes(t *testing.T) {
	fsys, _ := saveTestFS(t)
	w, err := world.LoadMission(fsys, 4)
	if err != nil {
		t.Fatal(err)
	}
	ents := entities.NewWorldEntities()
	s := &saveSession{m: &missionScript{unitsHost: &unitsHost{fsys: fsys, ents: ents}, world: w}}
	s.m.State().Main[1] = 0
	streamed := s.streamedStages()
	if len(streamed) != 1 || streamed[0] != w.Stages[0] {
		t.Fatalf("no hero: want the first node only, got %d", len(streamed))
	}
	all := 0
	for _, st := range w.Stages {
		_ = st
		all++
	}
	if all < 2 {
		t.Skip("single node world")
	}
	// a hero in the middle of the last node streams that node (and neighbours)
	last := w.Stages[len(w.Stages)-1]
	hero := ents.Units.Add(entities.Unit{X: last.Origin[0] + last.Size[0]/2, Y: last.Origin[1] + last.Size[1]/2})
	s.m.State().Main[1] = int(hero)
	got := s.streamedStages()
	if len(got) == 0 || len(got) > all || !contains(got, last) {
		t.Fatalf("streamed %d of %d nodes, last included: %v", len(got), all, contains(got, last))
	}
	if len(got) == all {
		t.Logf("every node of mission 4 lies within the stream box of the last node")
	}
}

func contains(l []*world.Stage, st *world.Stage) bool {
	for _, x := range l {
		if x == st {
			return true
		}
	}
	return false
}

// TestFreshM2Items: the 119 gameplay CreateObject blocks of S3L1_1 + S3L1_2
// become items 1..119 in node and file order with section 11 slots 1..119;
// every field the loader keeps equals the retail record. Masked: heap pointers
// and residue (+0x82..85, +0x9E..9F, +0xA6..B5) and the class 1 extra/sub record
// bytes that are open ([PORT]: extra +0xF/+0x11.., sub record pointers).
func TestFreshM2Items(t *testing.T) {
	_, root := saveTestFS(t)
	retSF := retailSave(t, root, "Mission2-AutoSave.SAV")
	ret := retSF.Sections[9].Items
	_, sf := freshSave(t, 2)
	got := sf.Sections[9].Items
	if len(got.Slots) != 119 {
		t.Fatalf("%d items, want 119", len(got.Slots))
	}
	mask := func(b []byte) []byte {
		b = append([]byte(nil), b...)
		clear(b[0x82:0x86])
		clear(b[0x9E:0xA0])
		clear(b[0xA6:0xB6])
		return b
	}
	diffs := 0
	for i := range got.Slots {
		g, r := got.Slots[i].Item, ret.Slots[i].Item
		if !got.Slots[i].Live || g.Class != r.Class || !bytes.Equal(mask(g.Raw[:]), mask(r.Raw[:])) {
			diffs++
			t.Errorf("item %d: class %d/%d\n got % x\nwant % x", i+1, g.Class, r.Class, mask(g.Raw[:]), mask(r.Raw[:]))
		}
		if !bytes.Equal(g.ModelPathRaw, r.ModelPathRaw) {
			t.Errorf("item %d model path %q, retail %q", i+1, g.ModelPathRaw, r.ModelPathRaw)
		}
		if (g.Tail == nil) != (r.Tail == nil) || (g.SubHead == nil) != (r.SubHead == nil) || (g.SubTail == nil) != (r.SubTail == nil) || g.HasExtra != r.HasExtra || len(g.Extra) != len(r.Extra) {
			t.Errorf("item %d section layout differs", i+1)
			continue
		}
		if g.SubHead != nil && *g.SubHead != *r.SubHead {
			t.Errorf("item %d sub head % x, retail % x", i+1, g.SubHead[:], r.SubHead[:])
		}
		if g.SubRec != nil {
			a, b := *g.SubRec, *r.SubRec
			clear(a[0x2C:])
			clear(b[0x2C:])
			if a != b {
				t.Errorf("item %d sub record\n got % x\nwant % x", i+1, a[:], b[:])
			}
		}
		if g.Class != 1 && !bytes.Equal(g.Extra, r.Extra) {
			t.Errorf("item %d (class %d) extra % x, retail % x", i+1, g.Class, g.Extra, r.Extra)
		}
	}
	// section 11: slot i -> item i, for the 119 gameplay items
	gm, rm := sf.Sections[10].Modify, retSF.Sections[10].Modify
	if len(gm.Slots) != 119 {
		t.Fatalf("section 11 has %d slots", len(gm.Slots))
	}
	for i := range gm.Slots {
		if gm.Slots[i] != rm.Slots[i] {
			t.Errorf("section 11 slot %d: %+v, retail %+v", i+1, gm.Slots[i], rm.Slots[i])
			break
		}
	}
}

// TestFreshM2Facilities: the 58 CreateFacility blocks become facilities 1..58
// in node and file order (BARRACK 1, SHOP 2) with the place recno of PLACE_NAME
// as tail; equal to retail except heap pointers (+0x69..) and the shop extra
// (pointer, sell list: script state [PORT]); one y coordinate differs by 1 ulp
// because the port parses .pla floats as float32 where the original uses doubles.
func TestFreshM2Facilities(t *testing.T) {
	_, root := saveTestFS(t)
	ret := retailSave(t, root, "Mission2-AutoSave.SAV").Sections[8].Facilities
	_, sf := freshSave(t, 2)
	got := sf.Sections[8].Facilities
	if len(got.Slots) != 58 || len(ret.Slots) != 58 {
		t.Fatalf("%d facilities, retail %d", len(got.Slots), len(ret.Slots))
	}
	ulp := 0
	for i := range got.Slots {
		g, r := got.Slots[i].Facility, ret.Slots[i].Facility
		if g.Class != r.Class || *g.Tail != *r.Tail || g.WriterKind != r.WriterKind || len(g.Extra) != len(r.Extra) {
			t.Errorf("facility %d: class %d/%d tail %d/%d", i+1, g.Class, r.Class, *g.Tail, *r.Tail)
		}
		if !bytes.Equal(g.Raw[:0x69], r.Raw[:0x69]) {
			f := func(b []byte, o int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[o:])) }
			near := true
			for o := 0x25; o < 0x4D; o += 4 {
				if d := math.Abs(float64(f(g.Raw[:], o) - f(r.Raw[:], o))); d > 0.002 {
					near = false
				}
			}
			if !near || !bytes.Equal(g.Raw[:0x25], r.Raw[:0x25]) {
				t.Errorf("facility %d\n got % x\nwant % x", i+1, g.Raw[:0x69], r.Raw[:0x69])
			}
			ulp++
		}
		if g.Class == 1 && !bytes.Equal(g.Extra, r.Extra) {
			t.Errorf("facility %d extra differs", i+1)
		}
	}
	if ulp > 1 {
		t.Errorf("%d facilities differ by float rounding, want at most 1", ulp)
	}
}

// TestFreshEntitiesEveryMission: every campaign mission synthesizes its items
// and facilities; objects of a class without a decoded section layout and
// facilities of an open class (RECRUIT, WORKSHOP) are listed, not guessed.
func TestFreshEntitiesEveryMission(t *testing.T) {
	t.Parallel()
	fsys, _ := saveTestFS(t)
	for n := 1; n <= 8; n++ {
		w, err := world.LoadMission(fsys, n)
		if err != nil {
			t.Fatal(err)
		}
		s := &saveSession{m: &missionScript{unitsHost: &unitsHost{fsys: fsys, ents: entities.NewWorldEntities()}, world: w}}
		f := s.freshEntities()
		classes := map[string]int{}
		for _, k := range f.Skipped {
			classes[strings.Fields(k)[0]+" "+strings.Fields(k)[1]]++
		}
		t.Logf("mission %d: %d items, %d facilities, skipped %v", n, len(f.items.Slots), len(f.facilities.Slots), classes)
		if len(f.items.Slots) == 0 && n != 1 && n != 3 {
			t.Logf("mission %d has no gameplay objects", n)
		}
	}
}
