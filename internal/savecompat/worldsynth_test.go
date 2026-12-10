package savecompat

import (
	"bytes"
	"errors"
	"testing"
)

func TestSynthesizeWorldSection(t *testing.T) {
	sp := WorldSpec{Name: `scenario3\S3L1w`, GridX: 8, GridY: 16, Nodes: []WorldNodeSpec{
		{Name: "S3L1_1", X: 220, Y: 220, Width: 440, Length: 440, GridX: 220, GridY: 220, Sectors: 261},
		{Name: "S3L1_2", X: 220, Y: 660, Width: 440, Length: 440, GridX: 220, GridY: 220, Sectors: 49},
	}}
	w, err := SynthesizeWorldSection(sp)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := MarshalWorldSection(w)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 729 {
		t.Fatalf("%d bytes, retail has 729", len(raw))
	}
	back, err := ParseWorldSection(raw)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := MarshalWorldSection(back); !bytes.Equal(raw, again) {
		t.Fatal("round trip differs")
	}
	sl := back.Slots[0]
	if got := cstr(sl.Elem[6:0x27]); got != `scenario3\S3L1W` {
		t.Errorf("display name %q", got)
	}
	if got := cstr(sl.Elem[0x27:0x48]); got != `scenario3\S3L1w` {
		t.Errorf("original name %q", got)
	}
	if sl.Elem[0x60] != 1 {
		t.Error("nodes-created flag must be 1")
	}
	n2 := sl.Items[1]
	if cstr(n2[0x20:0x41]) != "S3L1_2" || int32(get32(n2[:], 0x48)) != 14080 || get32(n2[:], 0x68) != 0x100 {
		t.Errorf("node 2: name %q y %d cap %d", cstr(n2[0x20:0x41]), int32(get32(n2[:], 0x48)), get32(n2[:], 0x68))
	}
	if get32(sl.Items[0][:], 0x68) != 0x200 {
		t.Errorf("261 handles need capacity 512, got %d", get32(sl.Items[0][:], 0x68))
	}
}

func TestSynthesizeWorldSectionRejectsEmpty(t *testing.T) {
	if _, err := SynthesizeWorldSection(WorldSpec{Name: "x"}); !errors.Is(err, ErrWorldSpec) {
		t.Fatal(err)
	}
}

func TestControllerViewRoundTrip(t *testing.T) {
	v := ControllerView{MainChar: 72, CommandPoints: 1410, Mode: 3, PrevMode: 0, ComboLevel: 2, RTSDistance: ControllerResetRTSDistance,
		Camera: [10]float32{0, 7844.1, 8826.7, 306.6, 0.12, 0.33, 0, 187.5, 1, 1}}
	recs := ControllerRecs(v)
	if len(recs[0]) != 0x126E || len(recs[1]) != 0x28 {
		t.Fatalf("record sizes %d %d", len(recs[0]), len(recs[1]))
	}
	if got := ViewFromController(recs); got != v {
		t.Fatalf("%+v != %+v", got, v)
	}
	if recs[0][0xEF] != 0x2F || recs[0][0xF0] != 0x44 { // 700.0f at +0xED as in all retail saves
		t.Errorf("+0xED = % x", recs[0][0xED:0xF1])
	}
}
