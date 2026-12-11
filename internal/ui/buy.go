package ui

import "strconv"

// Buy / shop window (start_buy_interface -> i_buy.cpp, ctor 0x6C2120, draw
// 0x6C4070, portraits 0x6C3690) [C geometry: h5 sec 4.1 and sec 6 "buy"; the
// two 40 px item grids are part of the "main" art, measured from it: the
// seller's 6x13 grid at (+257,+57) and the bag's 6x8 grid at (+528,+57). The
// item icons are the int8x6\item\<code>.dds textures (64 px per cell, drawn at
// 40) -- the item records name them, the INTERFAC.SET tables do not; the
// selected item shows its "#M" variant [C: i2 sec 3.2]. Where the detail text
// goes: no text block, only the hover tooltip [C: i32 sec 2, i41]. The window pauses the game; it closes with the close button
// or Esc.

// Geometry of the centred 800x600 panel (offsets from Center800) [C].
const (
	buyPortraitX         = 8
	buyPortraitY1        = 8
	buyPortraitY2        = 224
	buyNameX1            = 60 // name boxes (60,176)-(164,208) and (60,392)-(164,424)
	buyNameY1            = 176
	buyNameY2            = 392
	buyNameW, buyNameH   = 105, 33
	buyTitleX1           = 300 // title boxes (300,16)-(452,56), (572,16)-(724,56)
	buyTitleX2           = 572
	buyTitleY            = 16
	buyTitleW, buyTitleH = 153, 41
	buyCoinsX, buyCoinsY = 16, 464
	buyGoldX, buyGoldY   = 201, 468 // NUM right edge
	buyCloseX, buyCloseY = 103, 536 // c_out 104x32 [C i37 sec 8: o_out closes (Enter/Esc too), c_out unused]

	// Item grids, measured from the "main" art [C].
	buyStockX, buyStockY, buyStockCols, buyStockRows = 257, 57, 6, 13
	buyBagX, buyBagY, buyBagCols, buyBagRows         = 528, 57, 6, 8
	buyCell                                          = 40
	// Detail text below the bag grid: the original has only the hover tooltip [C: i32 sec 2]; Go keeps the block.
	buyDetailY  = 400
	buyDetailX  = 528
	buyDetailW  = 240
	buyDetailLn = 18
	buyPopupX   = 370 // message popup OK button
	buyPopupY   = 330
	buyPopupMsg = 250
)

// ShopItem is one stock line of the seller.
type ShopItem struct {
	Code  string
	Name  string
	Price int
	Qty   int // -1 = unlimited
	Level int // -1 = the item's own level
	W, H  int // cells in the bag
	Stack int // units delivered per purchase (the item's Quantity)
	// Col, Row is the cell of the item in the seller's grid (PackStock).
	Col, Row int
}

// BagItem is one item of the hero's personal inventory.
type BagItem struct {
	Code    string
	Name    string
	Price   int
	Stack   int
	W, H    int
	CanSell bool
	// Col, Row is the item's top-left cell in the bag grid.
	Col, Row int
}

// Inventory is the hero's personal inventory as the buy window needs it: the
// engine implements it over the unit's equipment record (item records of the
// personal container).
type Inventory interface {
	Items() []BagItem
	// Add stores the item and reports whether a free spot of W x H cells existed.
	Add(it BagItem) bool
	// Remove takes n units from item i (the whole entry when n >= its stack).
	Remove(i, n int) bool
}

// BuyState is the pure model of the window: stock, gold and the bag.
type BuyState struct {
	SellerName, PlayerName string
	Stock                  []ShopItem
	Ratio                  float32 // fraction of the price the shop pays (SellingRatio)
	Gold                   int
	Bag                    Inventory

	// Selection: Side 0 = stock, 1 = bag; Index < 0 = none.
	Side, Index int
	// Msg is the BUY string index of the open message popup (8, 9, 10), 0 = none.
	Msg int
}

// NewBuyState starts with nothing selected.
func NewBuyState() *BuyState { return &BuyState{Index: -1} }

// SellPrice is what the shop pays for an item: price times the list's ratio.
func (b *BuyState) SellPrice(price int) int { return int(float32(price) * b.Ratio) }

// Buy purchases stock item i: it needs the gold and a free spot in the bag
// (BUY 8 / BUY 9 otherwise); a limited line is used up one purchase at a time.
func (b *BuyState) Buy(i int) bool {
	if i < 0 || i >= len(b.Stock) || b.Bag == nil {
		return false
	}
	it := b.Stock[i]
	if it.Qty == 0 {
		return false
	}
	if b.Gold < it.Price {
		b.Msg = 8
		return false
	}
	stack := max(1, it.Stack)
	if !b.Bag.Add(BagItem{Code: it.Code, Name: it.Name, Price: it.Price, Stack: stack, W: max(1, it.W), H: max(1, it.H), CanSell: true}) {
		b.Msg = 9
		return false
	}
	b.Gold -= it.Price
	if it.Qty > 0 {
		b.Stock[i].Qty--
		if b.Stock[i].Qty == 0 {
			b.Stock = append(b.Stock[:i], b.Stock[i+1:]...)
			b.Index = -1
		}
	}
	return true
}

