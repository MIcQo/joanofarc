package savecompat

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrWorldSynthUnavailable is the defensive error for section 3 (the world
// array): no WorldSource was supplied or the world's .wor/.stg files could not
// be read. A save is never written with a guessed world.
var ErrWorldSynthUnavailable = errors.New("section 3 world data unavailable")

// WorldSource produces section 3 for the world the save is in (the stage
// record's world path, e.g. `scenario1\S1L1w`); the engine supplies the recipe
// of docs/ghidra/i12-save-world.md (SynthesizeWorldSection) over the game files.
type WorldSource func(worldName string) (*WorldArraySnapshot, error)

// WorldTemplate serves section 3 from the shadow of a retail load. It refuses
// a world other than the one the shadow was read from: a retail load followed
// by a mission change must not silently write the old map.
func WorldTemplate(shadow *WorldArraySnapshot) WorldSource {
	return func(name string) (*WorldArraySnapshot, error) {
		if shadow == nil {
			return nil, ErrWorldSynthUnavailable
		}
		for i := range shadow.Slots {
			if sl := &shadow.Slots[i]; sl.Live {
				have := cstr(sl.Elem[6 : 6+0x20])
				if !strings.EqualFold(have, name) {
					return nil, fmt.Errorf("%w: template is world %q, the save is in %q", ErrWorldSynthUnavailable, have, name)
				}
				return shadow, nil
			}
		}
		return nil, ErrWorldSynthUnavailable
	}
}

// SynthInput is everything a fresh .SAV needs, as typed views plus the entity
// snapshots the engine exported (sections 7, 8, 9, 10, 13).
type SynthInput struct {
	Now         time.Time
	Local       *time.Location
	Description string
	AutoFlag    byte

	Calendar CalendarView
	Sys      SysView
	Ending   uint32 // section 5, 0 = EndingProgressDefault

	World WorldSource

	Battle     BattleView
	Nations    *NationArraySnapshot
	Places     *PlaceArraySnapshot
	Facilities *FacilityArraySnapshot
	Items      *ItemArraySnapshot // item category = Class; the modify slot is patched into rec[+2]
	Throws     *ThrowItemArraySnapshot
	News       *NewsSnapshot
	Units      *UnitArraySnapshot

	Profile     ProfileView
	Controller  ControllerView
	Light       LightView
	Hud         HudView
	Territories []Territory
	Triggers    []Trigger
	Messages    MsgLogView
}

// SynthesizeSAV writes a complete .SAV from typed state. Sections 15, 16 and
// 17 are only partially modelled (zeros around the typed fields); section 3
// needs in.World.
func SynthesizeSAV(in SynthInput) ([]byte, error) {
	sf := &SAVFile{}
	if in.World == nil {
		return nil, ErrWorldSynthUnavailable
	}
	if in.Nations == nil || in.Places == nil || in.Facilities == nil || in.Items == nil || in.Units == nil {
		return nil, errors.New("savecompat: entity sections 7, 8, 9, 10 and 13 are required")
	}
	b := in.Battle
	if b.Mission != 0 && (b.Stage < 1 || int(b.Stage) > len(b.Stages)) {
		return nil, fmt.Errorf("savecompat: stage index %d outside 1..%d", b.Stage, len(b.Stages))
	}
	var worldName string
	if b.Mission != 0 {
		worldName = b.Stages[b.Stage-1].World
	}
	world, err := in.World(worldName)
	if err != nil {
		return nil, err
	}
	battle, err := BattleFromView(b)
	if err != nil {
		return nil, err
	}

	// Section 11 is an index over the live items; the slot lives in the item
	// record, so section 10 is patched on a copy before it is marshalled.
	items := &ItemArraySnapshot{Slots: append([]ItemSlotSnapshot(nil), in.Items.Slots...)}
	var mods []ModifyItem
	for i := range items.Slots {
		if items.Slots[i].Live {
			mods = append(mods, ModifyItem{Recno: int32(i + 1), Category: int(items.Slots[i].Item.Class)})
		}
	}
	modify, slotOf, err := BuildModifyIndex(mods)
	if err != nil {
		return nil, err
	}
	for i := range items.Slots {
		if items.Slots[i].Live {
			put16(items.Slots[i].Item.Raw[:], 2, uint16(slotOf[int32(i+1)]))
		}
	}

	profile, err := ProfileFromView(in.Profile)
	if err != nil {
		return nil, err
	}
	msgs, err := MessageLogFromView(in.Messages)
	if err != nil {
		return nil, err
	}
	light, err := LightRecs(in.Light)
	if err != nil {
		return nil, err
	}
	hud, err := HudRecs(in.Hud)
	if err != nil {
		return nil, err
	}
	ending := in.Ending
	if ending == 0 {
		ending = EndingProgressDefault
	}
	end := make([]byte, 4)
	put32(end, 0, ending)
	news, throws := in.News, in.Throws
	if news == nil {
		news = &NewsSnapshot{}
	}
	if throws == nil {
		throws = &ThrowItemArraySnapshot{}
	}

	calendar := CalendarRec(in.Calendar)
	sf.Header = NewHeader(in.Now, in.Local, in.Description, uint32(b.Mission), in.AutoFlag)
	sf.Header.SyncFromDate(calendar)
	set := func(n int, s Section) { s.Number = n; sf.Sections[n-1] = s }
	set(1, Section{FixedRecs: [][]byte{calendar}})
	set(2, Section{FixedRecs: SysRecs(in.Sys)})
	set(3, Section{World: world})
	set(4, Section{Battle: battle})
	set(5, Section{FixedRecs: [][]byte{end}})
	set(6, Section{News: news})
	set(7, Section{Nations: in.Nations})
	set(8, Section{Places: in.Places})
	set(9, Section{Facilities: in.Facilities})
	set(10, Section{Items: items})
	set(11, Section{Modify: modify})
	set(12, Section{Throws: throws})
	set(13, Section{Units: in.Units})
	set(14, Section{Profiles: profile})
	set(15, Section{FixedRecs: ControllerRecs(in.Controller)})
	set(16, Section{FixedRecs: light})
	set(17, Section{FixedRecs: hud})
	set(18, Section{Territory: TerritoryFromView(in.Territories)})
	set(19, Section{Triggers: TriggerFromView(in.Triggers)})
	set(20, Section{Messages: msgs})
	out, err := MarshalSAV(sf)
	if err != nil {
		return nil, err
	}
	if err := ValidateSAV(out, ParseOptions{}); err != nil {
		return nil, fmt.Errorf("savecompat: synthesized save failed validation: %w", err)
	}
	return out, nil
}

// ValidateSAV runs the checks the original loader performs (header size and
// magic, flags & 0x80, 21 markers, every section consumed exactly, counts and
// capacities) plus the cross-section invariants the loader relies on (S twice,
// stage index and script names, init guard value, world capacity, section 11
// <-> section 10 index, place links, message log header). It reports every
// problem found.
func ValidateSAV(b []byte, opts ParseOptions) error {
	sf, err := ParseSAV(b, opts)
	if err != nil {
		return err
	}
	var bad []string
	add := func(f string, a ...any) { bad = append(bad, fmt.Sprintf(f, a...)) }
	h := &sf.Header
	if h.Flags&0x80 != 0 {
		add("header flags %#x has the reject bit 0x80", h.Flags)
	}
	if string(h.PathPrefix[:]) != "SAV" {
		add("header path prefix %q", h.PathPrefix[:])
	}
	if h.GameMode != 9 {
		add("header game mode %d, want 9 (in-mission)", h.GameMode)
	}
	if bt := sf.Sections[3].Battle; bt == nil {
		add("section 4 missing")
	} else {
		v := ViewFromBattle(bt)
		if string(bt.B[bMission:bMission+ScenarioSize]) != string(bt.S[:]) {
			add("section 4: S is not B[0x17:0x2A0]")
		}
		if h.MissionNumber != uint32(v.Mission) {
			add("header mission %d != section 4 mission %d", h.MissionNumber, v.Mission)
		}
		if v.Mission != 0 {
			if len(v.Stages) == 0 || v.Stage < 1 || int(v.Stage) > len(v.Stages) {
				add("section 4: stage %d of %d", v.Stage, len(v.Stages))
			} else {
				st := v.Stages[v.Stage-1]
				if st.Script == "" || st.World == "" {
					add("section 4: stage %d lacks its world or script name", v.Stage)
				}
				if st.Value < 1 {
					add("section 4: stage value %d: init{} would run the one-time setup again", st.Value)
				}
			}
		}
		if len(v.ListA)+ListCapSlack != int(get32(bt.B[:], bListACap)) || len(v.ListB)+ListCapSlack != int(get32(bt.B[:], bListBCap)) {
			add("section 4: list capacities are not count+%d", ListCapSlack)
		}
		for i := range bt.Objs {
			if string(bt.B[bObjRecs+i*ObjectiveSize:bObjRecs+(i+1)*ObjectiveSize]) != string(bt.Objs[i].Rec[:]) {
				add("section 4: objective %d differs between B and the record list", i+1)
			}
		}
		if len(bt.Units) != 0 {
			add("section 4: embedded units are not supported")
		}
	}
	if w := sf.Sections[2].World; w != nil {
		live := 0
		for i := range w.Slots {
			sl := &w.Slots[i]
			if !sl.Live {
				continue
			}
			live++
			if get32(sl.Elem[:], worldOffCapacity) < get32(sl.Elem[:], worldOffItemCnt) {
				add("section 3: capacity %d < item count %d", get32(sl.Elem[:], worldOffCapacity), get32(sl.Elem[:], worldOffItemCnt))
			}
		}
		if live == 0 {
			add("section 3: no live world")
		}
	}
	items := sf.Sections[9].Items
	if m := sf.Sections[10].Modify; m != nil && items != nil {
		seen := map[int32]bool{}
		for s := range m.Slots {
			if !m.Slots[s].Live {
				continue
			}
			id := int32(m.Slots[s].ID)
			seen[id] = true
			if int(id) > len(items.Slots) || id < 1 || !items.Slots[id-1].Live {
				add("section 11: slot %d refers to item %d which does not exist", s+1, id)
				continue
			}
			if got := int(le16at(items.Slots[id-1].Item.Raw[:], 2)); got != s+1 {
				add("section 11: item %d stores slot %d, indexed at %d", id, got, s+1)
			}
		}
		for i := range items.Slots {
			if items.Slots[i].Live && ModifyEligible(int(items.Slots[i].Item.Class)) && !seen[int32(i+1)] {
				add("section 10: item %d (category %d) is missing from section 11", i+1, items.Slots[i].Item.Class)
			}
		}
	}
	if ps := sf.Sections[7].Places; ps != nil {
		if us := sf.Sections[12].Units; us != nil {
			for i := range ps.Slots {
				if ps.Slots[i].Live && ps.Slots[i].Place.HasLink() {
					id := int(ps.Slots[i].LinkID)
					if id < 1 || id > len(us.Slots) || !us.Slots[id-1].Live {
						add("section 8: place %d links to unit %d which does not exist", i+1, id)
					}
				}
			}
		}
	}
	if m := sf.Sections[19].Messages; m != nil {
		n := uint32(len(m.Slots))
		if m.Hdr[0] != n || m.Hdr[1] != n {
			add("section 20: header count %d/%d, %d records", m.Hdr[0], m.Hdr[1], n)
		}
		var cnt [msgGroups]uint32
		for i := range m.Slots {
			if mi := le16at(m.Slots[i].Rec[:], 0); mi >= 0 && int(mi) < msgGroups {
				cnt[mi]++
			} else {
				add("section 20: record %d has mission %d", i+1, mi)
			}
			if id := get32(m.Slots[i].Rec[:], 3); id != uint32(i+1) {
				add("section 20: record %d has id %d", i+1, id)
			}
		}
		if cnt != m.ArrB {
			add("section 20: group counts %v do not match the records %v", m.ArrB, cnt)
		}
	}
	if t := sf.Sections[17].Territory; t != nil {
		for i := range t.Recs {
			if t.Recs[i].RecNo != int32(i+1) {
				add("section 18: territory %d has recno %d", i+1, t.Recs[i].RecNo)
			}
		}
	}
	if len(bad) > 0 {
		return errors.New(strings.Join(bad, "; "))
	}
	return nil
}
