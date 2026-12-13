package animation

import (
	"testing"

	"joanofarc/internal/resources"
)

// 0x5B5E40 material tracks (i65 3): white base for every material, colour and
// alpha lerped at the bones' clip time, each channel through ColourByte; an
// alpha track switches the material to blending.
func TestAnimatorMaterialColours(t *testing.T) {
	lib := testLibrary("lib", []string{"Bip01", "Bip01 Spine", "Bip01 R Hand"})
	lib.Materials = []resources.AM2Material{
		{Colour: []resources.AM2ColourKey{{T: 0, R: 0, G: 1, B: 0.5}, {T: 1000, R: 1, G: 0, B: 0.5}}},
		{Alpha: []resources.AM2AlphaKey{{T: 0, A: 0.2}}},
		{},
	}
	an := NewAnimator(NewRig(lib.Skeleton, 3))
	if an.MaterialColours(nil) != nil {
		t.Fatal("colours before any clip plays")
	}
	idle, _ := lib.Clip("f_idle")
	an.Play(lib, idle, PlayOptions{Loop: true})
	an.Advance(250)
	got := an.MaterialColours(nil)
	tm := idle.StartMs + an.LocalMs()
	want0 := MaterialColour{R: ColourByte(tm / 1000), G: ColourByte(1 - tm/1000), B: ColourByte(0.5), A: 255}
	if len(got) != 3 || got[0] != want0 {
		t.Fatalf("material 0 = %+v, want %+v (t %v)", got, want0, tm)
	}
	if got[1] != (MaterialColour{R: 255, G: 255, B: 255, A: ColourByte(0.2), Blend: true}) {
		t.Fatalf("material 1 = %+v", got[1])
	}
	if got[2] != (MaterialColour{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("material 2 = %+v, want white", got[2])
	}
}