// Sell sells one unit of bag item i for its selling price (BUY 10 "Cannot
// sell" for items the shop does not take).
func (b *BuyState) Sell(i int) bool {
	if b.Bag == nil {
		return false
	}
	items := b.Bag.Items()
	if i < 0 || i >= len(items) {
		return false
	}
	if !items[i].CanSell {
		b.Msg = 10
		return false
	}
	price := b.SellPrice(items[i].Price)
	if !b.Bag.Remove(i, 1) {
		return false
	}
	b.Gold += price
	if b.Index >= len(b.Bag.Items()) {
		b.Index = -1
	}
	return true
}

// Click selects a row, or performs the action (buy / sell) when the row is
// already selected (original: drag and drop [C: i30d G2, i32 sec 2]; Go keeps click-to-select).
func (b *BuyState) Click(side, i int) {
	if b.Msg != 0 {
		return
	}
	if b.Side == side && b.Index == i {
		if side == 0 {
			b.Buy(i)
		} else {
			b.Sell(i)
		}
		return
	}
	b.Side, b.Index = side, i
}

// DismissMessage closes the BUY 8/9/10 popup.
func (b *BuyState) DismissMessage() { b.Msg = 0 }

// Buy button / row ids.
const (
	BuyClose = "close"
	BuyOK    = "ok"
	buyStock = "stock" // "stock0".. rows
	buyBag   = "bag"   // "bag0".. rows
)

// BuyRowID is the id of stock row i (side 0) or bag row i (side 1).
func BuyRowID(side, i int) string {
	if side == 0 {
		return buyStock + strconv.Itoa(i)
	}
	return buyBag + strconv.Itoa(i)
}

// ParseBuyRow reverses BuyRowID.
func ParseBuyRow(id string) (side, i int, ok bool) {
	for s, p := range [2]string{buyStock, buyBag} {
		if len(id) > len(p) && id[:len(p)] == p {
			if n, err := strconv.Atoi(id[len(p):]); err == nil {
				return s, n, true
			}
		}
	}
	return 0, 0, false
}

// PackStock lays the stock out in the seller's grid, first fit by rows, and
// drops what does not fit.
func PackStock(items []ShopItem) []ShopItem {
	var used [buyStockRows][buyStockCols]bool
	var out []ShopItem
	for _, it := range items {
		w, h := max(1, it.W), max(1, it.H)
		placed := false
		for r := 0; r+h <= buyStockRows && !placed; r++ {
			for c := 0; c+w <= buyStockCols && !placed; c++ {
				if cellsFree(used[:], c, r, w, h) {
					for y := r; y < r+h; y++ {
						for x := c; x < c+w; x++ {
							used[y][x] = true
						}
					}
					it.Col, it.Row, placed = c, r, true
				}
			}
		}
		if placed {
			out = append(out, it)
		}
	}
	return out
}

func cellsFree(used [][buyStockCols]bool, c, r, w, h int) bool {
	for y := r; y < r+h; y++ {
		for x := c; x < c+w; x++ {
			if used[y][x] {
				return false
			}
		}
	}
	return true
}

// buyRect is the screen rectangle of an item at (col,row) of a grid.
func buyRect(ox, oy, gx, gy, col, row, w, h int) Rect {
	return Rect{ox + gx + col*buyCell, oy + gy + row*buyCell, max(1, w) * buyCell, max(1, h) * buyCell}
}

// BuyButtons are the hit rectangles in draw order: the close button, the
// items of both grids and (replacing all of them) the message popup's OK.
func BuyButtons(a Assets, l Layout, b *BuyState) []Button {
	ox, oy := l.Center800()
	if b.Msg != 0 {
		return []Button{{ID: BuyOK, Rect: Rect{ox + buyPopupX, oy + buyPopupY, 60, 32}, Label: a.String("BUY", 7)}} // modal: only OK
	}
	bs := []Button{{ID: BuyClose, Rect: Rect{ox + buyCloseX, oy + buyCloseY, 104, 32}}}
	for i, it := range b.Stock {
		bs = append(bs, Button{ID: BuyRowID(0, i), Rect: buyRect(ox, oy, buyStockX, buyStockY, it.Col, it.Row, it.W, it.H)})
	}
	if b.Bag != nil {
		for i, it := range b.Bag.Items() {
			bs = append(bs, Button{ID: BuyRowID(1, i), Rect: buyRect(ox, oy, buyBagX, buyBagY, it.Col, it.Row, it.W, it.H)})
		}
	}
	return bs
}

// itemIcon draws an item's texture stretched over its cells (64 px source
// cells, 40 px on screen); an unknown texture draws nothing.
func itemIcon(out *DrawList, a Assets, code string, sel bool, r Rect) {
	name := "item/" + code
	if sel {
		if img, err := a.Atlas(name + "#M"); err == nil && img != nil {
			name += "#M"
		}
	}
	img, err := a.Atlas(name)
	if err != nil || img == nil {
		return
	}
	b := img.Bounds()
	out.Image(6, name, 0, 0, b.Dx(), b.Dy(), r.X, r.Y, r.W, r.H)
}

