package structure

import (
	"reflect"
	"testing"

	"joanofarc/internal/resources"
)

func TestProtoDir(t *testing.T) {
	if got := protoDir(`Object\Models_Items\Buildings\Door\WoodGate`); got != "item/Object/Models_Items/Buildings/Door" {
		t.Fatalf("protoDir = %q", got)
	}
	if protoDir("") != "" {
		t.Fatal("empty code")
	}
}

func TestFadeAlpha(t *testing.T) {
	if a, ok := FadeAlpha(Fade{}, 5); a != 255 || !ok {
		t.Fatal("inactive fade draws opaque")
	}
	if a, ok := FadeAlpha(Fade{Active: true}, 5); a != 255 || !ok {
		t.Fatal("rate 0 draws opaque")
	}
	f := Fade{Active: true, Start: 1000, Rate: RateGate}
	for _, c := range []struct {
		clock uint32
		a     uint8
	}{{1000, 255}, {2000, 255 - 76}, {2667, 255 - 127}, {4333, 1}} {
		// 1000 ms * 255 * -0.3 = -76.5 -> -76 (truncation toward zero).
		if a, ok := FadeAlpha(f, c.clock); a != c.a || !ok {
			t.Errorf("clock %d: alpha %d %v, want %d", c.clock, a, ok, c.a)
		}
	}
	if _, ok := FadeAlpha(f, 4334); ok {
		t.Error("done fade is hidden")
	}
}

func TestViewsLevelSwapAndGhost(t *testing.T) {
	st := NewSet()
	w := New(1, towerProto(), [3]float32{}, 0, 0)
	w.Proto.Model = "base.smo"
	st.Add(w)
	if v := w.Views(0, nil); len(v) != 1 || v[0].Model != "tower.smo" || v[0].Alpha != 255 {
		t.Fatalf("level 1 view %+v", v)
	}
	st.Clock = 100
	st.Post(w, Event{Kind: EvSiege, Sub: 2, ProjDamage: 5000})
	v := w.Views(100, nil)
	if len(v) != 2 || v[0].Model != "base.smo" || v[1].Model != "tower.smo" || v[1].Part != 1 || v[1].Alpha != 255 {
		t.Fatalf("after destruction %+v", v)
	}
	if v = w.Views(100+3334, nil); len(v) != 1 {
		t.Fatalf("ghost past its fade still drawn: %+v", v)
	}
}

func TestViewsAddModel(t *testing.T) {
	p := &Proto{Class: ClassWall, HP: 100, Model: "base.smo",
		Levels: []resources.ObjectLevel{{Margin: 0, Kind: 3, Model: "flag.am1"}}}
	st := NewSet()
	w := New(1, p, [3]float32{}, 0, 0)
	st.Add(w)
	st.Post(w, Event{Kind: EvSiege, Sub: 2, ProjDamage: 500})
	v := w.Views(0, nil)
	if len(v) != 2 || v[1].Part != 2 || v[1].Clip != "default" {
		t.Fatalf("add-model %+v", v)
	}
}

// TestViewsFrameLength: the same views at the same clock whether the set
// was ticked in 2 ms or 33 ms frames.
func TestViewsFrameLength(t *testing.T) {
	run := func(dt uint32) map[uint32][]View {
		st := NewSet()
		w := New(1, towerProto(), [3]float32{}, 0, 0)
		w.Proto.Model = "base.smo"
		st.Add(w)
		st.Clock = 1000
		st.Post(w, Event{Kind: EvSiege, Sub: 2, ProjDamage: 5000})
		out := map[uint32][]View{}
		sample := map[uint32]func(){}
		for c := uint32(1000 + 66); c <= 1000+66*80; c += 66 {
			c := c
			sample[c] = func() { out[c] = w.Views(c, nil) }
		}
		runFrames(st, 1000+66*80, dt, sample)
		return out
	}
	a, b := run(2), run(33)
	if len(a) != 80 || !reflect.DeepEqual(a, b) {
		t.Fatalf("views differ between 2 ms and 33 ms frames (%d samples)", len(a))
	}
}
