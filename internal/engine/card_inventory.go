package engine

import (
	"encoding/binary"
	"math"
	"sort"
	"strings"

	"joanofarc/internal/entities"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/ui"
)

// The F1 card's live state and input (0x6F7780 card, 0x6D8AC0 inventory,
// 0x6F0A90 combo page) [C: docs/ghidra/i29-inventory-card.md]. The card shows
// the controlled hero; the unit's equipment object is decoded into a
// ui.InvData every frame and written back when the inventory changed it.

// cardState is the card object's state kept across frames (the models are
// rebuilt every frame).
type cardState struct {
	inv       ui.InvState
	right     ui.CardRight
	open      bool  // the card was open last frame
	openMs    int64 // real time the card opened (toggle blink phase)
	leftDown  bool
	rightDown bool
	// tapUp is a latched short tap (pressed and released between two polls):
	// it was a press this frame, its release is delivered on the next frame.
	tapUp     bool
	mx, my    int     // cursor in canvas pixels
	winX      float64 // cursor in window pixels (world picking)
	winY      float64
	movedMs   int64 // real time the cursor last moved (card tooltip delay)
	knownDrag bool  // scroll-bar drag latched by a press inside the band
	knownTop  int   // known-list scroll offset (+0x427F)
	learnTop  int   // learnable-list scroll offset (+0x44E0)
	shown     int32 // card +0x6AF: the unit the card shows (0 = the controlled hero)

	gp    *resources.GameplayConfig
	gpTry bool
}

// Equipment record field offsets: {+0 id, +2 count, +4 level, +6/+0xA/+0xE
// extras} for slots and containers, plus {+0x12 w, +0x13 h, +0x15 col,
// +0x16 row} for container entries [C i29 1.2].
const (
	eqOffCount = 2
	eqOffLevel = 4
	eqOffExtra = 6
	eqOffW     = 0x12
	eqOffH     = 0x13
	eqOffCol   = 0x15
	eqOffRow   = 0x16
)

func decodeEntry(b []byte) ui.InvEntry {
	e := ui.InvEntry{
		ID:    int(int16(binary.LittleEndian.Uint16(b[0:]))),
		Count: int(int16(binary.LittleEndian.Uint16(b[eqOffCount:]))),
		Level: int(int16(binary.LittleEndian.Uint16(b[eqOffLevel:]))),
	}
	for i := range e.Extra {
		e.Extra[i] = binary.LittleEndian.Uint32(b[eqOffExtra+4*i:])
	}
	return e
}

func encodeEntry(b []byte, e ui.InvEntry) {
	binary.LittleEndian.PutUint16(b[0:], uint16(int16(e.ID)))
	binary.LittleEndian.PutUint16(b[eqOffCount:], uint16(int16(e.Count)))
	binary.LittleEndian.PutUint16(b[eqOffLevel:], uint16(int16(e.Level)))
	for i, v := range e.Extra {
		binary.LittleEndian.PutUint32(b[eqOffExtra+4*i:], v)
	}
}

// invContainers maps InvData container zones to Equipment.Containers.
var invContainers = [3]int{ui.InvZoneBelt, ui.InvZoneBag, ui.InvZoneTroop}

func invList(d *ui.InvData, zone int) *[]ui.InvEntry {
	switch zone {
	case ui.InvZoneBelt:
		return &d.Belt
	case ui.InvZoneTroop:
		return &d.Troop
	}
	return &d.Bag
}

// decodeInventory builds the card's view of a unit's equipment (nil when the
// unit has none).
func decodeInventory(eq *entities.Equipment, items *resources.ItemCatalogue, unitType string) *ui.InvData {
	if eq == nil {
		return nil
	}
	d := &ui.InvData{Items: items, UnitType: unitType, HasBelt: eq.Containers[0] != nil, HasTroop: eq.Containers[2] != nil}
	for i := range eq.Equipped {
		if r := eq.Equipped[i]; r != nil {
			e := decodeEntry(r[:])
			d.Slots[i] = &e
		}
	}
	for ci, zone := range invContainers {
		c := eq.Containers[ci]
		if c == nil {
			continue
		}
		l := invList(d, zone)
		c.Items.ForEachLive(func(recno int32, rec *[entities.ContainerItemRecSize]byte) {
			e := decodeEntry(rec[:])
			e.W, e.H = int(rec[eqOffW]), int(rec[eqOffH])
			e.Col, e.Row = int(rec[eqOffCol]), int(rec[eqOffRow])
			e.Index = int(recno)
			*l = append(*l, e)
		})
	}
	return d
}

