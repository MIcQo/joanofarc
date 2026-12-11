package ui

import (
	"image/color"
	"strconv"
	"strings"
)

// RTS (F2) interface layer [C: h4 sec 3.6, i2 sec 2]. The original has no
// clickable icon bar: the RTSICON table (loaded 0x6099C0("RTSICON")) holds the
// cursor frames, one animated cursor per command kind, and the two RTS click
// handlers 0x44A690 / 0x44A430 are not button handlers either (they dismiss the
// crew of a siege weapon and toggle a gate under the cursor). So "the command
// bar" of RTS is: (1) the order cursor under the mouse, (2) the drag-select
// rectangle, (3) selection marks on the units, and (4) a count / group
// readout [C: i37 sec 10, none in the 2-D layer]. The
// orders themselves (move / attack / follow / push) are issued by
// internal/input/rts.go; RTSOrder is the layer-neutral name of them.

// RTSOrder is an order kind under the cursor.
type RTSOrder int

const (
	OrderNone          RTSOrder = iota // nothing selected or nothing pickable: POINT00
	OrderMove                          // ground / friendly: MOVTO00 (RTS_MOVE_TO, task 12)
	OrderMoveCtrl                      // ctrl held: kind 0xE (task 19)
	OrderRefused                       // CMOVTO00: refused move marker (kind 7)
	OrderAttack                        // hostile unit/item (tasks 13 / 17)
	OrderFollow                        // friendly squad leader (task 10)
	OrderAssignTo                      // ASSTO_00: hover kind 6
	OrderAssign                        // ASSIGN01: assign units to a leader (hover kind 7)
	OrderAssignRefused                 // CASSTO00 (kinds 9 / 0xB)
	OrderBarracks                      // BARR01: enter a barracks (kind 0xF)
	OrderWeapon                        // WEAPON00: push a siege weapon (task 15, kind 0x10)
	OrderIron                          // IRON01 (kind 0x11)
	OrderWood                          // WOOD01 (kind 0x12)
)

// AttackClass picks the attack cursor family from the first selected unit's
// type id [C: i37 sec 10]. There is no AxeAtt family in the executable.
type AttackClass int

const (
	AttackInfantry AttackClass = iota // INFATT00
	AttackHeavy                       // HVYATT00
	AttackArcher                      // ARCATT00
)

// AttackClassOf maps the unit type id (type+2) to the family: 1 infantry; 2, 3,
// 4 heavy; 5, 6 archer; 7 keeps the previous cursor (keep = true); anything
// else, and no valid unit (id <= 0), infantry.
func AttackClassOf(typeID int) (c AttackClass, keep bool) {
	switch typeID {
	case 2, 3, 4:
		return AttackHeavy, false
	case 5, 6:
		return AttackArcher, false
	case 7:
		return AttackInfantry, true
	}
	return AttackInfantry, false
}

// cursorSprite is the first frame of the cursor of an order.
func cursorSprite(o RTSOrder, c AttackClass) string {
	switch o {
	case OrderMove, OrderMoveCtrl:
		return "MovTo00"
	case OrderRefused:
		return "CMovTo00"
	case OrderAttack:
		return [...]string{"InfAtt00", "HvyAtt00", "ArcAtt00"}[c]
	case OrderFollow:
		return "follow01"
	case OrderAssignTo:
		return "AssTo_00"
	case OrderAssign:
		return "assign01"
	case OrderAssignRefused:
		return "CAssTo00"
	case OrderBarracks:
		return "barr01"
	case OrderWeapon:
		return "weapon00"
	case OrderIron:
		return "iron01"
	case OrderWood:
		return "wood01"
	}
	return "Point00"
}

// CursorFrameMs is the cursor animation step (0x442EF0: every 0x32 ms).
const CursorFrameMs = 50

// CursorSprite resolves the animated frame of the order's cursor at the given
// time: the trailing number is incremented every 50 ms and wraps when the next
// frame does not exist [C].
func CursorSprite(a Assets, o RTSOrder, c AttackClass, ms int64) string {
	first := cursorSprite(o, c)
	i := len(first)
	for i > 0 && first[i-1] >= '0' && first[i-1] <= '9' {
		i--
	}
	base, digits := first[:i], first[i:]
	start, _ := strconv.Atoi(digits)
	n := 0
	for {
		name := base + padDigits(start+n, len(digits))
		if _, ok := a.Sprite(TableRTSIcon, name); !ok {
			break
		}
		n++
	}
	if n <= 1 {
		return first
	}
	return base + padDigits(start+int(ms/CursorFrameMs)%n, len(digits))
}

func padDigits(n, w int) string {
	s := strconv.Itoa(n)
	return strings.Repeat("0", max(0, w-len(s))) + s
}

// cursorHot is the offset of the hot spot inside the sprite: names starting
// with POINT hang from the corner, every other cursor is centred on the
// pointer with its own width and height [C: i37 sec 10].
func cursorHot(name string, w, h int) (dx, dy int) {
	if strings.HasPrefix(strings.ToUpper(name), "POINT") {
		return 0, 0
	}
	return -w / 2, -h / 2
}

// RTSModel is the RTS overlay.
type RTSModel struct {
	Order     RTSOrder
	Attack    AttackClass
	CursorX   int
	CursorY   int
	ElapsedMs int64
	Drag      *Rect // the drag-select rectangle, nil when not dragging
}

// dragLine is the drag outline: white, alpha 0xCC, 1 px, no fill (DAT_00A33724, 0x633070) [C: i37 sec 10].
var dragLine = color.NRGBA{255, 255, 255, 0xCC}

// BuildRTS draws the RTS layer: the drag outline and (last, on top) the order cursor.
func BuildRTS(a Assets, l Layout, m *RTSModel) *DrawList {
	out := &DrawList{}
	if m.Drag != nil && m.Drag.W > 0 && m.Drag.H > 0 {
		box(out, LayerHUD, *m.Drag, dragLine)
	}
	name := CursorSprite(a, m.Order, m.Attack, m.ElapsedMs)
	if row, ok := a.Sprite(TableRTSIcon, name); ok {
		dx, dy := cursorHot(name, row.Width, row.Height)
		out.Sprite(LayerHUD, TableRTSIcon, name, m.CursorX+dx, m.CursorY+dy)
	}
	return out
}

// box outlines r with 1 px lines.
func box(out *DrawList, layer int, r Rect, c color.NRGBA) {
	out.Rect(layer, r.X, r.Y, r.W, 1, c)
	out.Rect(layer, r.X, r.Y+r.H-1, r.W, 1, c)
	out.Rect(layer, r.X, r.Y, 1, r.H, c)
	out.Rect(layer, r.X+r.W-1, r.Y, 1, r.H, c)
}

// DragRect normalises the drag corners to a rectangle (nil when empty).
func DragRect(x0, y0, x1, y1 int) *Rect {
	r := Rect{min(x0, x1), min(y0, y1), abs(x1 - x0), abs(y1 - y0)}
	if r.W == 0 && r.H == 0 {
		return nil
	}
	return &r
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
