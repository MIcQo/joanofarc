package engine

import (
	"fmt"
	"testing"

	"joanofarc/internal/ui"
)

func TestMerchantBatch(t *testing.T) {
	_, ps, h := bootHUD(t, 2)
	sc := ps.mp.script
	sc.State().Cut.Active, sc.State().Cut.Busy = false, false
	seller := mapUnitByName(sc.ents, "Achard Gantier")
	if seller == nil {
		t.Fatal("missing weapon merchant")
	}
	placeHeroAt(ps, [3]float32{seller.X - 150, seller.Y, seller.Z}, 0)
	if h.model(ps, 0).TalkKey != "" {
		t.Fatal("prompt out of range")
	}
	placeHeroAt(ps, [3]float32{seller.X - 50, seller.Y, seller.Z}, 0)
	view, cands := ps.interactView()
	tgt := talkTarget(view, cands)
	if u, ok := sc.ents.Units.Get(int32(tgt)); !ok || u != seller {
		t.Fatalf("merchant target %d", tgt)
	}
	m := h.model(ps, 0)
	if m.TalkKey != "R" {
		t.Errorf("talk key %q", m.TalkKey)
	}
	found := false
	for _, c := range ui.BuildHUD(h.assets, ui.Default, m).Cmds {
		if c.Text == "(R)" {
			found = true
		}
	}
	ps.feed(interactKey(t, ps))
	ps.tick(33)
	if !found || rdI16(h.hero(ps).Raw[:], unitOffInteractU) != tgt {
		t.Error("missing prompt or interaction")
	}
	runLiveScript(t, sc, fmt.Sprintf(`{ INT f f=FUNC("search_facility_by_name","Weapon Shop") FUNC("start_buy_interface",f,%d) }`, tgt))
	if !sc.State().Buy.Open || len(h.buyState(sc, ps).Stock) == 0 {
		t.Fatalf("shop %d empty", sc.State().BuyShop)
	}
}
