package audio

import (
	"log/slog"
	"os"
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

func dataRig(t *testing.T) (*System, *platform.Mixer, *platform.FakeDevice, *resources.STDSet) {
	t.Helper()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Skipf("game data not available: %v", err)
	}
	std, err := resources.LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	bank, err := resources.OpenSoundBank(fsys)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { bank.Close() })
	dev := platform.NewFakeDevice()
	mix := platform.NewMixer(dev, true)
	return New(Config{Mixer: mix, Table: std, Bank: bank, Log: slog.Default()}), mix, dev, std
}

func TestRealRowsVariantParamsAndDecode(t *testing.T) {
	sys, mix, dev, std := dataRig(t)
	mix.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	base, _ := std.SoundByCode("HIT_MACE") // WF_RANDMAX 12, rows HIT_MACE, HIT_MACE10, ...
	for unit := int16(0); unit < 12; unit++ {
		sys.PostActionSound(ActionSound{Unit: unit, Code: "HIT", Pos: [3]float32{float32(unit), 0, 0}})
	}
	sys.Advance(1)
	if len(dev.Starts) == 0 {
		t.Fatal("no sound for the HIT code")
	}
	sys2, mix2, dev2, _ := dataRig(t)
	mix2.SetListener([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	const unit = 7
	sys2.PostActionSound(ActionSound{Unit: unit, Code: "HIT_MACE", Pos: [3]float32{10, 0, 0}})
	sys2.Advance(1)
	want, _ := std.SoundByID(base.ID + unit%base.WFRandMax)
	got := mix2.Slot(1)
	if got.SoundID != want.ID {
		t.Fatalf("unit %d played row %d, want %d (%s)", unit, got.SoundID, want.ID, want.SoundCode)
	}
	sp := dev2.Starts[0].Params
	if sp.RefDist != want.MinDist || sp.MaxDist != want.MaxDist || sp.Rolloff != want.Rolloff || sp.Loop != (want.LoopFlag != 0) {
		t.Fatalf("source params %+v vs row %+v", sp, want)
	}
	if len(dev2.Clips) != 1 || dev2.Clips[0].Channels != 1 || len(dev2.Clips[0].Samples) == 0 {
		t.Fatalf("uploaded clips %+v", len(dev2.Clips))
	}
}

func TestRealFootstepRowsExistForEveryTerrain(t *testing.T) {
	_, _, _, std := dataRig(t)
	for _, pre := range []string{"TS_JOAN", "TS_WALKL", "TS_RUNH"} {
		for _, suf := range []string{"WATER", "WET", "GRASS", "SNOW", "GROUND"} {
			if _, ok := std.SoundByCode(pre + "_" + suf); !ok {
				t.Errorf("footstep row %s_%s missing", pre, suf)
			}
		}
	}
}

func TestRealStageAmbientTriggerPlaysInRange(t *testing.T) {
	sys, mix, dev, _ := dataRig(t)
	root := os.Getenv("JOA_DATA_DIR")
	fsys, _ := vfs.OpenDir(root)
	trigs, err := resources.LoadStageTriggers(fsys, "map/scenario1/S1L1.stg")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, tr := range trigs {
		if tr.IsSound() && sys.AddTrigger(tr.Code, tr.Pos, tr.Radius) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("registered %d sound triggers, want 1", n)
	}
	mix.SetListener([3]float32{3868, 10147, -400}, [3]float32{1, 0, 0}, [3]float32{0, 0, 1})
	sys.Advance(1)
	if len(dev.Starts) != 1 {
		t.Fatalf("ambient trigger in range started %d sources", len(dev.Starts))
	}
}