// encodeInventory writes a changed InvData back into the equipment object:
// slot records, removed / updated / new container entries (new containers are
// allocated on first use), and the pointer-as-flag words of the header.
func encodeInventory(eq *entities.Equipment, d *ui.InvData) {
	for i := range eq.Equipped {
		off := entities.EquippedSlotPtrOffsets[i]
		if d.Slots[i] == nil {
			eq.Equipped[i] = nil
			binary.LittleEndian.PutUint32(eq.Raw[off:], 0)
			continue
		}
		if eq.Equipped[i] == nil {
			eq.Equipped[i] = &[entities.EquippedItemRecSize]byte{}
		}
		encodeEntry(eq.Equipped[i][:], *d.Slots[i])
	}
	removed := [3][]int{d.RemovedFromBelt, d.RemovedFromBag, d.RemovedFromTroop}
	for ci, zone := range invContainers {
		l := *invList(d, zone)
		c := eq.Containers[ci]
		if c == nil {
			if len(l) == 0 {
				continue
			}
			c = entities.NewContainer(entities.ContainerDims[ci])
			eq.Containers[ci] = c
		}
		for _, r := range removed[ci] {
			c.Items.Delete(int32(r))
		}
		for _, e := range l {
			var rec *[entities.ContainerItemRecSize]byte
			if e.Index != 0 {
				rec, _ = c.Items.Get(int32(e.Index))
			}
			if rec == nil {
				var nr [entities.ContainerItemRecSize]byte
				recno := c.Items.Add(nr)
				rec, _ = c.Items.Get(recno)
			}
			encodeEntry(rec[:], e)
			rec[eqOffW], rec[eqOffH] = byte(e.W), byte(e.H)
			rec[eqOffCol], rec[eqOffRow] = byte(e.Col), byte(e.Row)
		}
	}
	eq.SyncPointers()
}

// cardRec is the recno of the unit the card shows: the unit a world click
// switched it to (card_switch.go), else the controlled hero.
func (h *hudRuntime) cardRec(ps *playSession) int32 {
	if h.card.shown > 0 && ps.mp != nil {
		if _, ok := ps.mp.ents.Units.Get(h.card.shown); ok {
			return h.card.shown
		}
	}
	return ps.recno
}

// cardUnit is the unit the card shows.
func (h *hudRuntime) cardUnit(ps *playSession) *entities.Unit {
	if rec := h.cardRec(ps); rec != ps.recno {
		u, _ := ps.mp.ents.Units.Get(rec)
		return u
	}
	return h.hero(ps)
}

// cardItems is the item catalogue of the running mission.
func (h *hudRuntime) cardItems(ps *playSession) *resources.ItemCatalogue {
	if ps.mp.script != nil && ps.mp.script.items != nil {
		return ps.mp.script.items
	}
	if ps.cb != nil {
		return ps.cb.items
	}
	return nil
}

// invData decodes the card unit's equipment.
func (h *hudRuntime) invData(ps *playSession, u *entities.Unit) *ui.InvData {
	if u == nil {
		return nil
	}
	items := h.cardItems(ps)
	if items == nil {
		return nil
	}
	typ := ""
	if ps.mp.script != nil {
		typ = unitCode(ps.mp.script, u)
	}
	return decodeInventory(u.Equipment, items, typ)
}

// cardBegin resets the per-opening state when the card opens.
func (c *cardState) begin(now int64) {
	if c.open {
		return
	}
	*c = cardState{gp: c.gp, gpTry: c.gpTry, open: true, openMs: now, right: ui.RightInventory,
		inv: ui.InvState{HoverIdx: -1, MovedMs: now}, movedMs: now}
}

// cardLocked is 0x6DE1D0 == 0: an item is on the cursor or a press is
// pending, so the card ignores Esc, the page keys and its own buttons.
func (h *hudRuntime) cardLocked() bool {
	return h.pages.Current == ui.PageCard && h.card.open && h.card.inv.Holding()
}

