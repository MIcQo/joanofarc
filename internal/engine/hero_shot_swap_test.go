package engine

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/format/res"
	"joanofarc/internal/format/text"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
	"joanofarc/internal/ui"
)

func TestReleaseLeftMs(t *testing.T) {
	cases := []struct {
		shape       int
		hero, xbow  bool
		want        int
		description string
	}{
		{0, true, false, 650, "default"},
		{0, false, false, 650, "AI bow"},
		{0, false, true, 1300, "AI crossbow"},
		{0, true, true, 650, "hero crossbow keeps 650"},
		{4, false, true, 1667, "shape 4 before the crossbow rule"},
		{5, false, false, 1667, "shape 5"},
		{9, true, false, 1667, "shape 9"},
		{10, false, true, 0, "shape 10"},
	}
	for _, c := range cases {
		if got := releaseLeftMs(c.shape, c.hero, c.xbow); got != c.want {
			t.Errorf("%s: %d want %d", c.description, got, c.want)
		}
	}
}

// TestHandArrowRules: an AI unit takes the arrow at <= 850 ms left of
// SHTLOAD, keeps it in SHTIDLE, and loses it at the release; the hero holds
// it from the end of the draw until the launch.
func TestHandArrowRules(t *testing.T) {
	if aiArrowInHand("SHTLOAD", 851, 650) || !aiArrowInHand("SHTLOAD", 850, 650) {
		t.Fatal("SHTLOAD threshold")
	}
	if !aiArrowInHand("SHTIDLE", 0, 650) || !aiArrowInHand("SHTIDLEH", 5000, 650) {
		t.Fatal("SHTIDLE keeps the arrow")
	}
	if !aiArrowInHand("SHTOUT", 651, 650) || aiArrowInHand("SHTOUT", 650, 650) || aiArrowInHand("RUN", 9999, 650) {
		t.Fatal("SHTOUT release")
	}
	b := heroBow{phase: bowLoad}
	if heroArrowInHand(&b) {
		t.Fatal("hero holds no arrow during the draw")
	}
	b.phase = bowReady
	if !heroArrowInHand(&b) {
		t.Fatal("hero holds the arrow when aimed")
	}
	b.phase = bowShoot
	if !heroArrowInHand(&b) {
		t.Fatal("hero holds the arrow until the launch")
	}
	b.launched = true
	if heroArrowInHand(&b) {
		t.Fatal("arrow gone after the launch")
	}
}

// TestHandArrowFrameIndependence: the nock (850 ms left of SHTLOAD) and the
// release (650 ms left of SHTOUT) fall at the same clip time at 2 ms and
// 33 ms frames, up to one frame of quantisation.
func TestHandArrowFrameIndependence(t *testing.T) {
	clip := animation.Clip{Name: "c", StartMs: 0, EndMs: 2000}
	onset := func(move string, step int, want bool) int {
		an := animation.NewAnimator(animation.NewRig(nil, 1))
		an.Play(nil, clip, animation.PlayOptions{})
		for el := 0; el <= 2100; el += step {
			left := int(clip.DurationMs() - an.LocalMs())
			if aiArrowInHand(move, left, 650) == want {
				return el
			}
			an.Advance(step)
		}
		return -1
	}
	for _, c := range []struct {
		move  string
		want  bool
		exact int
	}{{"SHTLOAD", true, 1150}, {"SHTOUT", false, 1350}} {
		a, b := onset(c.move, 2, c.want), onset(c.move, 33, c.want)
		if a < c.exact || a >= c.exact+2 || b < c.exact || b >= c.exact+33 {
			t.Fatalf("%s: onset %d ms at 2 ms frames, %d ms at 33 ms frames, exact %d", c.move, a, b, c.exact)
		}
	}
}

// Every ammunition model the shot swap can draw is loaded by the loading
// screen's gpu step (warmGPU -> prewarmWeaponModels), so a shot creates no
// GPU object mid-game.
func TestHandArrowModelsPrewarmed(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	eng, err := Boot(BootOptions{ConfigPath: filepath.Join(t.TempDir(), "joa.toml"), DataDir: root, Headless: true,
		Width: 640, Height: 480, Mission: 1, Play: true, Actor: "JOAN_OF_ARC", Scheme: "K", NoAI: true,
		SimSeed: 7, CosmeticSeed: 7})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if err := eng.warmGPU(); err != nil { // the loading screen's 'gpu' step
		t.Fatal(err)
	}
	items, err := resources.LoadItems(eng.FS)
	if err != nil {
		t.Fatal(err)
	}
	cache := eng.weaponsFor(eng.preview.stage)
	dev := eng.Window.(*platform.HeadlessWindow).NullDevice()
	n := 0
	for _, it := range items.Items {
		if !ui.IsAmmo(ui.ItemTypeID(it.ItemType)) {
			continue
		}
		for _, loaded := range [...]bool{false, true} {
			model, _, ok := shotHandModel(it, loaded)
			if !ok {
				continue
			}
			before := dev.Created()
			cache.load(model)
			if dev.Created() != before {
				t.Fatalf("ammo %s model %s not prewarmed", it.Code, model)
			}
			n++
		}
	}
	if n == 0 {
		t.Fatal("no ammunition item with a hand model")
	}
	// The thunder bolt art is loaded with the world objects too.
	if lt := eng.preview.play.lightning; lt == nil || !lt.art.ready {
		t.Fatal("thunder bolt art not loaded at mission load")
	}
}

