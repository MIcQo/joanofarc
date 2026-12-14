package engine

import (
	"testing"

	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/ui"
)

func TestKillPanelModel(t *testing.T) {
	ws := &gscript.WorldState{}
	if m := killPanelModel(ws); m.Slots[0].Open || m.Slots[1].Open {
		t.Fatal("closed interface produced open slots")
	}
	ws.KillIface = [2]int{1 + ui.KillTimer, 1 + ui.KillGold}
	ws.KillLimit, ws.KillLimit2 = 300, 8
	ws.CountTime[0] = 61_000
	ws.GoldCratesGot = 3
	ws.CitizenKilled, ws.CitizenSaved = 7, 9
	ws.Misc.FCitizenKilled, ws.Misc.HouseBurnt = 4, 5
	m := killPanelModel(ws)
	if got := ui.KillText(m.Slots[0]); got != "3:59" {
		t.Errorf("timer slot: %q", got)
	}
	if got := ui.KillText(m.Slots[1]); got != "3/8" {
		t.Errorf("gold slot: %q", got)
	}
	for typ, want := range map[int]string{ui.KillCitizens: "7/300", ui.KillFemaleCitizens: "4/300", ui.KillHouses: "5/300", ui.KillSaved: "9/300"} {
		ws.KillIface[0] = 1 + typ
		if got := ui.KillText(killPanelModel(ws).Slots[0]); got != want {
			t.Errorf("type %d: %q, want %q", typ, got, want)
		}
	}
	ws.Cut.Active = true
	if !killPanelModel(ws).Cut {
		t.Error("cut scene flag not passed")
	}
}
