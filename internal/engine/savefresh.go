package engine

import (
	"encoding/binary"
	"math"
	"path"
	"strings"
	"sync"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/world"
)

// Fresh-start save synthesis (docs/ghidra/i13-save-remaining.md): the objects,
// facilities, triggers, objective banner list and weather words that a save
// taken at a mission start holds, derived from the stage files and the script
// calls. They are used while the live game has no model of its own for them
// (no load happened and no live items/facilities exist).

// freshSaveMs: a save this soon after the scenario start is a first-frame
// snapshot (Mission2-AutoSave: 3 play seconds): the light system has not ticked
// and both weather blend records are still zero.
const freshSaveMs = 5000

// gameplayCategories is 0x4A4050: the ITEMCLAS rows whose objects are created
// in the mission build (and indexed in section 11).
func gameplayCategory(c int) bool {
	switch c {
	case 1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 13, 14, 15, 17, 18, 19, 20:
		return true
	}
	return false
}

// freshEntities holds the section 9 and 10 snapshots derived from the stage
// files plus the lookups the triggers need.
type freshEntities struct {
	items      *savecompat.ItemArraySnapshot
	facilities *savecompat.FacilityArraySnapshot
	slotByName map[string]int // lower-cased ObjectName -> modify slot (first item)
	// Skipped lists the gameplay objects and facilities left out because their
	// section layout is not decoded ("class N <name>", "facility CLASS <name>").
	Skipped []string
}

// freshEntities is built once per session.
func (s *saveSession) freshEntities() *freshEntities {
	if s.fresh != nil {
		return s.fresh
	}
	f := &freshEntities{slotByName: map[string]int{}}
	s.fresh = f
	fsys, w := s.m.fsys, s.m.world
	if fsys == nil || w == nil {
		return f
	}
	f.buildItems(fsys, w)
	f.buildFacilities(w, s.m.workshopSpec)
	return f
}

func (f *freshEntities) buildItems(vf *vfs.FS, w *world.World) {
	objs, skipped, ok := stageObjectItems(vf, w)
	if !ok {
		return
	}
	f.items = &savecompat.ItemArraySnapshot{}
	f.Skipped = append(f.Skipped, skipped...)
	for _, o := range objs {
		if !o.saved {
			continue
		}
		f.items.Slots = append(f.items.Slots, savecompat.ItemSlotSnapshot{Live: true, Item: o.item})
		if name := o.spec.Name; name != "" {
			if _, dup := f.slotByName[strings.ToLower(name)]; !dup {
				f.slotByName[strings.ToLower(name)] = o.spec.Recno
			}
		}
	}
}

// stageObjectItem is one CreateObject item of the mission build: its object
// type, spec (world position, class) and, when saved, its section 10 record.
// build is the item recno of the original mission build (every gameplay
// object counts); spec.Recno is the fresh save's numbering, which skips the
// classes it has no record template for (WALL, KEG, ...).
type stageObjectItem struct {
	spec  savecompat.ObjectItemSpec
	item  savecompat.ItemSnapshot
	saved bool
	build int
	ty    resources.ObjectType
	obj   resources.StageObject
}

// objectTypesCache keeps the immutable object table (~800 .pro files) per
// install root when no override layer supplies a .pro file, and per *vfs.FS
// otherwise. A per-key sync.Once avoids duplicate loads under concurrent boots.
type objectTypesEntry struct {
	once sync.Once
	val  *resources.ObjectTypes
	err  error
}

var (
	objectTypesMu    sync.Mutex
	objectTypesByKey = map[any]*objectTypesEntry{}
)

func objectTypesCacheKey(vf *vfs.FS) any {
	if vf.OverrideDir() == "" {
		return vf.Root()
	}
	for _, e := range vf.Glob(".pro") {
		if e.Layer == vfs.LayerOverride {
			return vf
		}
	}
	return vf.Root()
}

func loadObjectTypes(vf *vfs.FS) (*resources.ObjectTypes, error) {
	key := objectTypesCacheKey(vf)
	objectTypesMu.Lock()
	ent := objectTypesByKey[key]
	if ent == nil {
		ent = &objectTypesEntry{}
		objectTypesByKey[key] = ent
	}
	objectTypesMu.Unlock()
	ent.once.Do(func() {
		ent.val, ent.err = resources.LoadObjectTypes(vf)
	})
	return ent.val, ent.err
}

