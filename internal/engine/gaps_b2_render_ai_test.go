package engine

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"joanofarc/internal/ai"
	"joanofarc/internal/gameplay/structure"
	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
)

// The options persist re-applies CONFIG +0x96 (read live by 0x5FEC90) and,
// in a played mission, +0x9C (written at once by 0x74A700, read every frame
// by 0x5F1CC0). Water reflection / bump water have no widget and stay.
func TestPersistConfigReappliesMipAndShadow(t *testing.T) {
	eng, win := newTestEngine(t, DefaultConfig())
	eng.Config.SaveDir = t.TempDir()
	dev := win.RenderDevice().(*platform.NullRenderDevice)
	scene := &rendering.Scene{}
	scene.Shadows.Level, scene.Water.Level = 1, 1
	h := &hudRuntime{e: eng, scene: scene, ps: &playSession{sampler: &input.Sampler{}}}
	c := h.config()
	c.Raw[savecompat.ConfigOffMipFilter] = 0
	c.Raw[savecompat.ConfigOffQuality] = 3
	c.Raw[savecompat.ConfigOffWaterRefl] = 2
	h.persistConfig()
	if !dev.MipPoint {
		t.Fatal("+0x96 = 0 must switch the sampler to point mip filtering on persist")
	}
	if scene.Shadows.Level != 3 {
		t.Fatalf("shadow level %d, want 3 applied live", scene.Shadows.Level)
	}
	if scene.Water.Level != 1 {
		t.Fatal("water reflection has no options widget and must not change live")
	}
	if _, err := os.Stat(filepath.Join(eng.Config.SaveDir, "CONFIG.DAT")); err != nil {
		t.Fatalf("CONFIG.DAT not persisted: %v", err)
	}
	c.Raw[savecompat.ConfigOffMipFilter] = 1
	c.Raw[savecompat.ConfigOffQuality] = 0
	h.persistConfig()
	if dev.MipPoint || scene.Shadows.Level != 0 {
		t.Fatalf("second persist: mipPoint %v shadow %d", dev.MipPoint, scene.Shadows.Level)
	}
	// No play session (front-end options): the scene is left alone.
	h.ps = nil
	c.Raw[savecompat.ConfigOffQuality] = 2
	h.persistConfig()
	if scene.Shadows.Level != 0 {
		t.Fatal("the shadow level must only be applied to a played mission")
	}
}

// EngineItemClass is the body type 0x6AF310(unit+0x309 -> +0x5C)+4 that
// 0x543800 tests against 0xB (CROSSBOW): kind table of 0x442820, horse rider
// link 0x482930 (7), freed cart 0x51A8A0 (6), main character 0, others 1.
func TestEngineItemClassIsBodyType(t *testing.T) {
	cases := []struct {
		special string
		want    int
	}{{"CROSSBOW", 0xB}, {"CANNON", 9}, {"TREBUCHET", 0xF}, {"AUTOBOW", 0x11}, {"HORSE", 6}, {"CART", 0x13}, {"", 1}}
	for _, c := range cases {
		cb, eng, _, _ := crewFixture(t, c.special)
		rt := &aiRuntime{ps: cb.ps, cb: cb}
		if got := rt.EngineItemClass(eng.rec); got != c.want {
			t.Errorf("special %q: body type %#x, want %#x", c.special, got, c.want)
		}
	}

	cb, eng, _, er := crewFixture(t, "HORSE")
	rt := &aiRuntime{ps: cb.ps, cb: cb}
	putU16(er.Raw[:], unitOffRider, 77)
	if got := rt.EngineItemClass(eng.rec); got != bodyHorseRidden {
		t.Fatalf("ridden horse %d, want 7", got)
	}

	cb, eng, _, _ = crewFixture(t, "CART")
	rt = &aiRuntime{ps: cb.ps, cb: cb}
	eng.act.cartFreed = true
	cb.ps.mp.actors = append(cb.ps.mp.actors, eng.act)
	if got := rt.EngineItemClass(eng.rec); got != bodyHorse {
		t.Fatalf("freed cart %d, want 6", got)
	}

	cb, eng, _, _ = crewFixture(t, "")
	rt = &aiRuntime{ps: cb.ps, cb: cb, hero: eng.rec}
	if got := rt.EngineItemClass(eng.rec); got != bodyMain {
		t.Fatalf("main character %d, want 0", got)
	}
	if rt.EngineItemClass(9999) != 0 {
		t.Fatal("a gone unit has no model: 0")
	}
}

