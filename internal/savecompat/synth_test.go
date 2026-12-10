package savecompat

import (
	"bytes"
	"errors"
	"math"
	"sort"
	"strings"
	"testing"
	"time"
)

// diffs lists the byte offsets where a and b differ (and the length mismatch).
func diffs(a, b []byte) []int {
	var out []int
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			out = append(out, i)
		}
	}
	if len(a) != len(b) {
		out = append(out, -1)
	}
	return out
}

// allowed reports whether every diff offset is covered by mask (ranges [lo,hi)).
func allowedDiffs(t *testing.T, what string, d []int, mask [][2]int) {
	t.Helper()
	for _, off := range d {
		ok := false
		for _, m := range mask {
			if off >= m[0] && off < m[1] {
				ok = true
			}
		}
		if !ok {
			t.Errorf("%s: unexpected difference at %#x", what, off)
		}
	}
}

func TestJulianDayNumber(t *testing.T) {
	if got := JulianDayNumber(1429, 4, 29); got != 0x223A26 {
		t.Fatalf("1429-04-29 = %#x, want 0x223A26", got)
	}
}

func TestCalendarSysEndingBytes(t *testing.T) {
	c := CalendarRec(NewCalendarView(1429, 4, 29, 900, 3, 1234))
	v := ViewFromCalendar(c)
	if v.DayNumber != 0x223A26 || v.Year != 1429 || v.Month != 4 || v.Day != 29 || v.Minutes != 900 || v.MinutesPerDay != 1440 {
		t.Fatalf("calendar %+v", v)
	}
	if !bytes.Equal(CalendarRec(v), c) {
		t.Fatal("calendar view round trip")
	}
	s := SysRecs(SysView{Speed: 1, SavedSpeed: 1, Running: 1, ClockMs: 0x495AD6})
	want := [][]byte{{0, 0, 0x80, 0x3f}, {1, 0}, {1}, {0xd6, 0x5a, 0x49, 0}}
	for i := range want {
		if !bytes.Equal(s[i], want[i]) {
			t.Fatalf("sys rec %d = %x want %x", i, s[i], want[i])
		}
	}
}

func TestRetailFixedSectionsExact(t *testing.T) {
	for name, sf := range retailSaves(t) {
		cal := sf.Sections[0].FixedRecs[0]
		if got := CalendarRec(ViewFromCalendar(cal)); !bytes.Equal(got, cal) {
			t.Errorf("%s: section 1 not byte-exact: %v", name, diffs(got, cal))
		}
		sys := sf.Sections[1].FixedRecs
		got := SysRecs(ViewFromSys(sys))
		for i := range sys {
			if !bytes.Equal(got[i], sys[i]) {
				t.Errorf("%s: section 2 rec %d differs", name, i)
			}
		}
		if e := sf.Sections[4].FixedRecs[0]; get32(e, 0) != EndingProgressDefault {
			t.Errorf("%s: section 5 = %x", name, e)
		}
		// Section 15: only the typed overlay is modelled; compare just that.
		c := sf.Sections[14].FixedRecs
		if v := ViewFromController(ControllerRecs(ViewFromController(c))); v != ViewFromController(c) {
			t.Errorf("%s: controller overlay round trip", name)
		}
	}
}

// bAllowed are the retail bytes of B that hold heap pointers or residue (i11 §15).
func bMask(nObjs int) [][2]int {
	m := [][2]int{{0x27, 0x2B}, {0x28E, 0x293}, {bListAPtr, bListAPtr + 4}, {bListBPtr, bListBPtr + 4}, {0x2B + stVM, 0x2B + stVM + 4}}
	for i := 0; i < nObjs; i++ {
		o := bObjRecs + i*ObjectiveSize
		m = append(m, [2]int{o + 1, o + 9})
	}
	return m
}

