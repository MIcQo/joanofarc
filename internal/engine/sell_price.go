package engine

// Buy screen sell path (docs/ghidra/i31 4.5): the shop buys an item back for
//
//	ftol(float(T.Price) * shop.SellingRatio * (float(qty) / float(maxQty))
//	     * float(level - T.MinLevel + 1))
//
// (dis 0x6C731F..0x6C7375, truncation toward zero), only
// when the item type can be sold (T+0x25D) and the shop kind byte (+0x8D)
// matches: potions (item types 0x15, 0x17, 0x19) only to a shop of kind 0,
// everything else only to a shop of kind 1. The sold item is destroyed.
// [H] not reachable yet: the buy screen (internal/ui/buy.go Sell, engine
// screens.go) still pays price * ratio and has no shop kind.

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
	maxQty := it.MaxQty
	if maxQty <= 0 {
		maxQty = 1 // [C: dis 0x6C731F-0x6C738F] a zero MaxQuantity would divide by zero in the original
	}
	// [H] The x87 chain keeps the intermediates at double precision (MSVC's
	// 53-bit control word); only the ratio is a float32 operand.
	v := float64(it.Price) * float64(ratio) * (float64(it.Qty) / float64(maxQty)) * float64(it.Level-it.MinLevel+1)
	return int(v), true
}
