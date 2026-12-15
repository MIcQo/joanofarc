package engine

import (
	"math"
	"strings"

	"joanofarc/internal/entities"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/savecompat"
	"joanofarc/internal/ui"
)

// Facility screens in play: the barrack (recruit) and workshop screens the
// INTERACT key opens inside a facility, and the armory shown when the
// controlled hero first acquires a ShowArmoryInterface item
// (docs/ghidra/i30d G3, i31 4.3-4.4, i32 1.3-1.4, i36 3.5, i41 1.2; the
// screens are internal/ui barrack.go, workshop.go, armory.go).
//
// Openers [C]: the hero controller 0x4343E0 calls 0x43BFE0 (barrack) and
// 0x43C080 (workshop) when the interact chain found nothing. 0x43BFE0 opens
// 0x6C0310(1) for the highest-recno RECRUIT facility (class 3, 0x514B80)
// whose owner place nation (+0x26) is the hero's and whose box holds the
// hero; 0x43C080 does the same for a WORKSHOP (class 0x10, 0x5156D0) and, for
// fund modes 1 / 2, also needs the hero to be ALENCON within 1024 of the
// facility. Both openers run unconditionally (0x4343E0 l.148-149), the
// workshop after the barrack, and each opens its own screen, so both can be
// open at once [S: i56 row 15].

// facilityOpen is the INTERACT request picked up by the HUD: the RECRUIT and
// the WORKSHOP facility recno (0 = none).
type facilityOpen struct {
	Barrack, Workshop int
	// Leader is the barrack screen's unit A48959: the hero for the INTERACT
	// opener 0x43BFE0, the squad unit (0 = none) for the RTS click 0x440B30.
	Leader int32
}

// armoryOpen is an armory request: the item type and its level (0x6BBC90).
type armoryOpen struct{ Type, Level int }

// Facility classes of the openers (savecompat.FacilityClassID).
const (
	facClassRecruit  = 3
	facClassWorkshop = 16
	workshopSlots    = 12   // +0x7D (0x469FA0)
	workshopAlencon  = 1024 // 0x43C080 distance (0x9CFC68)
)

// RecruitListID is search_recruit_list_by_code (gscript.RecruitLister).
func (m *missionScript) RecruitListID(code string) int {
	if m.fac == nil {
		return 0
	}
	return m.fac.recruits.IDByCode(code)
}

// applyWorkshopList is 0x46B840 -> 0x46B730 for a workshop's RECRUIT_LIST:
// every row (max 4, upsert by type, 0x46A6F0) becomes a buildable type with
// the requirement +0xB4 = the row's int column and the build time
// ftol(F * 1000.0) (low 16 bits used by the queue).
func (m *missionScript) applyWorkshopList(f *liveFacility, code string) {
	f.ws.Capacity = workshopSlots
	fr := m.fac
	id := fr.recruits.IDByCode(code)
	l, ok := fr.recruits.ByID(id)
	if !ok || len(l.Rows) == 0 || m.utypes == nil {
		return
	}
	f.listID = id
	f.ws.Location = l.Location
	f.ws.Types = f.ws.Types[:0]
	for _, r := range l.Rows {
		ut, ok := m.utypes.ByCode(r.Code)
		if !ok || ut.ID == 0 {
			continue
		}
		ms := int(int16(int32(float64(r.F) * 1000.0)))
		if len(f.ws.Types) >= recruitMaxRows {
			continue // 0x46A6F0 refuses any call once 4 rows exist, even an overwrite
		}
		if i := f.ws.typeIndex(ut.ID); i >= 0 {
			f.ws.Types[i] = workshopType{Type: ut.ID, Need: r.N, BuildMs: ms}
			continue
		}
		f.ws.Types = append(f.ws.Types, workshopType{Type: ut.ID, Need: r.N, BuildMs: ms})
	}
}

