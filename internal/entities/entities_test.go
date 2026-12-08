package entities

import (
	"math/rand"
	"reflect"
	"testing"

	"joanofarc/internal/resources"
)

// TestSlotArrayLIFOAndMission1Sequence verifies S01 §2 and S12 §3.2a:
// 1-based recno, LIFO reuse order, zeroed deleted slots, 0xEEEEEEEE filler.
func TestSlotArrayLIFOAndMission1Sequence(t *testing.T) {
	sa := NewSlotArray[int](6)
	for i := 1; i <= 6; i++ {
		if r := sa.Add(i * 100); r != int32(i) {
			t.Fatalf("Add #%d = recno %d, want %d", i, r, i)
		}
	}

	// Delete in exact order observed in Mission 1 section 12 (S12 §3.2a): 1, 5, 2, 3, 6, 4.
	delOrder := []int32{1, 5, 2, 3, 6, 4}
	for _, r := range delOrder {
		if !sa.Delete(r) {
			t.Fatalf("Delete(%d) = false", r)
		}
	}
	if sa.Slots() != 6 || sa.LiveCount() != 0 {
		t.Fatalf("Slots=%d Live=%d, want 6/0", sa.Slots(), sa.LiveCount())
	}

	// Verify free list matches bottom-to-top order with 0xEEEEEEEE poison.
	fl := sa.FreeList()
	if len(fl) != len(delOrder) {
		t.Fatalf("len(FreeList) = %d, want %d", len(fl), len(delOrder))
	}
	for i, wantRecno := range delOrder {
		if fl[i].Recno != wantRecno || fl[i].Poison != FreeListPoison {
			t.Fatalf("freeList[%d] = %+v, want {%d, 0x%X}", i, fl[i], wantRecno, FreeListPoison)
		}
	}

	// Verify deleted slots were zeroed.
	entries, _ := sa.Snapshot()
	for i, e := range entries {
		if e.Live || e.Value != 0 {
			t.Fatalf("slot %d after delete = %+v, want zeroed dead slot", i+1, e)
		}
	}

	// Next adds must pop LIFO: 4, 6, 3, 2, 5, 1, then append 7.
	wantAdd := []int32{4, 6, 3, 2, 5, 1, 7}
	for _, want := range wantAdd {
		if got := sa.Add(999); got != want {
			t.Fatalf("LIFO Add = %d, want %d", got, want)
		}
	}
}

// TestSlotArrayRandomizedProperty verifies M6 acceptance:
// randomized create/delete sequences match the documented DynArrayB LIFO model
// over thousands of operations.
func TestSlotArrayRandomizedProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(1429))
	sa := NewSlotArray[[4]byte](0)

	// Reference model of ilib\dynarrb.cpp.
	var refSlots [][4]byte
	var refLive []bool
	var refStack []int32

	for step := 0; step < 5000; step++ {
		if len(refSlots) == 0 || rng.Intn(100) < 55 {
			var payload [4]byte
			payload[0] = byte(step)
			payload[1] = byte(step >> 8)
			gotRec := sa.Add(payload)

			var wantRec int32
			if len(refStack) > 0 {
				wantRec = refStack[len(refStack)-1]
				refStack = refStack[:len(refStack)-1]
				refSlots[wantRec-1] = payload
				refLive[wantRec-1] = true
			} else {
				refSlots = append(refSlots, payload)
				refLive = append(refLive, true)
				wantRec = int32(len(refSlots))
			}
			if gotRec != wantRec {
				t.Fatalf("step %d: Add() = %d, want %d", step, gotRec, wantRec)
			}
		} else {
			recno := int32(rng.Intn(len(refSlots)) + 1)
			gotOK := sa.Delete(recno)
			wantOK := refLive[recno-1]
			if wantOK {
				refLive[recno-1] = false
				refSlots[recno-1] = [4]byte{}
				refStack = append(refStack, recno)
			}
			if gotOK != wantOK {
				t.Fatalf("step %d: Delete(%d) = %v, want %v", step, recno, gotOK, wantOK)
			}
		}

		// Periodically check full state equivalence including exact LIFO free list.
		if step%100 == 0 {
			fl := sa.FreeList()
			if len(fl) != len(refStack) {
				t.Fatalf("step %d: freeList len %d != %d", step, len(fl), len(refStack))
			}
			for i, want := range refStack {
				if fl[i].Recno != want || fl[i].Poison != FreeListPoison {
					t.Fatalf("step %d: freeList[%d] = %+v, want {%d, 0xEEEEEEEE}", step, i, fl[i], want)
				}
			}
			entries, _ := sa.Snapshot()
			if len(entries) != len(refSlots) {
				t.Fatalf("step %d: slots %d != %d", step, len(entries), len(refSlots))
			}
			for i := range entries {
				if entries[i].Live != refLive[i] || entries[i].Value != refSlots[i] {
					t.Fatalf("step %d slot %d mismatch: got %+v want (%v, %v)", step, i+1, entries[i], refLive[i], refSlots[i])
				}
			}
		}
	}

	// Verify RestoreSlotArray round-trips the final state identically.
	entries, fl := sa.Snapshot()
	restored := RestoreSlotArray(entries, fl)
	e2, fl2 := restored.Snapshot()
	if !reflect.DeepEqual(e2, entries) || !reflect.DeepEqual(fl2, fl) {
		t.Fatalf("RestoreSlotArray mismatch")
	}
}

