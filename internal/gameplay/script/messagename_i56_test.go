package script

import (
	"strconv"
	"testing"
)

// fmtMem adds the 0x5A6660 formatter to the memory host.
type fmtMem struct{ *memUnits }

func (f fmtMem) FormatMessage(tmpl string, args ...int) string {
	return tmpl + "/" + strconv.Itoa(args[0])
}

// The give SMS formats the type's MessageName (+0x18) with the quantity
// (i56 rows 27-28); the plain Name is only the fallback of a type without one.
func TestGiveItemSMSFormatsMessageName(t *testing.T) {
	m := newMem()
	u := m.unit("U", 1, 1)
	m.main = u
	rec(m.recs[TabUnit][u-1]).s32(uEquip, 1)
	m.iInfo[4] = ItemTypeInfo{Code: "key", Name: "Iron Key", MessageName: "%1j{a|%1d} key%1p{|s}", MinLevel: 1, MaxLevel: 9}
	run(t, fmtMem{m}, "INT g", `g = FUNC("give_item_to_unit", "key", 2, 3, 1)`)
	ws := m.World()
	if len(ws.Notices) != 1 || ws.Notices[0].Arg != "%1j{a|%1d} key%1p{|s}/3" {
		t.Fatalf("notices %+v", ws.Notices)
	}
}
