package ui

import (
	"strings"
	"testing"

	"joanofarc/internal/resources"
)

// 0x71EFC0's switch: missions 2 and 3 swap their atlases, 9 has none.
func TestBriefScrAtlas(t *testing.T) {
	want := map[int]string{0: "", 1: "S1_SCR", 2: "S3_SCR", 3: "S2_SCR", 4: "S4_SCR", 5: "S5_SCR",
		6: "S6_SCR", 7: "S7_SCR", 8: "S8_SCR", 9: ""}
	for m, w := range want {
		if got := BriefScrAtlas(m); got != w {
			t.Errorf("mission %d: %q, want %q", m, got, w)
		}
	}
}

// A picture draws only when its sprite's texture is the loaded atlas
// (case-insensitive), and the townships hover panel follows the gate.
func TestBriefScrPicGate(t *testing.T) {
	f := newFake()
	f.sprites[strings.ToUpper(TableObjMenu+"/S5_1")] = resources.SpriteRow{Bitmap: "S5_1", Texture: "s5_scr", Width: 200, Height: 120}
	if got := BriefScrPic(f, 5, "S5_1"); got != "S5_1" {
		t.Fatalf("mission 5: %q", got)
	}
	for _, m := range []int{6, 9, 0} {
		if got := BriefScrPic(f, m, "S5_1"); got != "" {
			t.Errorf("mission %d: %q, want none", m, got)
		}
	}
	if got := BriefScrPic(f, 5, "nope"); got != "" {
		t.Errorf("unknown sprite: %q", got)
	}
	if got := BriefScrPic(f, 5, ""); got != "" {
		t.Errorf("empty: %q", got)
	}
}

// Shipped data: each mission's world pictures against its atlas.
func TestBriefScrPicReal(t *testing.T) {
	a := realAssets(t)
	cases := []struct {
		mission int
		pic     string
		shown   bool
	}{
		{1, "s1_1", true}, {2, "s3_1", true}, {2, "s2_1", false}, {3, "s2_2", true},
		{4, "s4_10", true}, {5, "S5_19", true}, {6, "S5_1", false}, {7, "s7_13", true}, {8, "s6_1", false},
	}
	for _, c := range cases {
		if got := BriefScrPic(a, c.mission, c.pic) != ""; got != c.shown {
			t.Errorf("mission %d %s: shown %v, want %v", c.mission, c.pic, got, c.shown)
		}
	}
}
