package ui

import (
	"strings"
	"testing"
)

func testWorkshop(mode int) *WorkshopModel {
	rows := []WorkshopRow{
		{Code: "CANNON", Name: "Cannon", Gold: 1500, Resource: 1600, Ranged: true, Attack: 75, Defense: 10, Mobility: 3, Built: 2},
		{Code: "TREBUCHET", Name: "Trebuchet", Gold: 2000, Resource: 900, Ranged: true, Attack: 40, Defense: 30, Mobility: 1},
	}
	return NewWorkshop(mode, "Workshop of Paris", 4000, 12, rows)
}

// TestWorkshopRules: mode 0 charges Gold (+0x161), modes 1 and 2 Resource
// (+0x165); the budget and the 12 slots (built + wanted) refuse an add.
func TestWorkshopRules(t *testing.T) {
	m := testWorkshop(0)
	if m.Total != 2 || !m.Add(0) || !m.Add(0) || m.Add(0) || m.Pending != 3000 {
		t.Fatalf("gold budget: total %d pending %d", m.Total, m.Pending)
	}
	if !m.Remove(0) || m.Remove(1) || m.Pending != 1500 || m.Total != 3 {
		t.Fatalf("remove: pending %d total %d", m.Pending, m.Total)
	}
	for _, mode := range []int{1, 2} {
		w := testWorkshop(mode)
		if w.Cost(1) != 900 || !w.Add(1) || w.Pending != 900 {
			t.Fatalf("mode %d uses the resource cost: %d", mode, w.Pending)
		}
	}
	w := testWorkshop(2)
	w.Budget = 1 << 30
	for w.Add(1) {
	}
	if w.Total != 12 || w.Rows[1].Wanted != 10 {
		t.Fatalf("slot cap: total %d wanted %d", w.Total, w.Rows[1].Wanted)
	}
	if fmtWanted := w.Wanted(); fmtWanted[0] != 0 || fmtWanted[1] != 10 {
		t.Fatalf("wanted %v", fmtWanted)
	}
}

// TestWorkshopButtons: the hovered row's arrows rest 76 px right; the help
// popup replaces every button with its CLOSE.
func TestWorkshopButtons(t *testing.T) {
	a := newFake()
	m := testWorkshop(0)
	if FacHoverRow(2, 560, 150) != 0 || FacHoverRow(2, 700, 150) != -1 || FacHoverRow(2, 100, 250) != 1 {
		t.Fatal("hover rows")
	}
	m.HoverRow = 0
	id, _ := HitButton(WorkshopButtons(a, Default, m), 570, 130)
	if r, add, ok := FacRowArrow(id); !ok || r != 0 || !add {
		t.Fatalf("add arrow of the hovered row: %q", id)
	}
	id, _ = HitButton(WorkshopButtons(a, Default, m), 493, 260)
	if r, add, ok := FacRowArrow(id); !ok || r != 1 || add {
		t.Fatalf("remove arrow of row 1: %q", id)
	}
	for _, c := range []struct {
		x, y float32
		id   string
	}{{660, 710, FacOK}, {820, 710, FacCancel}, {40, 710, FacHelp}} {
		if id, _ := HitButton(WorkshopButtons(a, Default, m), c.x, c.y); id != c.id {
			t.Errorf("(%v,%v) = %q want %q", c.x, c.y, id, c.id)
		}
	}
	m.Help = WorkshopHelpPopup(a, "text")
	bs := WorkshopButtons(a, Default, m)
	if len(bs) != 1 || bs[0].ID != PopupThird {
		t.Fatalf("help popup buttons %+v", bs)
	}
}

func TestBarrackRules(t *testing.T) {
	rows := []BarrackRow{{Code: "FRENCH_LIGHT_INFANTRY", Name: "Light", Gold: 50}, {Code: "FRENCH_ARCHER", Name: "Archer", Gold: 80, Ranged: true}}
	m := NewBarrack("Orleans", 3, 200, rows, true, "Joan", [6]int{2, 0, 0, 0, 1, 0}, 4)
	if m.Cap != 3 || m.Total != 3 || !m.Add(0) || m.Add(0) {
		t.Fatalf("team cap: total %d", m.Total)
	}
	m.TeamMax = 20
	if !m.Add(1) || m.Add(1) || m.Pending != 130 { // 200 gold: 50 + 80 + 80 > 200
		t.Fatalf("gold: pending %d", m.Pending)
	}
	if !m.Remove(1) || m.Remove(1) || m.Wanted[4] != 0 || m.Cap != 2 || m.Count != 1 {
		t.Fatalf("remove: %+v", m)
	}
	n := NewBarrack("", 50, 1000, rows, false, "", [6]int{}, 0)
	if n.Cap != 20 || n.TeamMax != 20 || n.Total != 0 {
		t.Fatalf("no leader: cap %d max %d", n.Cap, n.TeamMax)
	}
	z := NewBarrack("", 0, 1000, rows, false, "", [6]int{}, 0)
	if z.Add(0) {
		t.Fatal("no citizen left")
	}
}

func TestRealWorkshopBarrackArmory(t *testing.T) {
	a := realAssets(t)
	for _, mode := range []int{0, 2} {
		m := testWorkshop(mode)
		m.Add(1)
		m.HoverRow, m.Hover = 1, FacOK
		l := BuildWorkshop(a, Default, m)
		checkResolved(t, a, l)
		name := "workshop_mode" + itoa(mode)
		dump(t, a, name, l)
		golden(t, name, l.String())
		s := l.String()
		word := map[int]string{0: "GOLD", 2: "WOOD"}[mode]
		for _, want := range []string{"Cannon (", word, "TOTAL SIEGE WEAPONS", "n_cn", "r_tb", "l_cn", "aw_r_ot", "b_ov", "BUILD"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	m := testWorkshop(1)
	m.Help = WorkshopHelpPopup(a, desText(t, "workshop_resource_help.txt"))
	l := BuildWorkshop(a, Default, m)
	checkResolved(t, a, l)
	golden(t, "workshop_help", l.String())

	rows := []BarrackRow{{Code: "FRENCH_LIGHT_INFANTRY", Name: "Light Infantry", Gold: 50, Strength: 10, Dex: 5, Defense: 8},
		{Code: "FRENCH_CROSSBOW_MAN", Name: "Crossbowman", Gold: 90, Ranged: true, Strength: 6, Dex: 12, Defense: 4}}
	b := NewBarrack("Orleans", 30, 500, rows, true, "Joan of Arc", [6]int{3, 0, 0, 0, 0, 1}, 12)
	b.Add(1)
	bl := BuildBarrack(a, Default, b)
	checkResolved(t, a, bl)
	dump(t, a, "barrack", bl)
	golden(t, "barrack", bl.String())
	for _, want := range []string{"RECRUIT", "POPULATION 30", "TOTAL UNITS (MAX: 12", "c_linf", "n_cross", "citizen", "fcross"} {
		if !strings.Contains(bl.String(), want) {
			t.Errorf("barrack lacks %q", want)
		}
	}

	ar := &ArmoryModel{Name: "Badelaire", Desc: "A blade.", Effect: "Level: 3\nBase Damage +30%"}
	al := BuildArmory(a, Default, ar)
	checkResolved(t, a, al)
	dump(t, a, "armory", al)
	golden(t, "armory", al.String())
	if !strings.Contains(al.String(), "YOU HAVE ACQUIRED THE") || !strings.Contains(al.String(), "BACK TO MISSION") {
		t.Error("armory texts")
	}
}