// stageObjectItems enumerates the gameplay objects of every stage in the
// order of the mission build; the structures and the fresh save share it.
func stageObjectItems(vf *vfs.FS, w *world.World) (out []stageObjectItem, skipped []string, ok bool) {
	saved := 0
	types, err := loadObjectTypes(vf)
	if err != nil {
		return nil, nil, false
	}
	std, err := resources.LoadSTDSet(vf)
	if err != nil {
		return nil, nil, false
	}
	cls := map[string]int{}
	for i, r := range std.ItemClas {
		cls[strings.ToUpper(r.Code)] = i + 1
	}
	cat, _ := resources.LoadItems(vf)
	for _, st := range w.Stages {
		objs, err := resources.LoadStageObjects(vf, path.Join("map", w.MapDir, st.Node.Name+".stg"))
		if err != nil {
			continue
		}
		for _, o := range objs {
			ty, ok := types.Lookup(o.Path, o.ObjectFile)
			if !ok {
				continue
			}
			class := cls[strings.ToUpper(ty.ItemClass)]
			if !gameplayCategory(class) {
				continue
			}
			spec := savecompat.ObjectItemSpec{
				Recno: saved + 1, Type: ty.ID, Class: uint16(class), Name: o.ObjectName,
				ModelPath: modelPath(ty, o),
				X:         o.X + float32(int32(st.Origin[0])), Y: o.Y + float32(int32(st.Origin[1])), Z: o.Z, HD: o.HD,
				Nation: uint16(world.NationForKingdom(o.Kingdom)),
				Damage: int32(ty.Damage), Defense: int32(ty.Defense), Duration: int32(ty.Duration), Open: ty.OpenWithInteract,
				HP: objectHP(class, ty),
			}
			if class == savecompat.ItemClassWall || class == savecompat.ItemClassKeg {
				// type +0x62 (WALL init 0x449A30, KEG init 0x48F850)
				spec.ModelLevel = len(ty.Proto.Levels)
			}
			if class == savecompat.ItemClassSwitch {
				spec.TriggerItemName = o.TriggerItemName
			}
			if o.HasScale {
				spec.Scale, spec.HasScale = o.Scale, true
			}
			if class == savecompat.ItemClassGate {
				spec.NeedKey, spec.InitState, spec.FinalState = ty.Proto.NeedKey, o.InitState, o.FinalState
			}
			if class == savecompat.ItemClassPath && o.HasInitState {
				spec.InitState, spec.HasInitState = o.InitState, true
			}
			if o.HasTriggerType {
				spec.TriggerMask, spec.HasTriggerMask = resources.StageTriggerBit(o.TriggerType), true
			}
			if class == savecompat.ItemClassWall {
				if len(ty.Proto.Levels) > 0 {
					spec.Margin0 = int32(ty.Proto.Levels[0].Margin)
				}
			}
			if class == savecompat.ItemClassWall || class == savecompat.ItemClassLadder ||
				class == savecompat.ItemClassSwitch || class == savecompat.ItemClassPath || class == savecompat.ItemClassKeg {
				for i, r := range std.ItemType { // type +2: the STD.SET ITEMTYPE index
					if strings.EqualFold(r.Type, ty.Proto.ItemType) || strings.EqualFold(r.Type, ty.ItemType) {
						spec.ItemTypeIdx = uint16(i + 1)
						break
					}
				}
			}
			if class == 10 && o.Treasure != "" && !strings.EqualFold(o.Treasure, "none") && cat != nil {
				if id := cat.IDByCode(o.Treasure); id > 0 {
					spec.Treasure = id
					spec.Level = o.TreasureLevel
					if spec.Level < 0 {
						if d, ok := cat.ByCode(o.Treasure); ok {
							spec.Level = d.MinLevel
						}
					}
				}
			}
			e := stageObjectItem{spec: spec, build: len(out) + 1, ty: ty, obj: o}
			if savecompat.ObjectItemClassKnown(spec.Class) {
				if it, err := savecompat.NewObjectItem(spec); err == nil {
					e.item, e.saved = it, true
					saved++
				}
			}
			if !e.saved {
				skipped = append(skipped, "class "+ty.ItemClass+" "+o.ObjectFile)
			}
			out = append(out, e)
		}
	}
	return out, skipped, true
}

