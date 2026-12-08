package engine

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"joanofarc/internal/entities"
	"joanofarc/internal/savecompat"
)

func TestLiveEntitiesSnapshotRoundTrip(t *testing.T) {
	w := entities.NewWorldEntities()
	w.NationHeader = 7
	w.UnitArrayHeader = [9]uint16{1, 2, 3, 4, 5, 6, 7, 8, 9}

	var nat entities.Nation
	nat.SubRecords[0][0] = 0x42
	nRec := w.Nations.Add(nat)
	w.Nations.Delete(w.Nations.Add(entities.Nation{}))

	var fac entities.Facility
	fac.Class = 1
	fac.ExtraKind = entities.FacilityExtraC7
	fac.Extra = bytes.Repeat([]byte{0x11}, 0xC7)
	w.Facilities.Add(fac)

	var it entities.Item
	it.Class = 1
	it.ModelPath = `item\sword.smo`
	it.Extra = bytes.Repeat([]byte{0x22}, 0x19)
	w.Items.Add(it)

	var hero entities.Unit
	hero.Recno = 1
	hero.NationID = int16(nRec)
	hero.X, hero.Y, hero.Z = 100.5, 200.25, 10.0
	hero.Heading = 180.0
	hero.HP, hero.MaxHP = 60, 60
	hero.Energy, hero.MaxEnergy = 30, 30
	hero.Equipment = entities.NewHeroEquipment()
	hero.Equipment.Containers[1].Items.Add([entities.ContainerItemRecSize]byte{0xAB})
	hero.Tail24[0].Head = make([]byte, 0x24)
	hero.Tail24[1].Head = make([]byte, 0x24)
	uRec := w.Units.Add(hero)
	w.Units.Delete(w.Units.Add(entities.Unit{}))

	snaps := ExportEntitySnapshots(w)
	natBytes, err := savecompat.MarshalNationSection(snaps.Nations)
	if err != nil {
		t.Fatal(err)
	}
	facBytes, err := savecompat.MarshalFacilitySection(snaps.Facilities)
	if err != nil {
		t.Fatal(err)
	}
	itemBytes, err := savecompat.MarshalItemSection(snaps.Items)
	if err != nil {
		t.Fatal(err)
	}
	unitBytes, err := savecompat.MarshalUnitSection(snaps.Units)
	if err != nil {
		t.Fatal(err)
	}

	// Parse back -> Import into fresh live WorldEntities -> Export -> Marshal -> byte-exact!
	snaps2 := EntitySnapshots{}
	if snaps2.Nations, err = savecompat.ParseNationSection(natBytes); err != nil {
		t.Fatal(err)
	}
	if snaps2.Facilities, err = savecompat.ParseFacilitySection(facBytes, nil); err != nil {
		t.Fatal(err)
	}
	if snaps2.Items, err = savecompat.ParseItemSection(itemBytes, nil); err != nil {
		t.Fatal(err)
	}
	if snaps2.Units, err = savecompat.ParseUnitSection(unitBytes, nil); err != nil {
		t.Fatal(err)
	}

	w2 := ImportEntitySnapshots(snaps2)
	gotHero, ok := w2.Units.Get(uRec)
	if !ok || gotHero.HP != 60 || gotHero.X != 100.5 || gotHero.Equipment == nil ||
		gotHero.Equipment.Containers[1].Items.LiveCount() != 1 {
		t.Fatalf("imported hero mismatch: ok=%v hero=%+v", ok, gotHero)
	}
	if gotFl := w2.Units.FreeList(); len(gotFl) != 1 || gotFl[0].Recno != 2 || gotFl[0].Poison != entities.FreeListPoison {
		t.Fatalf("imported unit free list = %+v", gotFl)
	}

	snaps3 := ExportEntitySnapshots(w2)
	unitBytes2, err := savecompat.MarshalUnitSection(snaps3.Units)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(unitBytes, unitBytes2) {
		t.Fatalf("live entity round-trip altered section 13 bytes")
	}
}

// TestRetailSAVThroughLiveEntities verifies T1 M6 end-to-end:
// retail .SAV -> savecompat DTOs -> live entities.WorldEntities -> savecompat DTOs -> .SAV
// produces byte-identical output on all sample saves. Skips without JOA_DATA_DIR.
func TestRetailSAVThroughLiveEntities(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set; skipping T1 live-entity .SAV round-trip")
	}

	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := strings.ToLower(d.Name())
			if p != root && (n == "src" || n == "re") && filepath.Dir(p) == root {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".sav") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skip("no .SAV files found in JOA_DATA_DIR")
	}

	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		sf, err := savecompat.ParseSAV(raw, savecompat.ParseOptions{})
		if err != nil {
			t.Errorf("%s: ParseSAV: %v", filepath.Base(p), err)
			continue
		}

		// Round-trip all 4 entity sections through live entities.WorldEntities!
		live := ImportEntitySnapshots(EntitySnapshots{
			Nations:    sf.Sections[6].Nations,
			Facilities: sf.Sections[8].Facilities,
			Items:      sf.Sections[9].Items,
			Units:      sf.Sections[12].Units,
		})
		reExported := ExportEntitySnapshots(live)

		sf.Sections[6].Raw, sf.Sections[6].Nations = nil, reExported.Nations
		sf.Sections[8].Raw, sf.Sections[8].Facilities = nil, reExported.Facilities
		sf.Sections[9].Raw, sf.Sections[9].Items = nil, reExported.Items
		sf.Sections[12].Raw, sf.Sections[12].Units = nil, reExported.Units

		out, err := savecompat.MarshalSAV(sf)
		if err != nil {
			t.Errorf("%s: MarshalSAV: %v", filepath.Base(p), err)
			continue
		}
		if !bytes.Equal(out, raw) {
			t.Errorf("%s: live-entity round-trip differs (%d vs %d bytes)", filepath.Base(p), len(out), len(raw))
			continue
		}
		t.Logf("%s: byte-exact live-entity round-trip OK (live units=%d, items=%d, facilities=%d, nations=%d)",
			filepath.Base(p), live.Units.LiveCount(), live.Items.LiveCount(), live.Facilities.LiveCount(), live.Nations.LiveCount())
	}
}
