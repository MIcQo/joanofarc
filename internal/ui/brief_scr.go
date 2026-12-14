package ui

import (
	"strconv"
	"strings"
)

// Territory picture atlases of the objective menu [C: dq + dis 0x71EFC0,
// 0x633500, 0x60A4B0, 0x7C07B0]. The menu resource load 0x71EFC0 (from the
// menu opener 0x7226A0) loads one S<n>_SCR texture into the texture manager
// 0xA403A0 by the mission number DAT_00A58FA7: mission 1 S1_SCR, 2 S3_SCR,
// 3 S2_SCR, 4..8 S4_SCR..S8_SCR, none for any other mission. The textures are
// the atlases of the OBJMENU territory pictures (INTERFAC.SET rows s1_1 ...
// with texture s1_scr ...), named by a territory's ScrName. The sprite draw
// 0x633500 only finds a texture (0x60A4B0, case-insensitive name compare
// 0x7C07B0) and draws nothing when it is not loaded, so a picture shows only
// when its atlas is the mission's. Missions 2 and 3 load the atlas of their
// worlds (scenario3 / scenario2); mission 6 (scenario5 world, S5_ pictures)
// and mission 8 (scenario6 world, S6_ pictures; S8_SCR does not ship) show
// none.

// BriefScrAtlas is the S<n>_SCR texture 0x71EFC0 loads for a mission ("" for
// none).
func BriefScrAtlas(mission int) string {
	switch mission {
	case 2:
		return "S3_SCR"
	case 3:
		return "S2_SCR"
	case 1, 4, 5, 6, 7, 8:
		return "S" + strconv.Itoa(mission) + "_SCR"
	}
	return ""
}

// BriefScrPic is pic when its OBJMENU sprite's texture is the atlas the
// mission's menu loaded, else "" (the draw 0x633500 skips it).
func BriefScrPic(a Assets, mission int, pic string) string {
	atlas := BriefScrAtlas(mission)
	if pic == "" || atlas == "" {
		return ""
	}
	r, ok := a.Sprite(TableObjMenu, pic)
	if !ok || !strings.EqualFold(r.Texture, atlas) {
		return ""
	}
	return pic
}