// modelPath is the model path the item record stores: the .pro Code (canonical
// case), else Path + ObjectFile as the .stg spells it.
func modelPath(ty resources.ObjectType, o resources.StageObject) string {
	if ty.ModelCode != "" {
		return ty.ModelCode
	}
	return strings.TrimRight(o.Path, "\\") + "\\" + o.ObjectFile
}

// objectHP is the hit point value of the extra record of walls, houses and
// gates: the type's .pro HP key (T+0x5E). Gate / obstacle / house copy it to
// +0xC2 = +0xC6, a wall to +0xC6 = +0xCA (0x48C360, 0x43D730, 0x48EB80,
// 0x449A30) [C i53 r45, i57 row 35]; the Mission2-AutoSave values are those
// types' keys.
func objectHP(class int, ty resources.ObjectType) int32 {
	switch class {
	case 1, 2, 3, 4:
		return int32(ty.Proto.HP)
	}
	return 0
}

func (f *freshEntities) buildFacilities(w *world.World, workshop func(recruitList, payTok, resource string) savecompat.WorkshopSpec) {
	f.facilities = &savecompat.FacilityArraySnapshot{}
	placeRecno := map[string]int{}
	n := 0
	for _, st := range w.Stages {
		for _, pd := range st.Places {
			if !pd.Facility {
				n++
				if _, dup := placeRecno[strings.ToLower(pd.Name)]; !dup {
					placeRecno[strings.ToLower(pd.Name)] = n
				}
			}
		}
	}
	for _, st := range w.Stages {
		for _, pd := range st.Places {
			if !pd.Facility {
				continue
			}
			class, ok := savecompat.FacilityClassID(pd.FacilityClass)
			if !ok {
				f.Skipped = append(f.Skipped, "facility "+pd.FacilityClass+" "+pd.FacilityName)
				continue
			}
			spec := savecompat.FacilitySpec{
				Class: class, Recno: len(f.facilities.Slots) + 1, Name: pd.FacilityName,
				X: float32(float64(pd.X) + float64(int32(st.Origin[0]))), Y: float32(float64(pd.Y) + float64(int32(st.Origin[1]))), Z: pd.Z, HD: float64(pd.HD),
				Width: pd.Width, Length: pd.Length, Height: pd.Height, Place: uint16(placeRecno[strings.ToLower(pd.Name)]),
			}
			if class == facClassWorkshop && workshop != nil {
				spec.Workshop = workshop(pd.RecruitList, pd.WorkshopType, pd.WorkshopRes)
			}
			fac, err := savecompat.NewFacility(spec)
			if err != nil {
				f.Skipped = append(f.Skipped, "facility "+pd.FacilityClass+" "+pd.FacilityName)
				continue
			}
			f.facilities.Slots = append(f.facilities.Slots, savecompat.FacilitySlotSnapshot{Live: true, Facility: fac})
		}
	}
}

// useFresh reports whether the entity sections come from the stage files: no
// save was loaded and the live game holds no items or facilities of its own.
func (s *saveSession) useFreshItems(live int) bool      { return !s.loaded && live == 0 }
func (s *saveSession) useFreshFacilities(live int) bool { return !s.loaded && live == 0 }

// ---- section 17 ----

// objectives is section 17: the replay of the script's end-condition calls
// (docs/ghidra/i13 §2), or the loaded save's records.
func (s *saveSession) objectives(clock int64) savecompat.HudView {
	if s.shadow.HudSet {
		return s.shadow.Hud
	}
	ws := s.m.State()
	var o savecompat.ObjectiveList
	for _, op := range ws.EndLog {
		if op.Add {
			o.Add(op.Recno)
			continue
		}
		n := 0
		if (op.On || op.Note != 0) && op.Recno >= 1 && op.Recno <= len(ws.EndCond) {
			n = len(savecompat.EncodeCP1252(s.saveText(ws.EndCond[op.Recno-1].Desc))) + 1
		}
		// 0x707400 writes the new front entry's text length, kind and time
		// unless DAT_00A58FA7 == 6 and the step record +0x19A == 1 (dis
		// 0x7074E4 / 0x707501); +0x19A is the scenario stage value when the call ran.
		text := !(s.mission == 6 && op.Stage == 1)
		switch op.Note {
		case 1:
			o.Notify(op.Recno, savecompat.NoteWin, n, uint32(op.Clock))
		case 2:
			o.Notify(op.Recno, savecompat.NoteLose, n, uint32(op.Clock))
		case gscript.EndNoteKey:
			o.Key(uint32(op.Clock))
			continue
		case 3:
			// NORMAL is 0x707400, the enable insert (a no-op for a listed entry).
			o.SetEnabledText(op.Recno, true, n, uint32(op.Clock), text)
		default:
			o.SetEnabledText(op.Recno, op.On, n, uint32(op.Clock), text)
		}
	}
	o.Settle(uint32(clock))
	return o.Hud()
}