// BuildBuy draws the window.
func BuildBuy(a Assets, l Layout, b *BuyState, hover string) *DrawList {
	out := &DrawList{}
	ox, oy := l.Center800()
	out.Sprite(6, TableBuy, "main", ox, oy)
	out.Sprite(6, TableBuy, "portrait", ox+buyPortraitX, oy+buyPortraitY1)
	out.Sprite(6, TableBuy, "portrait", ox+buyPortraitX, oy+buyPortraitY2)
	out.BoxText(6, FontBuyItem, b.SellerName, ox+buyNameX1, oy+buyNameY1, ox+buyNameX1+buyNameW-1, oy+buyNameY1+buyNameH-1, White)
	out.BoxText(6, FontBuyItem, b.PlayerName, ox+buyNameX1, oy+buyNameY2, ox+buyNameX1+buyNameW-1, oy+buyNameY2+buyNameH-1, White)
	out.TextBoxEx(6, FontBuyItem, a.String("BUY", 1), ox+buyTitleX1, oy+buyTitleY, buyTitleW, AlignCenter, White, 0, buyTitleH)
	out.TextBoxEx(6, FontBuyItem, Format(a.String("BUY", 2), b.PlayerName), ox+buyTitleX2, oy+buyTitleY, buyTitleW, AlignCenter, White, 0, buyTitleH)
	out.Sprite(6, TableBuy, CoinsSprite(b.Gold), ox+buyCoinsX, oy+buyCoinsY)
	out.Num(6, FontBuyGold, strconv.Itoa(b.Gold), ox+buyGoldX, oy+buyGoldY, White)

	var items []BagItem
	if b.Bag != nil {
		items = b.Bag.Items()
	}
	for i, it := range b.Stock {
		r := buyRect(ox, oy, buyStockX, buyStockY, it.Col, it.Row, it.W, it.H)
		sel := b.Side == 0 && b.Index == i
		if sel {
			out.Rect(6, r.X, r.Y, r.W, r.H, selRow)
		}
		itemIcon(out, a, it.Code, sel, r)
	}
	for i, it := range items {
		r := buyRect(ox, oy, buyBagX, buyBagY, it.Col, it.Row, it.W, it.H)
		sel := b.Side == 1 && b.Index == i
		if sel {
			out.Rect(6, r.X, r.Y, r.W, r.H, selRow)
		}
		itemIcon(out, a, it.Code, sel, r)
		if it.Stack > 1 {
			out.Text(6, FontCardStack, strconv.Itoa(it.Stack), r.X, r.Y, White) // font_verdana_10_gold, as the inventory
		}
	}
	// Detail of the selected item: name, then Cost / Quantity or Selling Price.
	dx, dy := ox+buyDetailX, oy+buyDetailY
	switch {
	case b.Side == 0 && b.Index >= 0 && b.Index < len(b.Stock):
		it := b.Stock[b.Index]
		out.TextBox(6, FontBuyItem, it.Name, dx, dy, buyDetailW, AlignLeft, White)
		out.TextBox(6, FontBuyItem, Format(a.String("BUY", 3), it.Price), dx, dy+buyDetailLn, buyDetailW, AlignLeft, White)
		q := a.String("BUY", 4)
		if it.Qty >= 0 {
			q = Format(a.String("BUY", 5), it.Qty)
		}
		out.TextBox(6, FontBuyItem, q, dx, dy+2*buyDetailLn, buyDetailW, AlignLeft, White)
	case b.Side == 1 && b.Index >= 0 && b.Index < len(items):
		out.TextBox(6, FontBuyItem, items[b.Index].Name, dx, dy, buyDetailW, AlignLeft, White)
		price := a.String("BUY", 10)
		if items[b.Index].CanSell {
			price = Format(a.String("BUY", 6), b.SellPrice(items[b.Index].Price))
		}
		out.TextBox(6, FontBuyItem, price, dx, dy+buyDetailLn, buyDetailW, AlignLeft, White)
	}
	sprite := "c_out"
	if hover == BuyClose {
		sprite = "c_over"
	}
	out.Sprite(6, TableBuy, sprite, ox+buyCloseX, oy+buyCloseY)
	if b.Msg != 0 {
		out.Rect(6, ox+buyPopupMsg, oy+buyPopupY-60, 300, 130, popupBack)
		out.TextBoxEx(6, FontBuyItem, a.String("BUY", b.Msg), ox+buyPopupMsg+10, oy+buyPopupY-50, 280, AlignCenter, White, 2, 0)
		o := "o_out"
		if hover == BuyOK {
			o = "o_over"
		}
		out.Sprite(6, TableBuy, o, ox+buyPopupX, oy+buyPopupY)
		out.BoxText(6, FontBuyItem, a.String("BUY", 7), ox+buyPopupX, oy+buyPopupY, ox+buyPopupX+59, oy+buyPopupY+31, White)
	}
	return out
}