// workshopSpec is the fresh-save input of a WORKSHOP (0x46B840 on the .pla
// tail): pay mode, fund, and the RECRUIT.RES list id and rows of the
// RECRUIT_LIST code with each row's unit type and its Gold (+0x161) [C i63
// Q3.1]. Rows whose code names no unit type are left out [H: 0x46B730 reads
// the type id the list stores].
func (m *missionScript) workshopSpec(recruitList, payTok, resource string) savecompat.WorkshopSpec {
	var w savecompat.WorkshopSpec
	if m == nil {
		return w
	}
	if k, ok := parsePayKind(strings.TrimSuffix(strings.TrimSpace(payTok), ";")); ok {
		w.PayMode = int32(k)
	}
	w.Fund = int32(atoiC(strings.TrimSpace(resource)))
	if m.fac == nil || m.utypes == nil {
		return w
	}
	id := m.fac.recruits.IDByCode(strings.TrimSuffix(strings.TrimSpace(recruitList), ";"))
	l, ok := m.fac.recruits.ByID(id)
	if !ok || len(l.Rows) == 0 {
		return w
	}
	w.ListID = uint32(id)
	for _, r := range l.Rows {
		ut, ok := m.utypes.ByCode(r.Code)
		if !ok || ut.ID == 0 {
			continue
		}
		w.Rows = append(w.Rows, savecompat.WorkshopRowSpec{Type: int16(ut.ID), Gold: int16(unitRawInt(ut, "Gold")), N: int32(r.N), F: r.F})
	}
	return w
}

// syncRecruitFacility reads barrack_set_recruit_list (spawn facility, list
// a, list b) for a RECRUIT facility: the linked facility +0x91 and the list
// +0x81; a new list applies its Level (+0x98, 0x468790) and Population (the
// owner place's pool and max) once.
func (m *missionScript) syncRecruitFacility(f *liveFacility) {
	fs, ok := m.State().Facilities[f.Recno]
	if !ok {
		return
	}
	if fs.Recruit[0] != 0 && m.fac.get(fs.Recruit[0]) != nil {
		f.link = fs.Recruit[0]
	}
	if fs.Recruit[1] == 0 || fs.Recruit[1] == f.listSeen {
		return
	}
	f.listID, f.listSeen = fs.Recruit[1], fs.Recruit[1]
	l, ok := m.fac.recruits.ByID(f.listID)
	if !ok {
		return
	}
	if l.Level > 0 {
		fs.RecruitLevel = l.Level
		m.State().Facilities[f.Recno] = fs
	}
	if p, ok := m.ents.Places.Get(int32(f.Place)); ok && f.Place != 0 && l.Population > 0 {
		wrI32(p.Raw[:], placeOffPoolMax, l.Population)
		wrI32(p.Raw[:], placeOffPool, l.Population)
	}
}

// facilityAt is 0x514B80 / 0x5156D0: the highest-recno facility of a class
// whose owner place has the hero's nation and whose box holds the hero.
func (m *missionScript) facilityAt(class uint16, pos [3]float32, nation int) *liveFacility {
	for i := len(m.fac.list) - 1; i >= 0; i-- {
		f := m.fac.list[i]
		if f.Class != class {
			continue
		}
		p, ok := m.ents.Places.Get(int32(f.Place))
		if !ok || f.Place == 0 || rdI32(p.Raw[:], 0x26) != nation {
			continue
		}
		in := true
		for k := 0; k < 3; k++ {
			if pos[k] < f.Box[k] || pos[k] > f.Box[3+k] {
				in = false
			}
		}
		if in {
			return f
		}
	}
	return nil
}