func TestRetailBattleRecipe(t *testing.T) {
	for name, sf := range retailSaves(t) {
		ret := sf.Sections[3].Battle
		v := ViewFromBattle(ret)
		got, err := BattleFromView(v)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// B (and S, which sits inside it).
		allowedDiffs(t, name+" B", diffs(got.B[:], ret.B[:]), append(bMask(len(v.EndConds)), [2]int{0, 5}, [2]int{0x1B1, 0x1B5}))
		// B[0..4] are always 1 in the samples.
		if !bytes.Equal(got.B[:5], []byte{1, 1, 1, 1, 1}) || !bytes.Equal(ret.B[:5], []byte{1, 1, 1, 1, 1}) {
			t.Errorf("%s: B[0..4] %x vs %x", name, got.B[:5], ret.B[:5])
		}
		if !bytes.Equal(got.B[bMission:bMission+ScenarioSize], got.S[:]) {
			t.Errorf("%s: S is not B[0x17:]", name)
		}
		if len(got.Stages) != len(ret.Stages) || len(got.Objs) != len(ret.Objs) {
			t.Fatalf("%s: counts differ", name)
		}
		for i := range got.Stages {
			g, r := got.Stages[i], ret.Stages[i]
			// +0x186 VM pointer; +0x19E/+0x1A2 are pointers whose non-zero-ness matters.
			allowedDiffs(t, name+" stage", diffs(g.Rec[:], r.Rec[:]), [][2]int{{stVM, stVM + 4}, {stTitle, stTitle + 8}})
			if (get32(g.Rec[:], stTitle) != 0) != (get32(r.Rec[:], stTitle) != 0) ||
				(get32(g.Rec[:], stSubtitle) != 0) != (get32(r.Rec[:], stSubtitle) != 0) {
				t.Errorf("%s: title presence differs", name)
			}
			if !bytes.Equal(g.Str1, r.Str1) || len(g.Str2) != len(r.Str2) {
				t.Errorf("%s: stage strings %q/%d vs %q/%d", name, g.Str1, len(g.Str2), r.Str1, len(r.Str2))
			}
			if n := len(r.Str1); n > 0 && len(r.Str2) >= n && !bytes.Equal(g.Str2[:n], r.Str2[:n]) {
				t.Errorf("%s: buggy second string prefix", name)
			}
			if r.Rec[stValue] == 0 && get32(r.Rec[:], stValue) == 0 {
				t.Errorf("%s: retail stage value is 0", name)
			}
		}
		if !bytes.Equal(got.Embedded.Rec[:], make([]byte, StageRecSize)) || !bytes.Equal(ret.B[bEmbedded:bEmbedded+StageRecSize], got.B[bEmbedded:bEmbedded+StageRecSize]) {
			t.Errorf("%s: embedded stage record is not zero / not B[0x2B:]", name)
		}
		for i := range got.Objs {
			allowedDiffs(t, name+" obj", diffs(got.Objs[i].Rec[:], ret.Objs[i].Rec[:]), [][2]int{{1, 9}})
			if !bytes.Equal(got.Objs[i].Str1, ret.Objs[i].Str1) || !bytes.Equal(got.Objs[i].Str2, ret.Objs[i].Str2) {
				t.Errorf("%s: objective %d strings", name, i)
			}
		}
		if !equalU16(got.ListA, ret.ListA) || !equalU16(got.ListB, ret.ListB) {
			t.Errorf("%s: lists", name)
		}
		// Whole section: marshalled sizes agree except for the buggy string
		// tail (same lengths by construction).
		gb, err := MarshalBattleSection(got)
		if err != nil {
			t.Fatal(err)
		}
		if len(gb) != len(sf.Sections[3].Raw) {
			t.Errorf("%s: section 4 is %d bytes, retail %d", name, len(gb), len(sf.Sections[3].Raw))
		}
	}
}

