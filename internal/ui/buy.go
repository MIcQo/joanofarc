package ui

import "strconv"

// Buy / shop window (start_buy_interface -> i_buy.cpp, ctor 0x6C2120, draw
// 0x6C4070, portraits 0x6C3690) [C geometry: h5 sec 4.1 and sec 6 "buy"; the
// two 40 px item grids are part of the "main" art, measured from it: the
// seller's 6x13 grid at (+256,+56) and the bag's 6x8 grid at (+528,+56) [C: i30d G2]. The
// item icons are the int8x6\item\<code>.dds textures (64 px per cell, drawn at
// 40) -- the item records name them, the INTERFAC.SET tables do not; the
// selected item shows its "#M" variant [C: i2 sec 3.2]. The detail text is
// the hover tooltip [C: i32 sec 2]. The window pauses the game; o_out, Enter and
// Esc close it. Drag and drop: stock -> bag buys, bag -> seller grid sells the
// whole entry at the Quote price (i31 4.5; a refused item stays carried, no
// message), a right click on a bag item sells it directly (0x594360 [S: right
// button]), bag -> bag moves through BagMover [H: no implementation yet].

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
	buyCloseX, buyCloseY = 76, 536  // o_out is the only button that exists; Enter / Esc close too, c_out is never shown [C: i37 sec 8]

	// Item grids, measured from the "main" art [C].
	// Grid origins and hit rects [C: i30d G2]: seller (256,56)-(496,576), bag (528,56)-(768,376).
	buyStockX, buyStockY, buyStockCols, buyStockRows = 256, 56, 6, 13
	buyBagX, buyBagY, buyBagCols, buyBagRows         = 528, 56, 6, 8
	buyCell                                          = 40
	buyPopupX                                        = 370 // message popup OK button
	buyPopupY                                        = 330
	buyPopupMsg                                      = 250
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
	// Level, MinLevel, MaxQty and ItemType (the item type id, 0x15 / 0x17 /
	// 0x19 potions) feed the sell price of i31 4.5; Stack is the quantity.
	Level, MinLevel, MaxQty, ItemType int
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
	// Quote is the shop's buy-back price of a bag item (engine sellPrice: the
	// i31 4.5 formula and the shop-kind rule); false = refused. nil falls
	// back to price * Ratio for a sellable item.
	Quote func(it BagItem) (int, bool)
	Gold  int
	Bag   Inventory

	// Selection: Side 0 = stock, 1 = bag; Index < 0 = none.
	Side, Index int
	// Msg is the BUY string index of the open message popup (8, 9, 10), 0 = none.
	Msg int

	// Carry is the item held by the mouse (state +0x231 == 2), nil = idle.
	Carry *BuyCarry
	// MouseX, MouseY are the canvas cursor for the carried icon and the tooltip.
	MouseX, MouseY int
}

// BuyCarry is the picked-up item: the side it came from and its index there.
type BuyCarry struct{ Side, Index int }

// BagMover is implemented by an Inventory that can move an item to a cell.
type BagMover interface {
	Move(i, col, row int) bool
}

// NewBuyState starts with nothing selected.
func NewBuyState() *BuyState { return &BuyState{Index: -1} }