// cardInput is the per-frame card handler (0x6F7780 and the page handler).
func (h *hudRuntime) cardInput(in platform.InputSnapshot, ps *playSession) {
	c := &h.card
	now := h.e.Clock.RealTimeMS
	c.begin(now)
	if ps == nil || h.e.Window == nil {
		return
	}
	down, rdown := in.MouseDown[platform.MouseLeft], in.MouseDown[platform.MouseRight]
	press := in.MouseClicked(platform.MouseLeft, c.leftDown)
	release := (!down && c.leftDown) || (c.tapUp && !down)
	rpress := in.MouseClicked(platform.MouseRight, c.rightDown)
	// A latched tap (press and release between two polls) is the press now
	// and the release next frame, as a click spread over two polls.
	c.tapUp = press && !down
	c.leftDown, c.rightDown = down, rdown
	c.winX, c.winY = in.MouseX, in.MouseY
	fw, fh := h.e.Window.FramebufferSize()
	if x, y, ok := ui.Default.WindowToCanvas(float32(in.MouseX), float32(in.MouseY), fw, fh, h.e.Rules.WidescreenUI); ok {
		if int(x) != c.mx || int(y) != c.my {
			c.movedMs = now
		}
		c.mx, c.my = int(x), int(y)
	}
	u := h.cardUnit(ps)
	if u == nil {
		h.cardSwitch(ps, press)
		return
	}
	// Buttons fire on the press edge [H: 0x6218C0 may report the release].
	if !c.inv.Holding() && press {
		if row := ui.CardRowAt(h.assets, c.mx, c.my); row >= 0 && entities.UnitXPPoints(u) != 0 &&
			ui.CardAddRect(row).Contains(float32(c.mx), float32(c.my)) {
			h.upgradeAttribute(ps, u, ui.CardUpgradeID[row])
			return
		}
		if ui.CardToggleRect.Contains(float32(c.mx), float32(c.my)) {
			if c.right == ui.RightInventory {
				c.right = ui.RightCombo
			} else {
				c.right = ui.RightInventory
			}
			return
		}
	}
	if h.cardSwitch(ps, press) { // after the buttons, before the pages (0x6F7780 l.92)
		return
	}
	if c.right == ui.RightCombo {
		if press {
			h.comboClick(ps, u)
		}
		// Known-list scroll bar (0x62C930): a press inside the band latches the
		// drag; while the button is down the value follows the mouse y whatever
		// the x; the release clears it.
		if press && ui.ComboKnownTrack(h.assets).Contains(float32(c.mx), float32(c.my)) {
			c.knownDrag = true
		}
		if !down || release {
			c.knownDrag = false
		} else if c.knownDrag {
			c.knownTop = h.comboModel(ps, u).KnownScrollAt(c.my)
		}
		return
	}
	c.knownDrag = false
	d := h.invData(ps, u)
	if d == nil {
		return
	}
	host := &cardHost{h: h, ps: ps, u: u, d: d}
	c.inv.Frame(ui.InvInput{X: c.mx, Y: c.my, NowMs: now, LeftDown: down, LeftPress: press, LeftRelease: release,
		RightPress: rpress, Gate: h.cardGate(ps, u)}, d, host)
	if d.Dirty {
		h.applyInventory(ps, u, d)
	}
}

// applyInventory writes the frame's changes back and refreshes the combat
// mirror when a weapon slot changed. The weapon model re-attach of 0x50C4F0
// (0x50A480) is model attachment only (0x50C4F0, confirmed cosmetic) and is
// reduced to refreshEquipment.
func (h *hudRuntime) applyInventory(ps *playSession, u *entities.Unit, d *ui.InvData) {
	if u.Equipment == nil {
		u.Equipment = &entities.Equipment{}
	}
	encodeInventory(u.Equipment, d)
	if d.WeaponsChanged {
		ps.refreshEquipment(int(h.cardRec(ps)))
	}
}

// cardHost implements ui.InvHost for the card unit.
type cardHost struct {
	h  *hudRuntime
	ps *playSession
	u  *entities.Unit
	d  *ui.InvData
}

func (c *cardHost) Sound(code string) { c.ps.audio.playCode(code) }