// ItemSize reads short(type +0x24) for every structure class the AI can
// hold as an item (gate, wall, keg, box).
func TestItemSizeEveryClass(t *testing.T) {
	set := structure.NewSet()
	widths := map[int]int{structure.ClassGate: 640, structure.ClassWall: 1200, structure.ClassKeg: 40, structure.ClassBox: 0x18000}
	id := 1
	ids := map[int]int{}
	for _, cls := range []int{structure.ClassGate, structure.ClassWall, structure.ClassKeg, structure.ClassBox} {
		p := structure.NewProto(resources.ObjectType{ID: 5}, cls)
		p.Width = widths[cls]
		set.Add(structure.New(id, p, [3]float32{}, float32(math.Pi), 0))
		ids[cls] = id
		id++
	}
	rt := &aiRuntime{cb: &combatSim{structs: set}}
	for cls, w := range widths {
		if got := rt.ItemSize(ids[cls]); got != int(int16(w)) {
			t.Errorf("class %d: ItemSize %d, want %d", cls, got, int(int16(w)))
		}
	}
}

// 0x4A0160 stores +0x24 / +0x26 / +0x28 by position after the class block:
// in every shipped item .pro the key there is the only Width, followed by
// Height and Weight, so the keyed .pro Width (Proto.Width) is that value.
func TestItemProWidthIsTypeOffset24(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	n := 0
	err := filepath.Walk(filepath.Join(root, "Item"), func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || !strings.EqualFold(filepath.Ext(p), ".pro") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var keys, vals []string
		for _, l := range strings.Split(string(b), "\n") {
			k, v, ok := strings.Cut(l, ":")
			if ok {
				keys = append(keys, strings.ToLower(strings.TrimSpace(k)))
				vals = append(vals, strings.TrimSpace(v))
			}
		}
		at, count := -1, 0
		hasClass := false
		for i, k := range keys {
			if k == "itemclass" {
				hasClass = true
			}
			if k == "width" {
				at, count = i, count+1
			}
		}
		if !hasClass {
			return nil
		}
		n++
		if count != 1 || at+2 >= len(keys) || keys[at+1] != "height" || keys[at+2] != "weight" {
			t.Errorf("%s: Width is not the single key before Height, Weight", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 800 {
		t.Fatalf("only %d item .pro files checked", n)
	}
}

// Cannon task 17 (0x544690) on the live runtime: TargetGone is 0x425D50 for
// items, so a live structure reaches ItemSize and the approach radius is
// Range(2) + short(type +0x24) / 2; a gate with HP (class 1) and a keg (no HP
// field, 999) both do; once the structure is gone the task ends.
func TestCannonRTSItemReachesItemSize(t *testing.T) {
	for _, c := range []struct {
		class, width int
	}{{structure.ClassGate, 640}, {structure.ClassKeg, 90}} {
		cb, eng, _, er := crewFixture(t, "CANNON", "M", "F")
		putU16(er.Raw[:], unitOffAttCan, 1)
		set := structure.NewSet()
		p := structure.NewProto(resources.ObjectType{ID: 5}, c.class)
		p.Width, p.HP = c.width, 500
		set.Add(structure.New(3, p, [3]float32{5000, 0, 0}, 0, 2))
		cb.structs = set
		rt := &aiRuntime{ps: cb.ps, cb: cb, ents: map[int]*aiEnt{eng.rec: {rec: eng.rec, act: eng.act}}}
		rt.GiveTask(eng.rec, ai.TaskRTSAttackItem, 1, 3, 0, 0, 0)
		if rt.Task(eng.rec) != ai.TaskRTSAttackItem || rt.TaskPara(eng.rec, 1) != 3 {
			t.Fatalf("class %d: task %d para %d", c.class, rt.Task(eng.rec), rt.TaskPara(eng.rec, 1))
		}
		if rt.TargetGone(3, true) || rt.ItemSize(3) != c.width {
			t.Fatalf("class %d: live structure gone %v size %d", c.class, rt.TargetGone(3, true), rt.ItemSize(3))
		}
		ai.Dispatch(rt, ai.AICannon, eng.rec)
		r2 := rt.Range(eng.rec, 2)
		var got *ai.Order
		for _, o := range rt.Queue(eng.rec).Orders() {
			if o.ID == ai.OrderApproachItem {
				o := o
				got = &o
			}
		}
		if got == nil || got.P[0] != 3 || got.P[1] != r2+c.width/2 || got.P[2] != 400 {
			t.Fatalf("class %d: approach %+v, want item 3 radius %d", c.class, got, r2+c.width/2)
		}
		set.Get(3).Removed = true
		ai.Dispatch(rt, ai.AICannon, eng.rec)
		if rt.Task(eng.rec) != 0 {
			t.Fatalf("class %d: task %d kept after the structure went", c.class, rt.Task(eng.rec))
		}
	}
}