func equalU16(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRetailModifyIndexRecipe(t *testing.T) {
	for name, sf := range retailSaves(t) {
		items, ret := sf.Sections[9].Items, sf.Sections[10].Modify
		var mods []ModifyItem
		for i := range items.Slots {
			if items.Slots[i].Live {
				mods = append(mods, ModifyItem{Recno: int32(i + 1), Category: int(items.Slots[i].Item.Class)})
			}
		}
		got, slotOf, err := BuildModifyIndex(mods)
		if err != nil {
			t.Fatal(err)
		}
		// Every indexed id is exactly the set of retail ids.
		var gotIDs, retIDs []int
		for _, s := range got.Slots {
			gotIDs = append(gotIDs, int(s.ID))
		}
		for _, s := range ret.Slots {
			if s.Live {
				retIDs = append(retIDs, int(s.ID))
			}
		}
		if len(gotIDs) != len(retIDs) {
			t.Errorf("%s: %d eligible items, retail indexes %d", name, len(gotIDs), len(retIDs))
			continue
		}
		for i := range gotIDs {
			if gotIDs[i] != retIDs[i] {
				t.Errorf("%s: id %d vs %d", name, gotIDs[i], retIDs[i])
				break
			}
		}
		// Retail items store their own slot; non-indexed items have slot 0.
		for i := range items.Slots {
			if !items.Slots[i].Live {
				continue
			}
			rs := int(le16at(items.Slots[i].Item.Raw[:], 2))
			if _, in := slotOf[int32(i+1)]; !in && rs != 0 {
				t.Errorf("%s: item %d not eligible (category %d) but has slot %d", name, i+1, items.Slots[i].Item.Class, rs)
			}
		}
		exact := bytes.Equal(ok(MarshalModifySection(got)), sf.Sections[10].Raw)
		holes := len(ret.FreeList) > 0
		if !exact && !holes {
			t.Errorf("%s: section 11 differs although retail has no history holes", name)
		}
		t.Logf("%s: section 11 byte-exact=%v (retail free list %d)", name, exact, len(ret.FreeList))
	}
}

func ok(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

func TestRetailProfileRecipe(t *testing.T) {
	for name, sf := range retailSaves(t) {
		ret := sf.Sections[13].Profiles
		v, found := ViewFromProfile(ret)
		if !found {
			t.Fatalf("%s: no profile", name)
		}
		got, err := ProfileFromView(v)
		if err != nil {
			t.Fatal(err)
		}
		gb := ok(MarshalProfileSection(got))
		// P starts after slotCount(4) hdr(2) flag(2) prefix(2); mask its three heap pointers.
		allowedDiffs(t, name+" profile", diffs(gb, sf.Sections[13].Raw), [][2]int{{10 + 0x24, 10 + 0x28}, {10 + 0x2C, 10 + 0x30}, {10 + 0x34, 10 + 0x38}})
		if !bytes.Equal(got.Slots[0].Profile.P[:0x24], ret.Slots[0].Profile.P[:0x24]) {
			t.Errorf("%s: P prefix", name)
		}
	}
}

func TestRetailTerritoryAndTriggerRecipes(t *testing.T) {
	for name, sf := range retailSaves(t) {
		ret := sf.Sections[17].Territory
		got := TerritoryFromView(ret.Recs)
		for i := range ret.Recs {
			r := ret.Recs[i]
			r.ZeroResidue() // retail stack residue (h6 Q3.22)
			g := got.Recs[i].encode()
			rr := r.encode()
			if !bytes.Equal(g[:], rr[:]) {
				t.Errorf("%s: territory %d differs at %v", name, i+1, diffs(g[:], rr[:]))
			}
		}
		tr := sf.Sections[18].Triggers
		gt := TriggerFromView(tr.Recs)
		for i := range tr.Recs {
			g := gt.Recs[i].encode()
			r := tr.Recs[i].Raw
			var mask [][2]int
			if !triggerUsesArgs(tr.Recs[i].Type) {
				mask = append(mask, [2]int{0x13, 0x23}) // arg slots the type never writes
			}
			if !triggerUsesI3F(tr.Recs[i].Type) {
				mask = append(mask, [2]int{0x3F, 0x43})
			}
			allowedDiffs(t, name+" trigger", diffs(g[:], r[:]), mask)
		}
	}
}

func TestRetailMessageLogRecipe(t *testing.T) {
	for name, sf := range retailSaves(t) {
		ret := sf.Sections[19].Messages
		v := ViewFromMessageLog(ret)
		got, err := MessageLogFromView(v)
		if err != nil {
			t.Fatal(err)
		}
		if got.Hdr != ret.Hdr || got.ArrA != ret.ArrA || got.ArrB != ret.ArrB {
			t.Errorf("%s: header %v %v %v vs %v %v %v", name, got.Hdr, got.ArrA, got.ArrB, ret.Hdr, ret.ArrA, ret.ArrB)
		}
		for i := range got.Slots {
			g, r := got.Slots[i], ret.Slots[i]
			allowedDiffs(t, name+" msg", diffs(g.Rec[:], r.Rec[:]), [][2]int{{0x17, 0x1F}})
			if !bytes.Equal(g.Text1, r.Text1) || !bytes.Equal(g.Text2, r.Text2) {
				t.Errorf("%s: message %d text", name, i+1)
			}
		}
		gb := ok(MarshalMessageSection(got))
		if len(gb) != len(sf.Sections[19].Raw) {
			t.Errorf("%s: section 20 is %d bytes, retail %d", name, len(gb), len(sf.Sections[19].Raw))
		}
	}
}

func TestMessageLogChainRules(t *testing.T) {
	v := MsgLogView{CurrentMission: 2, Entries: []MsgView{
		{Mission: 1, Text: "a", Portrait: "METZ1", Stamp: 10},
		{Mission: 1, Kind: 1, Text: "b", Portrait: "M0009", Stamp: 20},
		{Mission: 2, Text: "c", Portrait: "TMESS", Stamp: 30},
	}}
	s, err := MessageLogFromView(v)
	if err != nil {
		t.Fatal(err)
	}
	if s.Hdr != [3]uint32{3, 3, 2} || s.ArrA[1] != 1 || s.ArrA[2] != 3 || s.ArrB[1] != 2 || s.ArrB[2] != 1 {
		t.Fatalf("header %+v", s)
	}
	if get32(s.Slots[1].Rec[:], 7) != 1 || get32(s.Slots[1].Rec[:], 0xB) != 3 || get32(s.Slots[2].Rec[:], 0xB) != 0 || get32(s.Slots[0].Rec[:], 7) != 0 {
		t.Fatal("prev/next follow the global append order")
	}
	if _, err := MessageLogFromView(MsgLogView{Entries: []MsgView{{Mission: 9}}}); err == nil {
		t.Fatal("mission 9 has no group")
	}
}

func TestBattleFromViewInvariants(t *testing.T) {
	v := BattleView{Mission: 1, Stage: 1, TargetStage: 1, Gold: 100, Stages: []StageView{{
		World: `scenario1\S1L1w`, Uni: `scenario1\S1L1.uni`, Script: "S1L1", Desc: "S1L1_des", Obj: "S1L1_obj", Map: "S1L1_map",
		Title: "The Arrival", Subtitle: "A subtitle", TimeLimit: -1, Remaining: -1, Value: 0}},
		EndConds: []EndCondView{{Type: 0, Desc: "Reach the gate", Enabled: 1, Gold: 500, Exp: 1000}},
		ListA:    []uint16{0x48}}
	s, err := BattleFromView(v)
	if err != nil {
		t.Fatal(err)
	}
	if s.Stages[0].Rec[stValue] != 1 {
		t.Error("stage value must be clamped to >= 1 (init guard)")
	}
	if !bytes.Equal(s.B[bMission:bMission+ScenarioSize], s.S[:]) {
		t.Error("S must equal B[0x17:0x2A0]")
	}
	if get32(s.B[:], bListACap) != 11 || get32(s.B[:], bListBCap) != 10 || get32(s.B[:], bListAPtr+4) != 1 {
		t.Error("list counts / capacities")
	}
	if s.B[bHeroes] != 0 || s.B[:5][0] != 1 {
		t.Error("B+5 is 0 for mission 1")
	}
	if len(s.Stages[0].Str2) != len("A subtitle")+1 || !bytes.HasPrefix(s.Stages[0].Str2, []byte("The Arrival")) {
		t.Errorf("second string bug: %q", s.Stages[0].Str2)
	}
	v.Mission, v.HeroesAvailable = 2, true
	if s, _ = BattleFromView(v); s.B[bHeroes] != 1 {
		t.Error("heroes flag")
	}
	if _, err := MarshalBattleSection(s); err != nil {
		t.Fatal(err)
	}
	v.Stage = 2
	if _, err := BattleFromView(v); err == nil {
		t.Error("stage index out of range must fail")
	}
}

func TestModifyEligibleAndIndex(t *testing.T) {
	for c, want := range map[int]bool{0: false, 1: true, 5: false, 12: false, 16: false, 20: true, 21: false} {
		if ModifyEligible(c) != want {
			t.Errorf("category %d", c)
		}
	}
	s, slots, err := BuildModifyIndex([]ModifyItem{{5, 1}, {2, 5}, {3, 20}, {1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Slots) != 3 || s.Slots[0].ID != 1 || s.Slots[1].ID != 3 || s.Slots[2].ID != 5 || slots[2] != 0 || slots[3] != 2 {
		t.Fatalf("%+v %v", s.Slots, slots)
	}
	b := ok(MarshalModifySection(s))
	if want := []byte{3, 0, 0, 0, 1, 0, 1, 0, 1, 0, 3, 0, 1, 0, 5, 0, 0, 0, 0, 0}; !bytes.Equal(b, want) {
		t.Fatalf("%x", b)
	}
}

// retailInput rebuilds a SynthInput out of the typed views of a retail save,
// with the entity sections passed through.
func retailInput(sf *SAVFile) SynthInput {
	cal := ViewFromCalendar(sf.Sections[0].FixedRecs[0])
	prof, _ := ViewFromProfile(sf.Sections[13].Profiles)
	in := SynthInput{
		Now: time.Unix(1_700_000_000, 0), Local: time.UTC, Description: sf.Header.SaveName(), AutoFlag: sf.Header.AutoSaveFlag,
		Calendar: cal, Sys: ViewFromSys(sf.Sections[1].FixedRecs),
		World:      WorldTemplate(sf.Sections[2].World),
		Battle:     ViewFromBattle(sf.Sections[3].Battle),
		Nations:    sf.Sections[6].Nations,
		Places:     sf.Sections[7].Places,
		Facilities: sf.Sections[8].Facilities,
		Items:      sf.Sections[9].Items,
		Units:      sf.Sections[12].Units,
		Profile:    prof,
		Controller: ViewFromController(sf.Sections[14].FixedRecs),
		Messages:   ViewFromMessageLog(sf.Sections[19].Messages),
	}
	for _, t := range sf.Sections[17].Territory.Recs {
		in.Territories = append(in.Territories, t)
	}
	for _, t := range sf.Sections[18].Triggers.Recs {
		in.Triggers = append(in.Triggers, t)
	}
	return in
}

func TestRetailFullResynthesis(t *testing.T) {
	for name, sf := range retailSaves(t) {
		in := retailInput(sf)
		out, err := SynthesizeSAV(in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		back, err := ParseSAV(out, ParseOptions{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var exact, partial []int
		for i := range back.Sections {
			a, b := back.Sections[i].Raw, sf.Sections[i].Raw
			if bytes.Equal(a, b) {
				exact = append(exact, i+1)
			} else {
				partial = append(partial, i+1)
			}
		}
		sort.Ints(exact)
		t.Logf("%s: byte-exact sections %v; differing (masks/partial) %v; size %d", name, exact, partial, len(out))
		// Sections whose state is fully modelled must match exactly: the
		// entity sections and the world template always, 1, 2, 5, 6, 12 always.
		must := map[int]bool{1: true, 2: true, 3: true, 5: true, 6: true, 7: true, 8: true, 9: true, 13: true}
		if len(sf.Sections[11].Throws.Slots) == 0 {
			must[12] = true // M1 keeps six expired projectile slots (history)
		}
		for _, n := range partial {
			if must[n] {
				t.Errorf("%s: section %d must be byte-exact", name, n)
			}
		}
		if len(out) != 0 && back.Header.MissionNumber != sf.Header.MissionNumber {
			t.Errorf("%s: header mission", name)
		}
	}
}

func TestSynthesizeNeedsWorld(t *testing.T) {
	var in SynthInput
	if _, err := SynthesizeSAV(in); !errors.Is(err, ErrWorldSynthUnavailable) || !strings.Contains(err.Error(), "section 3 synthesis not available") {
		t.Fatalf("err = %v", err)
	}
	if _, err := WorldTemplate(nil)(`scenario1\S1L1w`); !errors.Is(err, ErrWorldSynthUnavailable) {
		t.Fatal("nil template")
	}
}

func TestWorldTemplateRefusesOtherWorld(t *testing.T) {
	var e [WorldElemSize]byte
	copy(e[6:], `scenario3\S3L1w`)
	tpl := WorldTemplate(&WorldArraySnapshot{Slots: []WorldSlot{{Live: true, Elem: e}}})
	if _, err := tpl(`scenario3\s3l1w`); err != nil {
		t.Fatal(err)
	}
	if _, err := tpl(`scenario1\S1L1w`); !errors.Is(err, ErrWorldSynthUnavailable) {
		t.Fatalf("different world must be refused: %v", err)
	}
}

func TestValidateRejectsBadStageValue(t *testing.T) {
	for _, sf := range retailSaves(t) {
		b := sf.Sections[3].Battle
		b.Stages[0].Rec[stValue], b.Stages[0].Rec[stValue+1] = 0, 0
		out, err := MarshalSAV(sf)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateSAV(out, ParseOptions{}); err == nil || !strings.Contains(err.Error(), "init{}") {
			t.Fatalf("stage value 0 must fail validation, got %v", err)
		}
		return
	}
}

func TestValidateAcceptsRetail(t *testing.T) {
	for name, sf := range retailSaves(t) {
		out, err := MarshalSAV(sf)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateSAV(out, ParseOptions{}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCalendarMinutesFloat(t *testing.T) {
	if math.Float32bits(1440) != 0x44B40000 {
		t.Fatal("1440.0")
	}
}