// SellPrice is what the shop pays for a bag item and whether it buys it.
func (b *BuyState) SellPrice(it BagItem) (int, bool) {
	if b.Quote != nil {
		return b.Quote(it)
	}
	if !it.CanSell {
		return 0, false
	}
	return int(float32(it.Price) * b.Ratio), true
}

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
	// The bought record takes its level from the stock entry (+0xA; the
	// loader 0x4CE630 turns -1 into the type's level +0x36) [C: 0x6C5A00
	// l.81 -> 0x456CD0, i52].
	if !b.Bag.Add(BagItem{Code: it.Code, Name: it.Name, Price: it.Price, Stack: stack, W: max(1, it.W), H: max(1, it.H), CanSell: true, Level: it.Level}) {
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

// Sell sells bag entry i whole (0x6C6550: the item is destroyed, gold +=
// the quote); a refused item is kept and no message opens [C].
func (b *BuyState) Sell(i int) bool {
	if b.Bag == nil {
		return false
	}
	items := b.Bag.Items()
	if i < 0 || i >= len(items) {
		return false
	}
	price, ok := b.SellPrice(items[i])
	if !ok || !b.Bag.Remove(i, max(1, items[i].Stack)) {
		return false
	}
	b.Gold += price
	if b.Index >= len(b.Bag.Items()) {
		b.Index = -1
	}
	return true
}

// PickUp starts dragging item i of a side (mouse down on an item, nothing
// carried, no popup) [C: i30d G2].
func (b *BuyState) PickUp(side, i int) bool {
	if b.Msg != 0 || b.Carry != nil {
		return false
	}
	b.Side, b.Index = side, i
	b.Carry = &BuyCarry{Side: side, Index: i}
	return true
}

// buyRectOf returns the hit rectangles of the two grids (cols/rows in cells).
func buyGridRect(ox, oy, gx, gy, cols, rows int) Rect {
	return Rect{ox + gx, oy + gy, cols * buyCell, rows * buyCell}
}

// DropCell is 0x6C99E0: the bag cell of an item of w x h cells dropped at the
// cursor, centred on it and clamped; (-1,-1) outside the bag rectangle.
func DropCell(l Layout, w, h, mx, my int) (col, row int) {
	ox, oy := l.Center800()
	r := buyGridRect(ox, oy, buyBagX, buyBagY, buyBagCols, buyBagRows)
	if mx < r.X || my < r.Y || mx >= r.X+r.W || my >= r.Y+r.H {
		return -1, -1
	}
	w, h = max(1, w), max(1, h)
	col = (mx - ((w-1)*buyCell)/2 - r.X) / buyCell
	row = (my - ((h-1)*buyCell)/2 - r.Y) / buyCell
	return max(0, min(col, buyBagCols-w)), max(0, min(row, buyBagRows-h))
}

// Drop releases the carried item at the cursor. Stock -> bag buys it (the
// bag spot is searched, not the drop cell), bag -> seller grid sells one
// unit, bag -> bag moves it to the drop cell when the bag supports that;
// anything else puts it back.
func (b *BuyState) Drop(l Layout, mx, my int) {
	c := b.Carry
	b.Carry = nil
	if c == nil {
		return
	}
	ox, oy := l.Center800()
	inBag := mx >= ox+buyBagX && mx < ox+buyBagX+buyBagCols*buyCell && my >= oy+buyBagY && my < oy+buyBagY+buyBagRows*buyCell
	inStock := mx >= ox+buyStockX && mx < ox+buyStockX+buyStockCols*buyCell && my >= oy+buyStockY && my < oy+buyStockY+buyStockRows*buyCell
	switch {
	case c.Side == 0 && inBag:
		b.Buy(c.Index)
	case c.Side == 1 && inStock:
		if !b.Sell(c.Index) {
			b.Carry = c // refused: the item stays carried (state 2)
		}
	case c.Side == 1 && inBag:
		if mv, ok := b.Bag.(BagMover); ok && c.Index < len(b.Bag.Items()) {
			it := b.Bag.Items()[c.Index]
			if col, row := DropCell(l, it.W, it.H, mx, my); col >= 0 {
				mv.Move(c.Index, col, row)
			}
		}
	}
}

// CanClose reports that Enter / Esc / the close button act: nothing carried and no popup [C: i30d G2].
func (b *BuyState) CanClose() bool { return b.Carry == nil && b.Msg == 0 }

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
	var bs []Button
	if b.CanClose() {
		bs = append(bs, Button{ID: BuyClose, Rect: Rect{ox + buyCloseX, oy + buyCloseY, 104, 32}})
	}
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
	sprite := "o_out"
	if hover == BuyClose {
		sprite = "o_over"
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
	if b.Carry == nil {
		buyTooltip(out, a, l, b, items, hover)
	} else if c := b.Carry; (c.Side == 0 && c.Index < len(b.Stock)) || (c.Side == 1 && c.Index < len(items)) {
		// The carried icon follows the cursor, centred.
		code, w, h := "", 1, 1
		if c.Side == 0 {
			code, w, h = b.Stock[c.Index].Code, max(1, b.Stock[c.Index].W), max(1, b.Stock[c.Index].H)
		} else {
			code, w, h = items[c.Index].Code, max(1, items[c.Index].W), max(1, items[c.Index].H)
		}
		rw, rh := w*buyCell, h*buyCell
		itemIcon(out, a, code, false, Rect{b.MouseX - rw/2, b.MouseY - rh/2, rw, rh})
	}
	return out
}

// buyTooltip is the hover help 0x6B8DB0 (the original's "detail text"): the
// item name as the title; Cost / Quantity or the selling price as the body.
func buyTooltip(out *DrawList, a Assets, l Layout, b *BuyState, items []BagItem, hover string) {
	side, i, ok := ParseBuyRow(hover)
	if !ok || b.Msg != 0 {
		return
	}
	switch {
	case side == 0 && i < len(b.Stock):
		it := b.Stock[i]
		q := a.String("BUY", 4)
		if it.Qty >= 0 {
			q = Format(a.String("BUY", 5), it.Qty)
		}
		Tooltip(out, a, l, b.MouseX, b.MouseY, it.Name, Format(a.String("BUY", 3), it.Price)+"\n"+q)
	case side == 1 && i < len(items):
		price := a.String("BUY", 10)
		if p, ok := b.SellPrice(items[i]); ok {
			price = Format(a.String("BUY", 6), p)
		}
		Tooltip(out, a, l, b.MouseX, b.MouseY, items[i].Name, price)
	}
}
