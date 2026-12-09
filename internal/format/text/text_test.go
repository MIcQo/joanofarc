package text

import (
	"testing"
)

func TestParseGameplay(t *testing.T) {
	input := "// Header comment\r\n" +
		"{UNIT}\r\n" +
		"[DEF_RAT]0.3   // older default 0.5\r\n" +
		"[DEX_DAM]1.5\r\n" +
		"{CRITICAL}\r\n" +
		"[CRIT_1]10\r\n" +
		"{CRITICAL}\r\n" +
		"[CRIT_2]20\r\n"

	doc, err := ParseGameplay([]byte(input))
	if err != nil {
		t.Fatalf("ParseGameplay: %v", err)
	}
	if len(doc.Sections) != 3 {
		t.Fatalf("len(Sections) = %d, want 3 (duplicate section names preserved)", len(doc.Sections))
	}
	if len(doc.Entries) != 4 {
		t.Fatalf("len(Entries) = %d, want 4", len(doc.Entries))
	}

	e, ok := doc.Lookup("DEF_RAT")
	if !ok || e.Value != "0.3" || e.Section != "UNIT" {
		t.Fatalf("DEF_RAT = %+v (ok=%v), want value 0.3 in UNIT", e, ok)
	}
	e2, ok := doc.LookupInSection("CRITICAL", "CRIT_2")
	if !ok || e2.Value != "20" {
		t.Fatalf("CRITICAL/CRIT_2 = %+v (ok=%v), want 20", e2, ok)
	}
}

func TestParseGameplayErrors(t *testing.T) {
	for _, bad := range []string{"{UNCLOSED", "[NO_END 12", "GARBAGE"} {
		if _, err := ParseGameplay([]byte(bad)); err == nil {
			t.Errorf("ParseGameplay(%q) unexpectedly succeeded", bad)
		}
	}
}

func TestParseCreateBlocks(t *testing.T) {
	input := "CreateGrid\r\n" +
		"{\r\n" +
		"\tX:8;\r\n" +
		"\tY:8;\r\n" +
		"}\r\n" +
		"CreatePlace {\r\n" +
		"TerritroyAreaX:128;\r\n" +
		"Name:Orl\xe9ans;\r\n" +
		"ENTRANCE_END;\r\n" +
		"}\r\n"

	blocks, err := ParseCreateBlocks([]byte(input))
	if err != nil {
		t.Fatalf("ParseCreateBlocks: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("len(blocks) = %d, want 2", len(blocks))
	}
	if blocks[0].Kind != "CreateGrid" {
		t.Fatalf("block 0 kind = %q", blocks[0].Kind)
	}
	if x, ok := blocks[0].Get("X"); !ok || x != "8" {
		t.Fatalf("CreateGrid.X = %q (ok=%v)", x, ok)
	}

	b1 := blocks[1]
	if b1.Kind != "CreatePlace" {
		t.Fatalf("block 1 kind = %q", b1.Kind)
	}
	if v, ok := b1.Get("TerritroyAreaX"); !ok || v != "128" {
		t.Fatalf("TerritroyAreaX = %q (ok=%v)", v, ok)
	}
	if v, ok := b1.Get("Name"); !ok || v != "Orléans" {
		t.Fatalf("Name = %q (ok=%v), want Windows-1252 decoded Orléans", v, ok)
	}
	last := b1.Items[len(b1.Items)-1]
	if !last.Marker || last.Key != "ENTRANCE_END" {
		t.Fatalf("last item = %+v, want bare marker ENTRANCE_END", last)
	}
}

func TestParseKeyValue(t *testing.T) {
	input := "VERSION 1.0\r\n" +
		"Code\t:\tJOAN_ATK\r\n" +
		"StartTime : 120 // ms\r\n" +
		"EndTime : 340\r\n" +
		"END\r\n"

	doc, err := ParseKeyValue([]byte(input))
	if err != nil {
		t.Fatalf("ParseKeyValue: %v", err)
	}
	if doc.Version != "1.0" {
		t.Fatalf("Version = %q, want 1.0", doc.Version)
	}
	if !doc.HasEnd {
		t.Fatalf("expected HasEnd=true")
	}
	if v, ok := doc.Get("starttime"); !ok || v != "120" {
		t.Fatalf("StartTime = %q (ok=%v), want 120", v, ok)
	}
}

func TestParseDialogueAndHelpAndTXR(t *testing.T) {
	// Dialogue *EX.res with Windows-1252 bytes: 0xE9 = é, 0x92 = ’
	dlgInput := "[0001N]\r\n" +
		"For Orl\xe9ans!\r\n" +
		"Joan\x92s banner rises.\r\n" +
		"~\r\n"
	entries, err := ParseDialogue([]byte(dlgInput))
	if err != nil {
		t.Fatalf("ParseDialogue: %v", err)
	}
	if len(entries) != 1 || entries[0].ID != "0001N" {
		t.Fatalf("entries = %+v", entries)
	}
	wantText := "For Orléans!\nJoan’s banner rises."
	if entries[0].Text != wantText {
		t.Fatalf("Text = %q, want %q", entries[0].Text, wantText)
	}

	helpInput := "H_COMBAT\r\n" +
		"Combat Basics\r\n" +
		"Press A to strike.\r\n" +
		"~\r\n"
	helps, err := ParseHelp([]byte(helpInput))
	if err != nil {
		t.Fatalf("ParseHelp: %v", err)
	}
	if len(helps) != 1 || helps[0].Code != "H_COMBAT" || helps[0].Title != "Combat Basics" || helps[0].Text != "Press A to strike." {
		t.Fatalf("helps = %+v", helps)
	}

	txrInput := "2\r\n2\r\nOK|2\r\nCANCEL|6\r\n"
	txr, err := ParseTXR([]byte(txrInput))
	if err != nil {
		t.Fatalf("ParseTXR: %v", err)
	}
	if txr.Count != 2 || len(txr.Entries) != 2 || txr.Entries[1].Key != "CANCEL" || txr.Entries[1].Length != 6 {
		t.Fatalf("txr = %+v", txr)
	}
}

func FuzzParsers(f *testing.F) {
	f.Add([]byte("{UNIT}\n[DEF_RAT]0.3\n"))
	f.Add([]byte("CreateGrid {\n X:8;\n}\n"))
	f.Add([]byte("VERSION 1.0\nCode : X\nEND\n"))
	f.Add([]byte("[0001N]\nHello\n~\n"))
	f.Add([]byte("ParticleSystem \" a \" 1.00\n{\n Position = XYZ(0,0,random(1,2))\n}\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseGameplay(data)
		_, _ = ParseCreateBlocks(data)
		_, _ = ParseKeyValue(data)
		_, _ = ParseDialogue(data)
		_, _ = ParseHelp(data)
		_, _ = ParseTXR(data)
		_, _ = ParseParticleSystem(data)
	})
}

func TestParseKeyValueLenient(t *testing.T) {
	in := []byte("VERSION 1.0\r\nCode : ENGLISH_SPY\r\nCFileName\t: \r\nNone\r\nName : Spy\r\nEND\r\n")
	if _, err := ParseKeyValue(in); err == nil {
		t.Fatal("strict parser accepted a line without a colon")
	}
	doc, err := ParseKeyValueLenient(in)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := doc.Get("CFileName"); v != "" || len(doc.Pairs) != 3 || len(doc.Skipped) != 1 || doc.Skipped[0].Value != "None" || doc.Skipped[0].Line != 4 {
		t.Fatalf("doc = %+v", doc)
	}
}