func (c *cardHost) cu() *cunit {
	if c.ps.cb == nil {
		return nil
	}
	return c.ps.cb.get(int(c.h.cardRec(c.ps)))
}

// Drink runs the combat sim's potion handler on the hero (0x50B4F0 /
// 0x50BA00 / 0x50BCD0); with ignoreFull false a full pool refuses the drink.
func (c *cardHost) Drink(it ui.ItemInfo, ignoreFull bool) bool {
	cu := c.cu()
	if cu == nil {
		return false
	}
	cb := c.ps.cb
	if !ignoreFull {
		switch it.Type {
		case ui.ItemTypePotionBlu:
			if cu.ep >= cb.effMaxE(cu) {
				return false
			}
		case ui.ItemTypePotionRed:
			if cu.hp >= cb.effMaxH(cu) {
				return false
			}
		}
	}
	if !cb.drink(cu, it.Type, it.Def.Damage) {
		return false
	}
	if s := it.Def.Sound; s != "" && !strings.EqualFold(s, "none") {
		c.ps.audio.playCodeAt(s, cb.pos(cu))
	}
	return true
}

// WearArmour is the class 0x10 right-click: a better Defense replaces the
// worn armour value (+0x15D) and the armour item id +0x15F. The model variant
// (0x511060) is not ported (0x511060 swaps the actor model: cosmetic).
func (c *cardHost) WearArmour(it ui.ItemInfo) {
	if int(c.u.ArmorLevel) >= it.Def.Defense {
		return
	}
	c.u.ArmorLevel = int16(it.Def.Defense)
	// +0x15F = the armour item id (0x6D8AC0 l.199 / l.266), read by the strip
	// portrait (0x6F9B60) [C i67 Q2].
	if c.h != nil {
		if items := c.h.cardItems(c.ps); items != nil {
			binary.LittleEndian.PutUint16(c.u.Raw[entities.UnitOffArmorID:], uint16(int16(items.IDByCode(it.Def.Code))))
		}
	}
	binary.LittleEndian.PutUint16(c.u.Raw[entities.UnitOffArmorLevel:], uint16(it.Def.Defense))
	if cu := c.cu(); cu != nil {
		cu.armour = it.Def.Defense
	}
}

// ViewLetter opens the letter view of the item (0x6E0B70 + 0x6E0900): the
// script's letter modal with the item as its text source; it stays open until
// the player closes it [H: Since far in the future].
func (c *cardHost) ViewLetter(it ui.ItemInfo) {
	sc := c.ps.mp.script
	if sc == nil {
		return
	}
	ws := sc.State()
	ws.Letter = gscript.Modal{Open: true, Since: math.MaxInt64}
	ws.LetterItem = it.ID
}

// Socketed posts MESSAGE 4 (sword socketed, %1s = the cross name).
func (c *cardHost) Socketed(cross ui.ItemInfo) {
	c.h.attentionMessage(4, cross.Def.Raw["name"])
}

// GiveTo is the release over another unit: 0x6FFD90 (this = 0xA4D618, dis
// 0x6DB59B) picks the hero-strip portrait under the release point
// (stripPick), not a world unit; it must have ranking +0x104 > 3, prisoner byte +0x2E1 == 0,
// +0x2F == 0, lie inside the zoom-0 minimap window around the hero
// (0x717A90) and accept the item through 0x495F40 (0x6D8AC0 l.871-879).
func (c *cardHost) GiveTo(x, y int, e ui.InvEntry) (hit, stored bool) {
	ps := c.ps
	if ps.pv == nil || ps.mp == nil {
		return false, false
	}
	rec, ok := ps.stripPick(x, y)
	if !ok {
		return false, false
	}
	t, ok := ps.mp.ents.Units.Get(rec)
	if !ok {
		return false, false
	}
	pos := ps.pos
	if rec != ps.recno && ps.cb != nil {
		if v := ps.cb.get(int(rec)); v != nil {
			pos = ps.cb.pos(v)
		}
	}
	if int32(binary.LittleEndian.Uint32(t.Raw[entities.UnitOffTier:])) <= 3 || t.Raw[unitOffPrisoner] != 0 || t.Raw[0x2F] != 0 ||
		!c.h.minimapWindow(ps, pos) {
		return true, false
	}
	d := c.d
	if rec != c.h.cardRec(ps) {
		d = c.h.invData(ps, t)
		if d == nil {
			return true, false
		}
	}
	if d.AddItem(e.ID, e.Level, e.Count, e.Extra) == 0 {
		return true, false
	}
	if d != c.d {
		if sc := ps.mp.script; sc != nil && sc.unitsHost != nil {
			sc.noteUnique(e.ID) // 0x6D8AC0 -> 0x495F40 -> 0x472620 (unique_drop.go)
		}
		if t.Equipment == nil {
			t.Equipment = &entities.Equipment{}
		}
		encodeInventory(t.Equipment, d)
		ps.refreshEquipment(int(rec))
	}
	return true, true
}

