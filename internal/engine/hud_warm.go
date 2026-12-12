package engine

import (
	"strings"

	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// hudWarmTables are the INTERFAC.SET tables the in-mission HUD draws from at
// some point of a mission: the main HUD and minimap icons (first frame), the
// MESSAGE portraits and icons (first dialog or log line) and the minimap ping
// rings ("MINI_MP", ui/minimap_draw.go: first territory ping, about a minute
// into mission 1).
var hudWarmTables = []string{"MAINGAME", "MAPICON", ui.TableMessage, "MINI_MP"}

// warmHUDText decodes, at load, the fonts and atlases the HUD would otherwise
// read from disk on first use, mid-mission: a cold read of one atlas measured
// 70-200 ms (the first dialog line, the first minimap ping).
func warmHUDText(a *resources.UIAssets) {
	if a == nil {
		return
	}
	for _, f := range []string{ui.FontDialog, ui.FontLogPage, ui.FontSMS} {
		_, _ = a.Font(f)
	}
	if a.Interfac == nil {
		return
	}
	seen := map[string]bool{}
	for _, table := range hudWarmTables {
		for _, row := range a.Interfac.SpriteTables[strings.ToUpper(table)] {
			if t := strings.ToLower(strings.TrimSpace(row.Texture)); t != "" && !seen[t] {
				seen[t] = true
				_, _ = a.Atlas(strings.TrimSpace(row.Texture))
			}
		}
	}
}
