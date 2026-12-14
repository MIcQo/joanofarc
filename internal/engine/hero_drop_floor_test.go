package engine

import "testing"

// TestHeroUniqueDropFloor: 0x50AFE0 puts a unique drop at body floor +0x218
// + 0.2 when the unit's body has a stored polygon (+0x20E). The hero's body
// (type 0) keeps its polygon from the physics-step relocation (0x6A45A0 ->
// 0x6AE610), which the port holds in the combat sim, so the script's floor
// reader resolves the hero through it instead of keeping the unit z.
func TestHeroUniqueDropFloor(t *testing.T) {
	t.Parallel()
	_, ps := bootPlay(t, 1, true)
	runTicks(ps, 3)
	cb, sc := ps.cb, ps.mp.script
	u := cb.units[cb.hero]
	if u == nil || !u.hero {
		t.Fatal("no hero unit")
	}
	nav, _ := cb.navAt(cb.pos(u))
	p := cb.bodyPolygon(u, nav)
	if p == nil {
		t.Fatal("hero body has no stored polygon")
	}
	at := cb.pos(u)
	want := nav.PolyHeight(p, at[0], at[1])
	f, ok := sc.bodyFloor(int32(cb.hero))
	if !ok || f != want {
		t.Fatalf("hero floor %v %v, want %v", f, ok, want)
	}
	o := ps.mp.stage.Origin
	it := sc.placeUniqueDrop(cb.hero, 1, 1, [3]float32{o[0] + at[0], o[1] + at[1], at[2] + 50}, 0, 0, cb.hero, 0)
	ir, okIt := sc.ents.Items.Get(int32(it))
	if !okIt {
		t.Fatal("no drop")
	}
	if z := itemPos(ir)[2]; z != float32(float64(want)+uniqueDropRise) {
		t.Fatalf("drop z %v, want floor %v + 0.2", z, want)
	}
	// Off the mesh the drop keeps the unit z.
	u.bodyPoly = nil
	if _, ok := sc.bodyFloor(int32(cb.hero)); ok {
		t.Fatal("off-mesh hero must report no floor")
	}
}