// DropGround is 0x512830 (ground_drop.go): the item is spawned beside the hero.
func (c *cardHost) DropGround(e ui.InvEntry) bool { return c.h.dropToGround(c.ps, e) }

// cardGate is the inventory gate of 0x6D8AC0 l.141-144: the card unit's
// prisoner byte +0x2E1 == 0 (0x432B90, dis 0x6D8BDF), its +0x2F byte == 0
// and its position inside the minimap window (0x717A90).
func (h *hudRuntime) cardGate(ps *playSession, u *entities.Unit) bool {
	return u.Raw[unitOffPrisoner] == 0 && u.Raw[0x2F] == 0 && h.minimapWindow(ps, h.cardPos(ps))
}

// cardPos is the card unit's position (the hero's own while it shows the hero).
func (h *hudRuntime) cardPos(ps *playSession) [3]float32 {
	rec := h.cardRec(ps)
	if rec == ps.recno || ps.cb == nil {
		return ps.pos
	}
	if cu := ps.cb.get(int(rec)); cu != nil {
		return ps.cb.pos(cu)
	}
	return ps.pos
}

// minimapWindow is 0x717A90: the point lies inside the zoom-0 minimap window
// around the hero (|ftol(x - hx)| < ex/2 and |ftol(y - hy)| < ey/2); true
// when the minimap has no tiles (minimap off). 0x717A90 returns 1 when
// minimap +0xE == 0 (no stage map, the "extents missing" case) or the stage
// index is invalid, and 0 when the bound unit (the controlled hero, +0x13)
// is not a valid record (0x428B70), before the window test [C i69 Q8].
func (h *hudRuntime) minimapWindow(ps *playSession, p [3]float32) bool {
	wx, wy := h.worldW, h.worldH
	ex, ey, ok := ui.MinimapZoom0Extents(h.assets, h.stage, wx, wy)
	if !ok {
		return true
	}
	if !ps.heroRecordValid() {
		return false
	}
	dx, dy := int32(p[0]-ps.pos[0]), int32(p[1]-ps.pos[1])
	abs := func(v int32) int32 {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(dx) < int32(ex)>>1 && abs(dy) < int32(ey)>>1
}

// heroRecordValid is 0x428B70 == 0 for the controlled unit: its record slot
// is valid (not a death test) [C i69 Q8]. Without a population (test rigs)
// it counts as valid.
func (ps *playSession) heroRecordValid() bool {
	if ps.mp == nil || ps.mp.ents == nil {
		return true
	}
	_, ok := ps.mp.ents.Units.Get(ps.recno)
	return ok
}

// gameplay is the GAMEPLAY.INI config (STR_HP / DEF_HP and the *_PER steps).
func (c *cardState) gameplay(h *hudRuntime) *resources.GameplayConfig {
	if c.gp == nil && !c.gpTry && h.e.FS != nil {
		c.gpTry = true
		c.gp, _ = resources.LoadGameplay(h.e.FS, false)
	}
	return c.gp
}

// upgradeAttribute is 0x50D640(id, 0, 0): one attribute point buys
// STR_PER strength (and STR_PER*STR_HP max HP), DEX_PER dexterity, DEF_PER
// defense (and DEF_PER*DEF_HP max HP), LDS_PER leadership, HP_PER max HP or
// EP_PER max EP. A raised maximum raises the current value by the same delta
// (0x45B720 / 0x45BBA0), which have no 1..999 clamp (only unit_add_* clamps) [C i50 #1].
func (h *hudRuntime) upgradeAttribute(ps *playSession, u *entities.Unit, id int) {
	gp := h.card.gameplay(h)
	if gp == nil {
		return
	}
	raw := func(k string) int { return atoi(gp.Raw[k]) }
	addMaxHP := func(n int) {
		u.BaseMaxHP += int32(n)
		if n > 0 {
			u.HP += int32(n)
		}
	}
	add16 := func(off, n int) {
		v := int16(binary.LittleEndian.Uint16(u.Raw[off:])) + int16(n)
		binary.LittleEndian.PutUint16(u.Raw[off:], uint16(v))
	}
	switch id {
	case 1:
		add16(offStrength, int(gp.StrPer))
		addMaxHP(int(gp.StrPer) * raw("STR_HP"))
	case 2:
		add16(offDexterity, int(gp.DexPer))
	case 3:
		u.Defense += gp.DefPer
		addMaxHP(int(gp.DefPer) * raw("DEF_HP"))
	case 5:
		u.Leadership += gp.LdsPer
	case 6:
		addMaxHP(int(gp.HPPer))
	case 7:
		u.MaxEnergy += int32(gp.EPPer)
		if gp.EPPer > 0 {
			u.Energy += int32(gp.EPPer)
		}
	default:
		return
	}
	add16(entities.UnitOffXPPoints, -1)
	u.SyncToRaw()
	if ps.cb != nil {
		if cu := ps.cb.get(int(h.cardRec(ps))); cu != nil {
			ps.cb.refreshStats(cu)
			cu.hp, cu.ep = int(u.HP), int(u.Energy)
		}
	}
}

// ---- combo page ----

// upKind is 0x531BA0: the UPITEM Type name to the skill kind.
func upKind(t string) int {
	names := []string{"", "STRENGTH", "DEXTERITY", "DEFENSE", "", "LEADERSHIP", "HIT_POINT", "ENERGY_POINT", "",
		"NEW_COMBO", "JUMP_ATTACK_B", "DOWN_ATTACK", "RUSH_ATTACK", "ENERGY_ATTACK", "RANGE_ATTACK", "HORSE_ATTACK_A", "HORSE_ATTACK_B"}
	for i, n := range names {
		if n != "" && strings.EqualFold(n, strings.TrimSpace(t)) {
			return i
		}
	}
	return 0
}

// skills returns a copy of the card unit's skill table (unit +0x1AA, per
// unit, i46 3) and the UPITEM rows; storeUnitSkills writes a change back.
func (h *hudRuntime) skills(ps *playSession, u *entities.Unit) (*entities.SkillTable, []resources.UpItemRow) {
	sc := ps.mp.script
	if sc == nil || sc.unitsHost == nil || u == nil {
		return nil, nil
	}
	uh := sc.unitsHost
	if uh.std == nil && !uh.stdTry && uh.fsys != nil {
		uh.stdTry = true
		uh.std, _ = resources.LoadSTDSet(uh.fsys)
	}
	if uh.std == nil {
		return unitSkills(u), nil
	}
	return unitSkills(u), uh.std.UpItem
}

// comboModel is 0x6F0FE0: the skill table sorted by display name, kinds
// 9..0x10 only; known = slots == taken, learnable = slots > 0, slots !=
// taken and the prerequisite (def +0x5D) empty or the code (+0x46, Para1)
// of a known entry. The bound key names of 0x4CB5B0 come from key_names.go.
func (h *hudRuntime) comboModel(ps *playSession, u *entities.Unit) *ui.ComboModel {
	c := &h.card
	m := &ui.ComboModel{KnownScroll: c.knownTop, LearnScroll: c.learnTop, MouseX: c.mx, MouseY: c.my, MouseDown: c.leftDown}
	if u != nil {
		m.ComboPoints = entities.UnitComboPoints(u)
	}
	st, rows := h.skills(ps, u)
	if st == nil || rows == nil {
		return m
	}
	type ent struct {
		idx int
		e   entities.SkillEntry
		row resources.UpItemRow
	}
	var list []ent
	for i, e := range st.Entries {
		if e.Item < 1 || e.Item > len(rows) {
			continue
		}
		r := rows[e.Item-1]
		if k := upKind(r.Type); k < 9 || k > 0x10 {
			continue
		}
		list = append(list, ent{i, e, r})
	}
	sort.SliceStable(list, func(a, b int) bool { return list[a].row.Desc < list[b].row.Desc })
	known := map[string]bool{}
	for _, x := range list {
		if x.e.Slots == x.e.Taken {
			m.Known = append(m.Known, ui.ComboRow{Index: x.idx, Name: x.row.Desc, Level: x.e.Learned, Keys: h.comboKeys(ps, upKind(x.row.Type))})
			known[strings.ToUpper(strings.TrimSpace(x.row.Para1))] = true
		}
	}
	for _, x := range list {
		req := strings.ToUpper(strings.TrimSpace(x.row.Require))
		if x.e.Slots > 0 && x.e.Slots != x.e.Taken && (req == "" || known[req]) {
			m.Learnable = append(m.Learnable, ui.LearnRow{Index: x.idx, Name: x.row.Desc, Cost: x.row.Cost})
		}
	}
	m.KnownScroll = min(m.KnownScroll, max(0, len(m.Known)-ui.ComboKnownRows))
	m.LearnScroll = min(m.LearnScroll, max(0, len(m.Learnable)-ui.ComboLearnRows))
	return m
}

// comboClick is 0x6F0A90's click part: ADD -> 0x50D640(8, 0, entry):
// learned++ and one combo point; LEARN -> 0x4949F0: the cost is paid from the
// combo points (combo kinds) when affordable and taken < slots, then taken++;
// the learnable offset resets to 0.
func (h *hudRuntime) comboClick(ps *playSession, u *entities.Unit) {
	m := h.comboModel(ps, u)
	act := m.ComboClick(h.card.mx, h.card.my)
	h.card.learnTop = m.LearnScroll
	h.card.knownTop = m.KnownScroll // the known-list arrows
	st, rows := h.skills(ps, u)
	if st == nil {
		return
	}
	points := entities.UnitComboPoints(u)
	setPoints := func(n int) {
		binary.LittleEndian.PutUint16(u.Raw[entities.UnitOffComboPoints:], uint16(int16(n)))
	}
	switch {
	case act.Add >= 0 && act.Add < len(st.Entries):
		st.Entries[act.Add].Learned++
		setPoints(points - 1)
	case act.Learn >= 0 && act.Learn < len(st.Entries):
		e := &st.Entries[act.Learn]
		cost := 0
		if e.Item >= 1 && e.Item <= len(rows) {
			cost = rows[e.Item-1].Cost
		}
		if points >= cost && e.Taken < e.Slots {
			e.Taken++
			setPoints(points - cost)
			h.card.learnTop = 0
		}
	}
	storeUnitSkills(u, st)
}

// cardFill adds the live parts of the card model: cursor, inventory, combo
// page, toggle blink.
func (h *hudRuntime) cardFill(ps *playSession, u *entities.Unit, m *ui.CardModel) {
	c := &h.card
	now := h.e.Clock.RealTimeMS
	c.begin(now)
	m.Right = c.right
	m.MouseX, m.MouseY, m.MouseDown = c.mx, c.my, c.leftDown
	m.NowMs, m.MovedMs = now, c.movedMs
	m.HoverRow = ui.CardRowAt(h.assets, c.mx, c.my)
	m.ToggleGlow = ui.ToggleGlowAt(c.right, m.ComboPoints, c.openMs, now)
	if c.right == ui.RightCombo {
		m.Combo = h.comboModel(ps, u)
		return
	}
	m.Inventory = &ui.InventoryModel{Data: h.invData(ps, u), State: &c.inv, NowMs: now}
}

// cardClosed ends the card's opening. The card cannot close with an item on
// the cursor through its own keys; when something else closes it (a modal)
// the held item is stored back into the unit's inventory [H: the original
// keeps it on the inventory object until the next opening].
func (h *hudRuntime) cardClosed(ps *playSession) {
	c := &h.card
	if !c.open {
		return
	}
	c.open = false
	if c.inv.Held.ID == 0 || ps == nil {
		return
	}
	if u := h.cardUnit(ps); u != nil {
		if d := h.invData(ps, u); d != nil {
			e := c.inv.Held
			if d.AddItem(e.ID, e.Level, e.Count, e.Extra) != 0 {
				h.applyInventory(ps, u, d)
			}
		}
	}
	c.inv = ui.InvState{HoverIdx: -1}
}
