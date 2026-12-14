package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"joanofarc/internal/animation"
)

func TestParseActionChain(t *testing.T) {
	got := parseActionChain(" ATTACK/A, ATTACK/AA ,JUMP/ATTACK/D,IDLE,")
	want := []animation.ActionKey{
		{Position: "STAND", Movement: "ATTACK", Combo: "A"},
		{Position: "STAND", Movement: "ATTACK", Combo: "AA"},
		{Position: "JUMP", Movement: "ATTACK", Combo: "D"},
		{Position: "STAND", Movement: "IDLE"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseActionChain = %+v", got)
	}
	if got := parseActionChain(""); len(got) != 1 || got[0].Movement != "IDLE" {
		t.Fatalf("default chain = %+v", got)
	}
}

// TestActorPreviewJoanCombo boots the Mission 1 stage headless with Joan
// playing her A-AA-AAA combo: capture mode draws the skinned actor and the
// attached sword, and the interactive loop walks through the chain.
func TestActorPreviewJoanCombo(t *testing.T) {
	t.Parallel()
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 actor preview test")
	}
	capPath := filepath.Join(t.TempDir(), "joan.png")
	eng, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa.toml"),
		DataDir:    root,
		Stage:      "S1L1",
		CaptureOut: capPath,
		Width:      320,
		Height:     240,
		Headless:   true,
		Actor:      "JOAN_OF_ARC",
		Action:     "ATTACK/A,ATTACK/AA,ATTACK/AAA",
		AnimMs:     300,
	})
	if err != nil {
		t.Fatalf("Boot: %v", err)
	}
	ap := eng.preview.actor
	if ap == nil || len(ap.chain) != 3 || ap.weapon == nil {
		t.Fatalf("actor preview not loaded with chain and weapon: %+v", ap)
	}
	scene := eng.preview.stage.Scene
	if len(scene.Actors) <= len(ap.mesh.Parts) || len(ap.palette) != ap.char.Rig.Bones() {
		t.Fatalf("actors %d (mesh parts %d), palette %d", len(scene.Actors), len(ap.mesh.Parts), len(ap.palette))
	}
	eng.Close()
	if st, err := os.Stat(capPath); err != nil || st.Size() == 0 {
		t.Fatalf("capture: %v", err)
	}

	eng2, err := Boot(BootOptions{
		ConfigPath: filepath.Join(t.TempDir(), "joa2.toml"),
		DataDir:    root,
		Stage:      "S1L1",
		Width:      64,
		Height:     48,
		Headless:   true,
		FixedTick:  true,
		MaxTicks:   60, // 2 s: F_ATKA (583 ms) and the next actions follow each other
		Actor:      "JOAN_OF_ARC",
		Action:     "ATTACK/A,ATTACK/AA,ATTACK/AAA",
	})
	if err != nil {
		t.Fatalf("Boot(interactive): %v", err)
	}
	defer eng2.Close()
	if err := eng2.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if eng2.preview.actor.current == 0 && eng2.preview.actor.anim.ElapsedMs() < 583 {
		t.Fatalf("chain did not advance: action %d at %d ms", eng2.preview.actor.current, eng2.preview.actor.anim.ElapsedMs())
	}
}