func TestUnitShadowSyncPreservesUnknownBytes(t *testing.T) {
	var u Unit
	// Fill unknown/shadow bytes with a recognizable pattern.
	for i := range u.Raw {
		u.Raw[i] = 0xA5
	}
	u.Recno = 135
	u.NationID = 1
	u.X, u.Y, u.Z = 8951.0, 8697.0, 2.0
	u.AnimPhase = 4.54
	u.Heading = 260.0
	u.AIType = 1
	u.Timestamps = [4]uint32{1000, 2000, 3000, 4000}
	u.StateFlag = 7
	u.XP = 1500
	u.HP, u.MaxHP, u.BaseMaxHP = 60, 60, 60
	u.Energy, u.MaxEnergy = 30, 30
	u.Defense, u.Leadership, u.ArmorLevel, u.Morale = 12, 15, 2, 50
	u.CritFlag = 1
	u.CritCount, u.CritKills = 3, 2
	u.InvincibilityTimer = 6000
	u.ClimbIdleTimestamp = 12345
	u.ActionID = 0x1C
	u.AIAttackChance = 50

	u.SyncToRaw()

	// Unknown bytes outside typed fields must remain untouched.
	if u.Raw[0x004] != 0xA5 || u.Raw[0x400] != 0xA5 || u.Raw[0x431] != 0xA5 {
		t.Fatalf("SyncToRaw clobbered unknown shadow bytes")
	}

	var u2 Unit
	u2.Raw = u.Raw
	u2.SyncFromRaw()
	if u2.Recno != 135 || u2.NationID != 1 || u2.X != 8951.0 || u2.Y != 8697.0 || u2.Heading != 260.0 ||
		u2.HP != 60 || u2.Energy != 30 || u2.XP != 1500 || u2.Defense != 12 || u2.Leadership != 15 ||
		u2.ArmorLevel != 2 || u2.Morale != 50 || u2.CritFlag != 1 || u2.CritCount != 3 || u2.CritKills != 2 ||
		u2.InvincibilityTimer != 6000 || u2.ActionID != 0x1C || u2.AIAttackChance != 50 {
		t.Fatalf("SyncFromRaw field mismatch: %+v", u2)
	}
}

func TestHeroEquipmentContainerDimensions(t *testing.T) {
	eq := NewHeroEquipment()
	want := [3]ContainerDim{
		{Rows: 1, CellSize: 4, Cols: 1},
		{Rows: 1, CellSize: 6, Cols: 8},
		{Rows: 1, CellSize: 6, Cols: 4},
	}
	for i, w := range want {
		c := eq.Containers[i]
		if c == nil || c.Dim != w || len(c.Cells) != w.CellCount() || len(c.Cells[0]) != w.CellSize {
			t.Fatalf("container %d = %+v, want dim %+v", i, c, w)
		}
	}
}

func TestEnhancerCombineRulesS06(t *testing.T) {
	if got := EnhancerValue(20, 10, 3, 1); got != 40 {
		t.Fatalf("EnhancerValue = %d, want 40", got)
	}
	totals := CombineEnhancerBonuses([]EnhancerBonus{
		{Effect: EffectStrength, Value: 10},
		{Effect: EffectStrength, Value: 5},           // add: 15
		{Effect: EffectWeaponDamage, Value: 20},      // compound: 20
		{Effect: EffectWeaponDamage, Value: 10},      // compound: 20 + 120*10/100 = 32
		{Effect: EffectReduceMeleeDamage, Value: 20}, // diminishing: 20
		{Effect: EffectReduceMeleeDamage, Value: 25}, // diminishing: 20 + 80*25/100 = 40
		{Effect: EffectMoraleBase, Value: 25},        // max: 25
		{Effect: EffectMoraleBase, Value: 15},        // max: 25
		{Effect: EffectEPConsume, Value: 50},         // multiply: 100*50/100 = 50
		{Effect: EffectEPConsume, Value: 80},         // multiply: 50*80/100 = 40
	})
	if totals[EffectStrength] != 15 {
		t.Errorf("Strength = %d, want 15", totals[EffectStrength])
	}
	if totals[EffectWeaponDamage] != 32 {
		t.Errorf("WeaponDamage = %d, want 32", totals[EffectWeaponDamage])
	}
	if totals[EffectReduceMeleeDamage] != 40 {
		t.Errorf("ReduceMeleeDamage = %d, want 40", totals[EffectReduceMeleeDamage])
	}
	if totals[EffectMoraleBase] != 25 {
		t.Errorf("MoraleBase = %d, want 25", totals[EffectMoraleBase])
	}
	if totals[EffectEPConsume] != 40 {
		t.Errorf("EPConsume = %d, want 40", totals[EffectEPConsume])
	}
}

func TestBuildUnitTypeTable(t *testing.T) {
	unitsCat := &resources.UnitCatalogue{
		Units: []resources.UnitDef{
			{Code: "JOAN_OF_ARC", WalkSpeed: 3, RunSpeed: 5, ActionTable: "JOAN"},
		},
	}
	stdSet := &resources.STDSet{
		ActionTables: map[string][]resources.ActionRow{
			"JOAN": {{AnimCode: "F_ATKA", Damage: 100}},
		},
		UpgradeTables: map[string][]resources.UpgradeRow{
			"JOAN_OF_ARC": {{Level: 2, Code: "NEW_COMBO_A"}},
		},
	}

	tbl := BuildUnitTypeTable(unitsCat, stdSet)
	ut, ok := tbl.ByCode("joan_of_arc")
	if !ok || ut.ID != 1 || len(ut.Actions) != 1 || ut.Actions[0].Damage != 100 || len(ut.Upgrades) != 1 {
		t.Fatalf("UnitTypeTable mismatch: ok=%v ut=%+v", ok, ut)
	}
}
