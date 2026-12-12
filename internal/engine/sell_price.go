package engine

import "math"

// Buy screen sell path (docs/ghidra/i31 4.5): the shop buys an item back for
//
//	ftol(float(T.Price) * shop.SellingRatio * (float(qty) / float(maxQty))
//	     * float(level - T.MinLevel + 1))
//
// (dis 0x6C731F..0x6C7375, truncation toward zero), only
// when the item type can be sold (T+0x25D) and the shop kind byte (+0x8D)
// matches: potions (item types 0x15, 0x17, 0x19) only to a shop of kind 0,
// everything else only to a shop of kind 1. The sold item is destroyed.
// Reached from the buy screen through buyQuote (facility_screens.go).

// sellItem is the sold item as the sell path reads it.
type sellItem struct {
	Price, Qty, MaxQty, Level, MinLevel int
	ItemType                            int // item type class (0x15 / 0x17 / 0x19 potions)
	CanSell                             bool
}

func sellIsPotion(itemType int) bool { return itemType == 0x15 || itemType == 0x17 || itemType == 0x19 }

// sellPrice returns the gold a shop of shopKind with ratio pays for it, or
// false when the shop refuses (the item stays carried).
func sellPrice(it sellItem, ratio float32, shopKind int) (int, bool) {
	if !it.CanSell {
		return 0, false
	}
	if sellIsPotion(it.ItemType) != (shopKind == 0) {
		return 0, false
	}
	// [C: dis 0x6C731F-0x6C7375] fild Price; fmuls ratio; fild qty; fidivl
	// maxQty; fmulp; fimull (level - MinLevel + 1); __ftol. The D3D8 device
	// is created without D3DCREATE_FPU_PRESERVE (0x5F6C00), so the x87 runs
	// at 24-bit precision and every step rounds to float32 (i52 [S]: the
	// control word itself was not captured). The operand order is
	// (Price*ratio) * (qty/maxQty), then * (level-min+1).
	a := float32(it.Price) * ratio
	q := float32(it.Qty) / float32(it.MaxQty) // no zero guard in the original
	v := (a * q) * float32(it.Level-it.MinLevel+1)
	return x87Ftol(v), true
}

// x87Ftol is __ftol 0x7B26CC: truncation toward zero; a value outside the
// int32 range or NaN gives the integer indefinite 0x80000000 (a zero
// MaxQuantity makes qty/maxQty infinite and the shop pays that, dis
// 0x6C7383-0x6C738F adds it to gold +0x57).
func x87Ftol(v float32) int {
	if v != v || v >= 2147483648 || v < -2147483648 {
		return math.MinInt32
	}
	return int(int32(v))
}