// facilityScreens is the 0x43BFE0 / 0x43C080 fallback of the interact chain.
func (ps *playSession) facilityScreens(h interactHero) bool {
	sc := ps.mp.script
	if sc == nil || sc.fac == nil {
		return false
	}
	u, ok := sc.ents.Units.Get(int32(h.Recno))
	if !ok {
		return false
	}
	nation := int(u.NationID)
	req := facilityOpen{}
	if sc.fac.open != nil {
		req = *sc.fac.open
	}
	opened := false
	if f := sc.facilityAt(facClassRecruit, h.Pos, nation); f != nil {
		req.Barrack, req.Leader = f.Recno, int32(h.Recno)
		opened = true
	}
	if f := sc.facilityAt(facClassWorkshop, h.Pos, nation); f != nil && f.ws != nil {
		ok := true
		if f.ws.FundMode != PayNormal {
			dx, dy, dz := float64(h.Pos[0]-f.X), float64(h.Pos[1]-f.Y), float64(h.Pos[2]-f.Z)
			ok = strings.EqualFold(unitCode(sc, u), "ALENCON") && math.Sqrt(dx*dx+dy*dy+dz*dz) < workshopAlencon
		}
		if ok {
			req.Workshop = f.Recno
			opened = true
		}
	}
	if opened {
		sc.fac.open = &req
	}
	return opened
}

// GiveItem wraps the equipment store with the armory opener of 0x65C5F0:
// the controlled hero receiving (not the troop variant) a ShowArmoryInterface
// item not yet in the unique registry 0x472A90 registers it (0x4729C0) and
// opens the armory. The ground pickup 0x49DA30 calls armoryRegister.
func (m *missionScript) GiveItem(u, typeID, level, qty int, troop bool) {
	m.unitsHost.GiveItem(u, typeID, level, qty, troop)
	if !troop && qty > 0 && u == m.MainUnit() {
		m.armoryAcquired(typeID, level)
	}
}

// armoryAcquired is the tail of 0x65C5F0 for the controlled hero.
func (m *missionScript) armoryAcquired(typeID, level int) { m.armoryRegister(typeID, level, true) }

// armoryRegister is the shared tail of 0x65C5F0 and the pickup 0x49DA30
// (l.174-199): a ShowArmoryInterface (+0x1E8) item not yet in the armory
// registry list B (0x472A90, linear search of B+0x728) is appended to it
// (0x4729C0); the armory is requested (0x6BBC90) only when open is set (the
// picker is the controlled hero).
func (m *missionScript) armoryRegister(typeID, level int, open bool) {
	if m.fac == nil || m.items == nil {
		return
	}
	d, ok := m.items.ByID(typeID)
	if !ok || !d.ShowArmoryInterface || m.armorySeen(typeID) {
		return
	}
	m.ArmoryGot = append(m.ArmoryGot, uint16(typeID)) // 0x4729C0
	if open {
		m.fac.armory = &armoryOpen{Type: typeID, Level: level}
	}
}

// armorySeen is 0x472A90: typeID is in list B.
func (m *missionScript) armorySeen(typeID int) bool {
	for _, v := range m.ArmoryGot {
		if int16(v) == int16(typeID) {
			return true
		}
	}
	return false
}

// ---- unit type fields the screens show ---------------------------------------