// TestShotHandModelLevels: the SHTLOAD nock is level 1 (the first ModelName)
// on the item's attach bone; a bolt loaded on a crossbow is level 3 (the
// third ModelName) on bone tag 3, the left hand (0x4F1760, 0x4A3F20,
// 0x50A9E0, table 0x9F7488); a missing level falls back to the base Model.
func TestShotHandModelLevels(t *testing.T) {
	bolt := resources.ItemDef{Code: "CROSSBOW_ARROW", AttachBoneName: "bip01 R Hand",
		ModelNames: []string{"crossbow_arrow.smo", "crossbow_arrow_shootout.smo", "crossbow_arrow_loaded.smo"},
		Raw:        map[string]string{"model": "arrow_on_floor.smo"}}
	if m, b, ok := shotHandModel(bolt, false); !ok || m != "crossbow_arrow.smo" || b != "bip01 R Hand" {
		t.Fatalf("nock: %q %q %v", m, b, ok)
	}
	if m, b, ok := shotHandModel(bolt, true); !ok || m != "crossbow_arrow_loaded.smo" || b != "bip01 L Hand" {
		t.Fatalf("loaded: %q %q %v", m, b, ok)
	}
	arrow := resources.ItemDef{AttachBoneName: "bip01 R Hand", ModelNames: []string{"arrow01.smo", "arrow01_hold.smo"},
		Raw: map[string]string{"model": "arrow.AM1"}}
	if m, _, _ := shotHandModel(arrow, false); m != "arrow01.smo" {
		t.Fatalf("arrow nock %q", m)
	}
	if m, _, _ := shotHandModel(arrow, true); m != "arrow.AM1" {
		t.Fatalf("arrow level 3 falls back to the base model, got %q", m)
	}
	if _, _, ok := shotHandModel(resources.ItemDef{AttachBoneName: "NONE"}, false); ok {
		t.Fatal("no attach bone: no hand model")
	}
	if !crossbowLoaded("SHTLOAD2", true) || !crossbowLoaded("SHTOUT", true) || crossbowLoaded("SHTLOAD", true) ||
		crossbowLoaded("SHTOUT", false) {
		t.Fatal("crossbow load window")
	}
	if !aiArrowInHand("SHTLOAD2", 0, 1300) {
		t.Fatal("SHTLOAD2 keeps the bolt")
	}
}

// TestWeaponModelLevelsPositional: 0x4A0160 reads the ModelLevel count of a
// WEAPON type and then takes that many following lines as the level models
// by position; in the shipped item.res those lines are all ModelName keys, so
// ItemDef.ModelNames (every ModelName line in order) is the same list.
func TestWeaponModelLevelsPositional(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fs, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := fs.ReadFile("item/item.res")
	if err != nil {
		t.Fatal(err)
	}
	c, err := res.Parse(b, res.RES38)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range c.Entries {
		pl, err := c.Payload(e)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := text.ParseKeyValue(pl)
		if err != nil {
			continue
		}
		if cls, _ := doc.Get("ItemClass"); !strings.EqualFold(strings.TrimSpace(cls), "WEAPON") {
			continue
		}
		def, err := resources.ParseItemDef(e.Name, pl)
		if err != nil {
			t.Fatal(err)
		}
		for i, kv := range doc.Pairs {
			if !strings.EqualFold(kv.Key, "ModelLevel") {
				continue
			}
			lv, _ := strconv.Atoi(strings.TrimSpace(kv.Value))
			for k := 1; k <= lv; k++ {
				if i+k >= len(doc.Pairs) || !strings.EqualFold(doc.Pairs[i+k].Key, "ModelName") {
					t.Fatalf("%s: line %d after ModelLevel %d is not ModelName", e.Name, k, lv)
				}
				if got := strings.TrimSpace(doc.Pairs[i+k].Value); k > len(def.ModelNames) || def.ModelNames[k-1] != got {
					t.Fatalf("%s: level %d model %q, ModelNames %v", e.Name, k, got, def.ModelNames)
				}
			}
			n++
			break
		}
	}
	if n == 0 {
		t.Fatal("no WEAPON type with ModelLevel")
	}
}
