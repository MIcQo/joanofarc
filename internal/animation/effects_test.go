package animation

import "testing"

func TestEffectsForClip(t *testing.T) {
	fx := []EffectDef{{Time: 50, Script: "a"}, {Time: 100.9, Ref: 3, Script: "b"}, {Time: 200, Ref: -1, Script: "c"}, {Time: 900, Script: "d"}}
	got := EffectsForClip(fx, 100, 466.67)
	if len(got) != 2 || got[0].Script != "b" || got[0].DelayMs != 0 || got[0].ExpiresMs != 5000 || got[0].Bone != 3 || got[1].DelayMs != 100 || got[1].Bone != -1 {
		t.Fatalf("%+v", got)
	}
}

func TestColourByte(t *testing.T) {
	if ColourByte(1) != 255 || ColourByte(0.5) != 127 || ColourByte(0) != 0 || ColourByte(0.999) != 254 {
		t.Fatal("ColourByte")
	}
}