// ---- section 16 ----

// weatherParams reads the rain and snow parameters of the world .day.
func (s *saveSession) weatherParams() (savecompat.WeatherParams, bool) {
	d := s.m.world.Day
	if d == nil {
		return savecompat.WeatherParams{}, false
	}
	return savecompat.WeatherParams{RainProbability: d.RainProbability, RainPercentage: d.RainPercentage,
		SnowProbability: d.SnowProbability, SnowPercentage: d.SnowPercentage}, true
}

// freshLight fills the eight dwords and the two weather records of a save that
// did not come from a load. The roll uses the engine's gameplay LCG seeded with
// the mission seed once per session: the original seeds its RNGs with
// time(NULL) at process start and saves no seed [C i63 Q3.2], so any
// deterministic seed is a port choice (distribution [C]); the same session
// therefore saves the same weather. Once the live schedule runs
// (weather_sched.go) its words (start, remaining) are written.
func (s *saveSession) freshLight(v savecompat.LightView, playMs int64) savecompat.LightView {
	p, ok := s.weatherParams()
	if !ok {
		return v
	}
	r := s.m.missionWeatherRoll(p) // the live schedule's roll (weather_sched.go)
	s.roll = &r
	v.Words = savecompat.LightWords(p, r)
	if w := s.m.wx; w != nil {
		v.Words = w.words()
	}
	if playMs >= freshSaveMs {
		v.Weather = [2][]byte{savecompat.WeatherDefaultsRec(), s.weatherRec()}
	}
	return v
}

// weatherRec is the in-flight weather record (rec 10): the defaults block
// with the live blend of the light controller (deltas, remaining minutes and
// rate of 0x4C02B0 / 0x4A7F70, rendering.WeatherRecord). Headless, without a
// light controller, it is the defaults block with the rate +0x190 = pct / 100
// that 0x4C02B0 left there once a rain or snow blend has run [C i63 Q3.3].
func (s *saveSession) weatherRec() []byte {
	b := savecompat.WeatherDefaultsRec()
	if s.lightRec != nil {
		if r, ok := s.lightRec(); ok {
			savecompat.PutWeatherBlend(b, savecompat.WeatherBlend(r))
			return b
		}
	}
	if w := s.m.wx; w != nil {
		for i := range w.k {
			if w.k[i].ran { // [H] the kind that ran last is not tracked: rain first
				binary.LittleEndian.PutUint32(b[0x190:], math.Float32bits(float32(float64(w.k[i].pct)/100)))
				break
			}
		}
	}
	return b
}

// ---- section 19 ----

// streamedStages are the nodes the initial stream-in loads (0x547630 around the
// hero); triggers exist for these only (0x450EA0 creates them when the stream-in
// flag is set). Without a hero position the first node is the one streamed.
func (s *saveSession) streamedStages() []*world.Stage {
	w := s.m.world
	if u, ok := s.m.ents.Units.Get(int32(s.m.State().Main[1])); ok {
		var out []*world.Stage
		for _, st := range w.Stages {
			if u.X+streamBox < st.Origin[0] || u.X-streamBox > st.Origin[0]+st.Size[0] ||
				u.Y+streamBox < st.Origin[1] || u.Y-streamBox > st.Origin[1]+st.Size[1] {
				continue
			}
			out = append(out, st)
		}
		return out
	}
	if len(w.Stages) > 0 {
		return w.Stages[:1]
	}
	return nil
}

// gateTrigger is a pending add_gate_trigger post: a GATE record with the
// item's modify slot, the main character and the fire clock (+0x26, +0x2A).
// A post whose clock has passed has fired and is gone.
func gateTrigger(ev gscript.UIEvent, main int, clock int64) (savecompat.Trigger, bool) {
	if ev.Kind != "GATE_TRIGGER" || len(ev.Args) < 1 || ev.Clock < clock {
		return savecompat.Trigger{}, false
	}
	return savecompat.NewGateTrigger(int16(ev.Args[0]), int16(main), int32(ev.Clock)), true
}
