package ui

import "testing"

// The objectives-page panel art of 0x732C70 lives in the OBJMENU table.
func TestBriefPanelSpritesReal(t *testing.T) {
	a := realAssets(t)
	for _, n := range []string{"SCR_FHBG", "fc_pend", "fc_pass", "fc_fail"} {
		if _, ok := a.Sprite(TableObjMenu, n); !ok {
			t.Errorf("OBJMENU %s missing", n)
		}
	}
}

// Territory ScrName pictures (s<n>_<m>) are OBJMENU sprites too (the same
// table pointer DAT_00A57F00 as fc_pend).
func TestBriefPlacePictureReal(t *testing.T) {
	a := realAssets(t)
	for _, n := range []string{"s1_1", "s4_10"} {
		if _, ok := a.Sprite(TableObjMenu, n); !ok {
			t.Errorf("OBJMENU %s missing", n)
		}
	}
}

// The siege page art (0x738E30, 0x73B770, 0x739540) resolves in the shipped
// OBJMENU / DEBRIEF tables.
func TestSiegeSpritesReal(t *testing.T) {
	a := realAssets(t)
	for _, n := range append(siegeRowSprite[:], "att_r", "att_y", "att_b", "linf") {
		if _, ok := a.Sprite(TableObjMenu, n); !ok {
			t.Errorf("OBJMENU %s missing", n)
		}
	}
	for _, n := range []string{"sm_f", "sm_fh", "frame", "fancybar", "goldbar"} {
		if _, ok := a.Sprite(TableDebrief, n); !ok {
			t.Errorf("DEBRIEF %s missing", n)
		}
	}
	for _, f := range []string{FontSiegeText, FontSiegeLabel} {
		if fn, err := a.Font(f); err != nil || fn == nil {
			t.Errorf("font %s: %v", f, err)
		}
	}
}
