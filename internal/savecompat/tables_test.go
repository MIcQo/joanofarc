package savecompat

import (
	"bytes"
	"testing"
)

func itemSection(t *testing.T, classes []uint16, extras map[uint16]int) []byte {
	t.Helper()
	w := NewWriter(true)
	w.PutI32(int32(len(classes)))
	for _, c := range classes {
		w.PutU16(c)
		w.WriteRec(make([]byte, ItemBaseSize))
		w.PutU16(0) // no model path
		if n, ok := extras[c]; ok && n >= 0 {
			w.WriteRec(make([]byte, n))
		}
	}
	return w.Bytes()
}

func TestItemClasses13_14_18AndUnknown(t *testing.T) {
	if DefaultItemExtraSizes[13] != 0x45 || DefaultItemExtraSizes[14] != 0x0C || DefaultItemExtraSizes[18] != 0 {
		t.Fatalf("table = %v", DefaultItemExtraSizes)
	}
	// class 99 is unknown: base record only, no extra.
	raw := itemSection(t, []uint16{13, 14, 18, 99}, DefaultItemExtraSizes)
	snap, err := ParseItemSection(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Slots[0].Item.Extra) != 0x45 || len(snap.Slots[1].Item.Extra) != 0x0C {
		t.Error("extra sizes of 13 / 14")
	}
	if !snap.Slots[2].Item.HasExtra || len(snap.Slots[2].Item.Extra) != 0 {
		t.Error("class 18 has an empty extra record (zero prefix)")
	}
	if snap.Slots[3].Item.HasExtra {
		t.Error("unknown class must be base only")
	}
	out, err := MarshalItemSection(snap)
	if err != nil || !bytes.Equal(out, raw) {
		t.Fatalf("round trip: %v", err)
	}
}

func TestItemAccessorsAndClearStale(t *testing.T) {
	var gate ItemSnapshot
	gate.Class, gate.HasExtra, gate.Extra = ItemClassGate, true, make([]byte, 0x19)
	gate.Extra[0], gate.Extra[4], gate.Extra[0x0F] = 0x2C, 0x2C, 3
	gate.Extra[1], gate.Extra[5] = 1, 1 // 300
	gate.Extra[0x11], gate.Extra[0x15] = 4, 9
	gate.Raw[0x7E], gate.Raw[0x82], gate.Raw[0xA6], gate.Raw[0xBD], gate.Raw[0x92] = 1, 2, 3, 4, 5
	gate.Raw[0x9E], gate.Raw[0xA2], gate.Raw[0x4E] = 0x77, 0, 1
	if hp, ok := gate.GateHP(); !ok || hp != 300 {
		t.Errorf("GateHP = %d", hp)
	}
	if mx, ok := gate.GateMaxHP(); !ok || mx != 300 {
		t.Errorf("GateMaxHP = %d", mx)
	}
	if _, ok := gate.WallHP(); ok {
		t.Error("gate has no wall HP")
	}
	if gate.DamageStage() != 1 {
		t.Error("stage")
	}
	gate.ClearStale(true)
	if st, _ := gate.GateState(); st != 1 {
		t.Errorf("state 3 -> 1, got %d", st)
	}
	if gate.Raw[0x7E] != 0 || gate.Raw[0x82] != 0 || gate.Raw[0xA6] != 0 || gate.Raw[0xBD] != 0 {
		t.Error("stale base bytes not zeroed")
	}
	if gate.Raw[0x92] != 5 {
		t.Error("tower fire emitter ids must be kept")
	}
	if gate.Raw[0x9E] != 1 || gate.Raw[0xA2] != 0 {
		t.Error("presence pointers become 1/0")
	}
	if gate.Extra[0x11] != 0 || gate.Extra[0x15] != 0 {
		t.Error("gate runtime tail")
	}

	wall := ItemSnapshot{Class: ItemClassWall, HasExtra: true, Extra: make([]byte, 0x2D)}
	wall.Extra[4], wall.Extra[8] = 50, 100
	wall.Extra[0x10], wall.Extra[0x18], wall.Extra[0x25], wall.Extra[0x2C] = 1, 1, 1, 1
	if hp, _ := wall.WallHP(); hp != 50 {
		t.Error("WallHP")
	}
	if mx, _ := wall.WallMaxHP(); mx != 100 {
		t.Error("WallMaxHP")
	}
	wall.ClearStale(false)
	if wall.Extra[0x10] != 0 || wall.Extra[0x18] != 0 || wall.Extra[0x25] != 0 || wall.Extra[0x2C] != 0 {
		t.Error("wall runtime tail")
	}
	if wall.Extra[4] != 50 {
		t.Error("wall HP must survive")
	}
}

func TestFacilityClasses3_16AndUnknown(t *testing.T) {
	if DefaultFacilityWriters[3] != FacilityWriterExtra20 || DefaultFacilityWriters[16] != FacilityWriterExtra2E9B {
		t.Fatal("table")
	}
	w := NewWriter(true)
	w.PutI32(3)
	w.PutU16(3)
	w.WriteRec(make([]byte, FacilityBaseSize))
	w.WriteRec(make([]byte, 0x20)) // all list pointers 0
	w.PutU16(16)
	w.WriteRec(make([]byte, FacilityBaseSize))
	w.WriteRec(make([]byte, 0x2E9B))
	w.PutU16(77) // unknown: base only
	w.WriteRec(make([]byte, FacilityBaseSize))
	w.WriteFreeList(nil)
	raw := w.Bytes()
	snap, err := ParseFacilitySection(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Slots[2].Facility.WriterKind != FacilityWriterBaseOnly {
		t.Error("unknown class must be base only")
	}
	out, err := MarshalFacilitySection(snap)
	if err != nil || !bytes.Equal(out, raw) {
		t.Fatalf("round trip: %v", err)
	}
	f := &snap.Slots[1].Facility
	f.Raw[0x6D], f.Raw[0x69] = 9, 9
	f.Extra[0x2E95], f.Extra[0x2E9A] = 1, 1
	f.ClearStale()
	if f.Raw[0x6D] != 0 || f.Raw[0x69] != 1 || f.Extra[0x2E95] != 0 || f.Extra[0x2E9A] != 0 {
		t.Error("ClearStale")
	}
}

func TestConfigAuxFields(t *testing.T) {
	c := DefaultConfig(1000)
	if c.TooltipMode() != 2 || !c.SFXEnabled() || c.AdapterOrdinal() != 0 || c.TextureDetail() != 1 || c.D3DMipFilter() != 2 {
		t.Fatalf("defaults %d %v %d %d %d", c.TooltipMode(), c.SFXEnabled(), c.AdapterOrdinal(), c.TextureDetail(), c.D3DMipFilter())
	}
	if c.TooltipLevelAt(100) != 0 || c.TooltipLevelAt(200) != 1 || c.TooltipLevelAt(800) != 2 {
		t.Error("mode 2 levels")
	}
	c.Raw[ConfigOffTooltip] = 1
	if c.TooltipLevelAt(5000) != 1 {
		t.Error("mode 1 stops at level 1")
	}
	c.Raw[ConfigOffTooltip] = 0
	if c.TooltipLevelAt(5000) != 0 {
		t.Error("mode 0 off")
	}
	c.Raw[ConfigOffSFXMaster], c.Raw[ConfigOffMipFilter], c.Raw[ConfigOffTextureLevel] = 0, 0, 7
	if c.SFXEnabled() || c.D3DMipFilter() != 1 || c.TextureDetail() != 1 {
		t.Error("switches")
	}
}