func unitRaw(ut entities.UnitType, key string) string {
	if v, ok := ut.Def.Raw[strings.ToLower(key)]; ok {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(ut.Def.Raw[key])
}

func unitRawInt(ut entities.UnitType, key string) int { return atoiC(unitRaw(ut, key)) }

// unitRanged is type +0x177 >= 1: SRangeWeaponId names an item.
func (m *missionScript) unitRanged(ut entities.UnitType) bool {
	c := unitRaw(ut, "SRangeWeaponId")
	return c != "" && !strings.EqualFold(c, "NONE") && m.ItemTypeID(c) != 0
}

// ---- HUD side ------------------------------------------------------------------

// econScreens is the open facility screens and armory of the HUD. The barrack
// and the workshop are separate interface objects, so both may be open.
type econScreens struct {
	bkFac, wsFac *liveFacility
	bkLeader     int32 // A48959
	ws           *ui.WorkshopModel
	bk           *ui.BarrackModel
	ar           *ui.ArmoryModel
	arView       *armoryPreview // 3-D item preview of the armory (armory_preview.go)
	rightDown    bool
	// closed keeps the frame that closed a screen modal, so its Esc does not
	// also open the ingame menu (cleared by the next econInput).
	closed bool
}

func (e *econScreens) isOpen() bool { return e.ws != nil || e.bk != nil || e.ar != nil }

// modal is true while a screen is open and on the frame that closed it.
func (e *econScreens) modal() bool { return e.isOpen() || e.closed }

// settle marks the frame on which the last screen went away.
func (e *econScreens) settle() {
	if !e.isOpen() {
		*e = econScreens{rightDown: e.rightDown, closed: true}
	}
}

// workshopModel is the open 0x6EA020 over the live workshop.
func (h *hudRuntime) workshopModel(sc *missionScript, f *liveFacility) *ui.WorkshopModel {
	var rows []ui.WorkshopRow
	for _, t := range f.ws.Types {
		ut, ok := sc.utypes.ByID(t.Type)
		if !ok {
			continue
		}
		rows = append(rows, ui.WorkshopRow{Code: ut.Code, Name: unitRaw(ut, "Name"), Gold: unitRawInt(ut, "Gold"),
			Resource: unitRawInt(ut, "Resource"), Ranged: sc.unitRanged(ut), Attack: unitRawInt(ut, "Dexterity"),
			Defense: unitRawInt(ut, "Defense"), Mobility: ut.Def.RunSpeed, Built: t.Built})
	}
	budget := f.ws.Fund
	if f.ws.FundMode == PayNormal {
		budget = sc.State().Gold
	}
	return ui.NewWorkshop(int(f.ws.FundMode), f.ws.Location, budget, f.ws.Capacity, rows)
}

// barrackModel is the open 0x6BDA00 with leader A48959 (0 or an invalid
// unit: no leader).
func (h *hudRuntime) barrackModel(sc *missionScript, ps *playSession, f *liveFacility, leaderRec int32) *ui.BarrackModel {
	sc.syncRecruitFacility(f)
	var rows []ui.BarrackRow
	loc := ""
	if l, ok := sc.fac.recruits.ByID(f.listID); ok {
		loc = l.Location
		for _, r := range l.Rows {
			ut, ok := sc.utypes.ByCode(r.Code)
			if !ok {
				continue
			}
			rows = append(rows, ui.BarrackRow{Code: ut.Code, Name: unitRaw(ut, "Name"), Gold: unitRawInt(ut, "Gold"),
				Ranged: sc.unitRanged(ut), Strength: unitRawInt(ut, "Strength"), Dex: unitRawInt(ut, "Dexterity"),
				Defense: unitRawInt(ut, "Defense")})
		}
	}
	pool, avail := 0, 0
	if p, ok := sc.ents.Places.Get(int32(f.Place)); ok && f.Place != 0 {
		pool = rdI32(p.Raw[:], placeOffPool)
		avail = recruitAvailable(pool, rdI32(p.Raw[:], placeOffPoolMax))
	}
	u, leader := sc.ents.Units.Get(leaderRec)
	var have [6]int
	name, teamMax := "", 20
	if leader {
		name = cString(u.Raw[unitOffLongName : unitOffLongName+0x40])
		have = sc.barrackHave(f, u)
		n := 0
		for _, c := range have {
			n += c
		}
		if ps.cb != nil {
			if cu := ps.cb.get(int(leaderRec)); cu != nil {
				teamMax = ps.cb.troopCapacity(cu, n)
			}
		}
	}
	m := ui.NewBarrack(loc, pool, sc.State().Gold, rows, leader, name, have, teamMax)
	m.Cap = max(0, min(avail, 20)) // 0x6BDA00 +0x72 [C i65 9, dis 0x6BDA93..0x6BDAEE]
	return m
}

// recruitAvailable is the RECRUIT figure trunc(pool - Population * 0.95)
// (place +0x52, +0x56) that the save writes at +0x93 and the barrack screen
// 0x6BDA00 clamps to 0..20 as its slot count +0x72 [C i65 9; S: the recruits
// available now].
func recruitAvailable(pool, population int) int {
	return int(int32(math.Trunc(float64(pool) - float64(population)*0.95)))
}

// barrackSlotOfClass maps a unit class (type +2) to the slot of 0x6BD4B0.
func barrackSlotOfClass(class string) int {
	switch strings.ToUpper(class) {
	case "LIGHT_INFANTRY":
		return 0
	case "HEAVY_INFANTRY":
		return 1
	case "MACEMAN":
		return 2
	case "POLEMAN":
		return 3
	case "ARCHER":
		return 4
	case "CROSSBOW_MAN":
		return 5
	}
	return -1
}

// barrackHave is 0x6BD4B0: per class, the leader's team members, the linked
// facility's queued garrison units of the leader's group and the barrack's
// pending records of that group.
func (m *missionScript) barrackHave(f *liveFacility, leader *entities.Unit) [6]int {
	var have [6]int
	add := func(typ, n int) {
		if ut, ok := m.utypes.ByID(typ); ok {
			if s := barrackSlotOfClass(unitRaw(ut, "UnitClass")); s >= 0 {
				have[s] += n
			}
		}
	}
	if leader.Sub33 != nil {
		for _, r := range teamList(leader.Sub33[:]) {
			if mu, ok := m.ents.Units.Get(int32(r)); ok {
				add(unitTypeID(mu), 1)
			}
		}
	}
	group := rdI16(leader.Raw[:], unitOffGroupID)
	if l := m.fac.get(f.link); l != nil && l.g.Group == group {
		for _, e := range l.g.Queue {
			add(e.Type, e.Count)
		}
	}
	for _, r := range f.pending {
		if r.Group == group {
			add(r.Type, r.N)
		}
	}
	return have
}

// armoryModel is 0x6BA8B0: the item name, the ITEM_DES\ text and the
// expanded Description.
func (h *hudRuntime) armoryModel(sc *missionScript, req *armoryOpen) *ui.ArmoryModel {
	d, ok := sc.items.ByID(req.Type)
	if !ok {
		return nil
	}
	m := &ui.ArmoryModel{Name: itemName(d), Desc: " ", Effect: ui.ItemDescText(d, req.Level)}
	if fn := strings.TrimSpace(d.Raw["detaildescriptionfilename"]); fn != "" && h.e.FS != nil {
		if b, err := h.e.FS.ReadFile("item_des/" + fn); err == nil {
			r := make([]rune, len(b))
			for i, c := range b {
				r[i] = rune(c)
			}
			m.Desc = string(r)
		}
	}
	return m
}

// econInput drives the open facility screens or armory and picks up new
// requests; true while one is open (the world is paused like by the buy
// screen: 0x6C0310 / 0x6ED3E0 / 0x6BA4B0 clear DAT_00A500D2). A screen takes
// input only when its slide has settled (barrack / workshop state 1, armory
// state 2); Esc, CANCEL, Enter and the confirm buttons start the slide-out,
// and the screen goes away (the world resumes) when it ends (econAdvance).
func (h *hudRuntime) econInput(in platform.InputSnapshot, click bool, sc *missionScript, ps *playSession) bool {
	e := &h.sc.econ
	e.closed = false
	fr := sc.fac
	if fr == nil {
		return false
	}
	if fr.armory != nil && e.ar == nil {
		if e.ar = h.armoryModel(sc, fr.armory); e.ar != nil {
			e.ar.Slide = ui.NewArmorySlide()
			e.arView = h.armoryPreviewOf(sc, fr.armory.Type)
		}
	}
	if o := fr.open; o != nil {
		if f := fr.get(o.Barrack); f != nil && e.bk == nil {
			e.bkFac, e.bkLeader, e.bk = f, o.Leader, h.barrackModel(sc, ps, f, o.Leader)
			e.bk.Slide = ui.NewFacSlide(ui.BarrackSlots)
		}
		if f := fr.get(o.Workshop); f != nil && f.ws != nil && e.ws == nil {
			e.wsFac, e.ws = f, h.workshopModel(sc, f)
			e.ws.Slide = ui.NewFacSlide(ui.WorkshopSlots)
		}
	}
	fr.armory, fr.open = nil, nil
	if !e.isOpen() {
		return false
	}
	x, y, ok := h.canvasMouse(in)
	esc := in.IsKeyPressed(platform.KeyEscape)
	enter := in.IsKeyPressed(platform.KeyEnter)
	hit := func(bs []ui.Button) string {
		if !ok {
			return ""
		}
		id, _ := ui.HitButton(bs, x, y)
		return id
	}
	pressed := in.MouseDown[platform.MouseLeft]
	hoverRow := func(n int) int {
		if !ok {
			return -1
		}
		return ui.FacHoverRow(n, x, y)
	}
	if m := e.ar; m != nil {
		m.Hover = ""
		if m.Slide.Interactive() {
			id := hit(ui.ArmoryButtons(h.assets, ui.Default))
			m.Hover = id
			if esc || (click && id == ui.ArmoryBack) {
				m.Slide.Close()
			}
		}
		return true // 0x6BB420 returns 1 while the armory is open: the chain stops [C i57 row 39]
	}
	// Input chain 0x52F930 mode 9: the armory 0x6BB420, ..., the barrack
	// 0x6BF630, then the workshop 0x6EC480. A handler returns 1 while its
	// screen is open and the chain stops, so with both open the barrack takes
	// the input alone that frame [C i57 row 39].
	if m := e.bk; m != nil {
		m.HoverRow, m.Hover, m.Pressed = -1, "", pressed
		if m.Slide.Interactive() {
			m.HoverRow = hoverRow(len(m.Rows))
			id := hit(ui.BarrackButtons(h.assets, m))
			m.Hover = id
			switch {
			case esc || (click && id == ui.FacCancel):
				m.Slide.Close()
			case enter || (click && id == ui.FacOK):
				h.barrackConfirmModel(sc, ps, e.bkFac, m)
				m.Slide.Close()
			case click:
				facArrowClick(id, m.Add, m.Remove)
			}
		}
		m.Slide.SetHover(m.HoverRow)
		return true // 0x6BF630 returns 1 while the barrack is open: no workshop input
	}
	if m := e.ws; m != nil {
		m.HoverRow, m.Hover, m.Pressed = -1, "", pressed
		switch {
		case !m.Slide.Interactive():
		case m.Help != nil: // modal: only CLOSE (flags 4) closes it, Esc / Enter do nothing
			id := hit(ui.WorkshopButtons(h.assets, ui.Default, m))
			m.Help.Hover, m.Help.Pressed = id, pressed
			if click && id == ui.PopupThird {
				m.Help = nil
			}
		default:
			m.HoverRow = hoverRow(len(m.Rows))
			id := hit(ui.WorkshopButtons(h.assets, ui.Default, m))
			m.Hover = id
			switch {
			case esc || (click && id == ui.FacCancel):
				m.Slide.Close()
			case enter || (click && id == ui.FacOK):
				h.workshopConfirm(sc, e.wsFac, m)
				m.Slide.Close()
			case click && id == ui.FacHelp:
				m.Help = ui.WorkshopHelpPopup(h.assets, h.desFile(ui.WorkshopHelpFile(m.Mode)))
			case click:
				facArrowClick(id, m.Add, m.Remove)
			}
		}
		m.Slide.SetHover(m.HoverRow)
	}
	return true
}

// facArrowClick applies a row arrow click.
func facArrowClick(id string, add, remove func(int) bool) {
	if i, isAdd, ok := ui.FacRowArrow(id); ok {
		if isAdd {
			add(i)
		} else {
			remove(i)
		}
	}
}

// econAdvance steps the screen slides on the real frame time (the world is
// paused meanwhile) and drops the screens whose slide-out has ended
// (0x6BB750 -> 0x6BA810, 0x6BFE00 / 0x6ECE80 state 3).
func (h *hudRuntime) econAdvance(realDtMs int64) {
	e := &h.sc.econ
	if !e.isOpen() {
		return
	}
	if e.ar != nil {
		e.ar.Slide.Advance(realDtMs)
		h.armoryAdvance(realDtMs)
		if e.ar.Slide.Done() {
			e.ar, e.arView = nil, nil
		}
	}
	if e.ws != nil {
		e.ws.Slide.Advance(realDtMs)
		if e.ws.Slide.Done() {
			e.ws, e.wsFac = nil, nil
		}
	}
	if e.bk != nil {
		e.bk.Slide.Advance(realDtMs)
		if e.bk.Slide.Done() {
			e.bk, e.bkFac = nil, nil
		}
	}
	e.settle()
}

// quitCloses is the interface part of the 0x4E5FC0 quit tail: the armory
// closes at once (0x6BA890 -> 0x6BA810, no slide) and so does the F1 card
// window (0x430340 -> 0x6F7E90) [C: i56 row 1].
func (h *hudRuntime) quitCloses() {
	e := &h.sc.econ
	if e.ar != nil {
		e.ar, e.arView = nil, nil
		e.settle()
	}
	if h.pages.Current == ui.PageCard {
		h.pages.Close()
	}
}

// workshopConfirm is 0x6EA1A0 on the live queue.
func (h *hudRuntime) workshopConfirm(sc *missionScript, f *liveFacility, m *ui.WorkshopModel) {
	if f == nil || f.ws == nil {
		return
	}
	ws := sc.State()
	ws.Gold = f.ws.confirm(m.Wanted(), m.Pending, ws.Gold, sc.fac.clock, true)
}

// barrackConfirmModel is 0x6BDC00: the recruits join the hero's group.
func (h *hudRuntime) barrackConfirmModel(sc *missionScript, ps *playSession, f *liveFacility, m *ui.BarrackModel) {
	if f == nil {
		return
	}
	group := recruitUnassign // no valid leader (0x428B70 != 0)
	if u, ok := sc.ents.Units.Get(h.sc.econ.bkLeader); ok && m.Leader {
		group = rdI16(u.Raw[:], unitOffGroupID) // +0x31, even 0 [C: 0x6BDC00 l.13-16]
	}
	sc.barrackConfirm(f, m.Wanted, group, m.Pending)
}

// econDraw draws the open screens (barrack, then workshop, then the armory
// on top [S: the interface draw order was not read]); false when none is open.
func (h *hudRuntime) econDraw() bool {
	e := &h.sc.econ
	if !e.isOpen() {
		return false
	}
	if e.bk != nil {
		h.renderer.Draw(ui.BuildBarrack(h.assets, ui.Default, e.bk))
	}
	if e.ws != nil {
		h.renderer.Draw(ui.BuildWorkshop(h.assets, ui.Default, e.ws))
	}
	if e.ar != nil {
		h.renderer.Draw(ui.BuildArmory(h.assets, ui.Default, e.ar))
		h.armoryDraw() // camera +0x18 over the armory widgets (0x6BBC50)
	}
	return true
}

// buyRightClick is the direct sale 0x594360 [S: the right button]: a right
// press on a bag item while nothing is carried sells it.
func (h *hudRuntime) buyRightClick(in platform.InputSnapshot, id string) {
	e := &h.sc.econ
	down := in.MouseDown[platform.MouseRight]
	press := in.MouseClicked(platform.MouseRight, e.rightDown) // the latch keeps short taps
	e.rightDown = down
	b := h.sc.buy
	if !press || b == nil || b.Carry != nil || b.Msg != 0 {
		return
	}
	if side, i, ok := ui.ParseBuyRow(id); ok && side == 1 {
		b.Sell(i)
	}
}

// buyQuote prices a bag item for the open shop (sell_price.go): the shop
// kind is the sell list's Type (POTION 0, WEAPON 1, 0x4CE630 -> +0x1B [S:
// shop +0x8D is that byte]).
func buyQuote(l resources.SellList) func(ui.BagItem) (int, bool) {
	kind := 0 // 0x4CE630 clears +0x1B, POTION keeps 0
	if strings.EqualFold(strings.TrimSpace(l.Type), "WEAPON") {
		kind = 1
	}
	ratio := l.SellingRatio
	return func(it ui.BagItem) (int, bool) {
		return sellPrice(sellItem{Price: it.Price, Qty: max(1, it.Stack), MaxQty: it.MaxQty, Level: it.Level,
			MinLevel: it.MinLevel, ItemType: it.ItemType, CanSell: it.CanSell}, ratio, kind)
	}
}
