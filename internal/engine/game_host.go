package engine

import (
	"joanofarc/internal/format/mapmarker"
	gscript "joanofarc/internal/gameplay/script"
	"joanofarc/internal/input"
	"joanofarc/internal/rendering"
	"joanofarc/internal/resources"
)

// gameHooks are the live-game services behind the six Q4.27 script built-ins
// (is_facing_enemy needs none). The play session fills them in.
type gameHooks struct {
	CanAttackDown func(u int) bool
	TrackEnds     func(track int) (first, last [3]float32, ok bool)
	MinimapIcon   func(name string) (enabled, present bool)
	Switch        func(arg int)
	DefaultWeapon func(u int)
	TeamCapacity  func(leader, members int) int
	// RushGate / EnergyGate are the live halves of 0x652B00 / 0x652C10
	// (attack_gates.go); ItemPose the world pose of the drawn model of an
	// item held in a hand slot (drop_item_on_floor, drop_floor.go).
	RushGate   func(u int) bool
	EnergyGate func(u int) bool
	ItemPose   func(item int) (dropPose, bool)
}

var (
	_ gscript.GameHost       = (*unitsHost)(nil)
	_ gscript.AttackGateHost = (*unitsHost)(nil)
	_ gscript.WeaponSetHost  = (*unitsHost)(nil)
)

func (h *unitsHost) UnitCanAttackDown(u int) bool {
	return h.Game.CanAttackDown != nil && h.Game.CanAttackDown(u)
}

func (h *unitsHost) TrackEnds(track int) (first, last [3]float32, ok bool) {
	if h.Game.TrackEnds == nil {
		return first, last, false
	}
	return h.Game.TrackEnds(track)
}

func (h *unitsHost) MinimapIconEnabled(name string) (enabled, present bool) {
	if h.Game.MinimapIcon == nil {
		return false, false
	}
	return h.Game.MinimapIcon(name)
}

func (h *unitsHost) SwitchControllable(arg int) {
	if h.Game.Switch != nil {
		h.Game.Switch(arg)
	}
}

func (h *unitsHost) TeamCapacity(leader, members int) (int, bool) {
	if h.Game.TeamCapacity == nil {
		return 0, false
	}
	return h.Game.TeamCapacity(leader, members), true
}

// RushAttackGate is the row and skill half of can_rush_attack (0x652B00).
func (h *unitsHost) RushAttackGate(u int) bool {
	return h.Game.RushGate != nil && h.Game.RushGate(u)
}

// EnergyAttackGate is the cost, row and skill half of can_energy_attack
// (0x652C10).
func (h *unitsHost) EnergyAttackGate(u int) bool {
	return h.Game.EnergyGate != nil && h.Game.EnergyGate(u)
}

func (h *unitsHost) DefaultWeapon(u int) {
	if h.Game.DefaultWeapon != nil {
		h.Game.DefaultWeapon(u)
	}
}

// wireGameHooks connects the script host to the session (and the HUD's minimap
// markers). Called once the HUD exists; every hook tolerates a missing piece.
func (ps *playSession) wireGameHooks(sc *missionScript, hud *hudRuntime) {
	if sc == nil {
		return
	}
	sc.Game = gameHooks{
		CanAttackDown: func(u int) bool {
			if int32(u) == ps.recno {
				return ps.downAttackRow() != nil // 0x500D40(0x22) on the hero's table
			}
			cu := ps.cb.get(u)
			return cu != nil && ps.cb.clip(cu, "DOWNATK") != nil
		},
		TrackEnds: func(id int) (first, last [3]float32, ok bool) {
			if ps.ai == nil {
				return first, last, false
			}
			n := ps.ai.trackNodes(id)
			if len(n) == 0 {
				return first, last, false
			}
			return n[0], n[len(n)-1], true
		},
		MinimapIcon: func(name string) (bool, bool) {
			if hud == nil || hud.markers == nil {
				return false, false
			}
			return hud.enabled.Get(name), true
		},
		Switch:        func(arg int) { ps.switchHero(arg) },
		DefaultWeapon: ps.refreshEquipment, // after the 0x65B9B0 hand fill (gscript.RedrawWeapons)
		RushGate:      ps.rushGate,
		EnergyGate:    ps.energyGate,
		ItemPose:      ps.itemModelPose,
		TeamCapacity: func(leader, members int) int {
			if cu := ps.cb.get(leader); cu != nil {
				return ps.cb.troopCapacity(cu, members) // 0x448080 with the 0x17 enhancer
			}
			return 0x14
		},
	}
	ps.cb.switchHero = func(*cunit) { ps.switchHero(0) } // 0x7C6240: the dead non-JOAN main character
	ps.wireStreamTicker(sc, hud)                         // the deferred node stream waits for the SMS ticker (node_stream.go)
	if hud != nil {
		ps.onMap = func(p [3]float32) bool { return hud.minimapWindow(ps, p) }
		sc.State().KeyString = func(orig int) string { return hud.keyName(ps, orig) } // 0x65E0A0 -> 0x4CB5B0
	} else {
		var kt keyTables
		sc.State().KeyString = func(orig int) string {
			kt.load(sc.fsys)
			return kt.name(ps, orig)
		}
	}
}

// switchHero is 0x432300(arg): every caller (the script built-in, the dead
// main character, the SWITCH CHARACTER key, the RTS exit) comes here. It
// resolves the target hero unit and then runs the success order of
// dis 0x4324AD..0x4326D0 [C i63 Q7.2]:
//  1. 0x42B6E0(1): the old hero leaves the bow range mode;
//  2. ctl+0xC4 = mounted(new): the new hero's +0x1E2 != 0 (0x430190 with
//     ECX = the new unit, dis 0x4324B7 / 0x4327A4), setCtlMounted;
//  3. 0x42F9C0(new): ctl[0] and the bodies (swapControlled), the record
//     flags (rebindState); the HUD snapshot 0x703750 (steps 3 and 5) and the
//     minimap hero 0x70FB70 (step 6) read the controlled unit live, so they
//     follow ctl[0] from this frame on (the HUD portrait is the unit type's
//     sprite, hud.go; the 3-D "_P.AM1" portrait model is not drawn by the
//     port);
//  4. the player nation (rebindState);
//  7. 0x5639F0: the follow target, the pivot jumps at the current yaw;
//  8. FPS only: 0x436190(1), the yaw eases to the new heading;
//  9. the new hero's orders are interrupted (rebindState) and it idles;
//  10. RTS returns here; 11-13 outside RTS: the task save, the squad clear
//     and the old task restore (rebindState).
//
// Step 3 also points the camera set of the new unit's node (+0x339 -> +0x60)
// at it (streamSwitchFocus). Not modelled: the direct path's DAT_00A48CE2 /
// DAT_00A48CE0 hotkey block.
func (ps *playSession) switchHero(arg int) int {
	ps.SwitchRequests++
	sc := ps.mp.script
	if sc == nil || ps.cb == nil {
		return 0
	}
	target := ps.cb.switchTarget(arg, sc.SearchUnitByCode, ps.onMap)
	if target == 0 {
		return 0
	}
	ps.SwitchTarget = target
	ps.switchTo(target)
	return target
}

// canSwitchHeroHotkey is the 0x42E1A0 hotkey gate for actions 0x18..0x1C [C]:
// not in RTS (ctl[4] != 4), not in bow range mode (ctl+0xAC == 0), not in a
// cut scene or camera track, scenario > 1 or ctl+0x79 set (Mission 1 locks
// hero switching), and either no running clip / climb action or the hero is
// dead (0x42D690 == 0 && action not in 0x4F..0x52 || 0x42D0E0 != 0).
func (ps *playSession) canSwitchHeroHotkey() bool {
	if ps.rts.Active || ps.cam.Mode == input.CameraTrack || ps.cutActive() || ps.bow.phase != bowOff {
		return false
	}
	if !ps.rtsAllow && ps.scenario <= 1 {
		return false
	}
	if ps.heroDead() {
		return true
	}
	locked := ps.cb != nil && ps.cb.heroLocked()
	return !ps.oneShot && !ps.climbing() && !locked
}

// switchTo is the success order of 0x432300 for a resolved target (see
// switchHero).
func (ps *playSession) switchTo(target int) {
	ps.bowLeaveFor()                          // 0x432300 -> 0x42B6E0 (bow_aim.go)
	ps.setCtlMounted(ps.mountOf(target) != 0) // 0x432300 -> 0x430190(new)
	if ps.rebind != nil {
		ps.rebind(target)
		return
	}
	if !ps.swapControlled(int32(target)) {
		return
	}
	ps.rebindState(target)
	if ps.hero != nil {
		ps.hero.hidden = false
	}
	ps.streamSwitchFocus(int32(target)) // 0x42F9C0: node +0x60 focus = the new unit
	if ps.cam != nil {
		// Step 8 runs only for ctl[4] == 3 (FPS): not in RTS, nor inside the
		// RTS exit, where ctl[4] is still 4.
		inRTS := ps.switchRTS || (ps.rts != nil && ps.rts.Active)
		if !inRTS && ps.cam.Mode == input.CameraAim {
			ps.cam.SetMode(input.CameraFollow)
		}
		ps.cam.Retarget(ps.pos, ps.heading, ps.scheme == input.SchemeFPS && !inRTS)
		if ps.pv != nil {
			ps.syncPose()
		}
	}
	// 0x508B90(0, 1) on the new hero (mounted heroes select ride clips in the
	// mounted movement step).
	if idle := ps.anims["IDLE"]; idle != nil && ps.mountOf(target) == 0 {
		ps.current = nil
		ps.setAnim(idle, true)
	}
}

// rebindState is the unit-record part of the rebind sequence 0x42F9C0 /
// 0x432300 [C i24 s7, i63 Q7; dis 0x4324AD..0x4326D0]: the controller id
// (WorldState.Main[1] = DAT_00A47C36) and the player nation; the old unit
// becomes AI driven (+0x102 = 1); the new unit is directly controlled (+0x102
// = 0, 1 in RTS) with +0x23F = 0, and its orders are interrupted. In RTS
// (ctl[4] == 4) the sequence returns there. Otherwise: the new unit's task
// block (+0x2A5, 25 bytes) is saved to +0x2BE when task != 0 || p1 == 0 and
// then cleared; every member of its squad (+0x33 list) has its orders
// interrupted and its task cleared; the old unit gets its saved block back
// unless saved.task == 0 && saved.p1 != 0, and the saved block is reset to
// 0x4E4520(0, 0, 1, ...) (task 0, prio 0, p1 1: the "nothing saved" mark).
// The bodies, the camera and the idle clips are switchHero / swapControlled.
// The RTS exit runs the switch while ctl[4] is still 4 (0x4404C0 calls
// 0x432300 before the exit tracks; the scheme changes only in 0x447860), so
// switchRTS selects the RTS branch there [C i63 Q1.2, Q7.2 step 10].
func (ps *playSession) rebindState(target int) {
	if ps.mp == nil || ps.mp.script == nil || ps.mp.ents == nil {
		return
	}
	ws := ps.mp.script.State()
	old := ws.Main[1]
	nu, ok := ps.mp.ents.Units.Get(int32(target))
	if !ok || old == target {
		return
	}
	const (
		orderOff, orderLen, savedOff = 0x2A5, 0x19, 0x2BE
		p1Off                        = 5 // i32 p1 after the i32 task and the i8 priority
	)
	rts := (ps.rts != nil && ps.rts.Active) || ps.switchRTS
	ou, oldOK := ps.mp.ents.Units.Get(int32(old))
	if oldOK {
		ou.Raw[0x102], ou.Raw[0x103] = 1, 0 // AI driven
	}
	nu.Raw[0x102], nu.Raw[0x103] = 0, 0 // directly controlled
	if rts {
		nu.Raw[0x102] = 1
	}
	nu.Raw[0x23F] = 0
	ws.Main[1] = target
	ws.PlayerNation = rdI16(nu.Raw[:], 2) // DAT_00A57FAE = unit +2
	if ps.ai != nil {
		ps.ai.interruptOrders(target) // 0x4BB660 / 0x584580(1)
	}
	if !rts {
		cur := nu.Raw[orderOff : orderOff+orderLen]
		if rdI32(cur, 0) != 0 || rdI32(cur, p1Off) == 0 {
			copy(nu.Raw[savedOff:savedOff+orderLen], cur)
			clear(cur)
		}
		if nu.Sub33 != nil {
			for _, m := range teamList(nu.Sub33[:]) {
				mu, ok := ps.mp.ents.Units.Get(int32(m))
				if !ok {
					continue
				}
				if ps.ai != nil {
					ps.ai.interruptOrders(m) // 0x4BB660 (0x432300)
				}
				clear(mu.Raw[orderOff : orderOff+orderLen])
				mu.SyncFromRaw()
			}
		}
		if oldOK {
			saved := ou.Raw[savedOff : savedOff+orderLen]
			if !(rdI32(saved, 0) == 0 && rdI32(saved, p1Off) != 0) {
				copy(ou.Raw[orderOff:orderOff+orderLen], saved)
				clear(saved)
				saved[p1Off] = 1
			}
		}
	}
	if oldOK {
		ou.SyncFromRaw()
	}
	nu.SyncFromRaw()
}

// refreshEquipment re-reads the unit's weapon reach and rebuilds its 3-D
// hand-slot weapon meshes (0x50C4F0 / 0x50C430 -> 0x50A480) after equipment
// changes (inventory equip/unequip, pickup, give, get_default_weapon).
func (ps *playSession) refreshEquipment(u int) {
	if ps.cb != nil {
		if cu := ps.cb.get(u); cu != nil {
			ps.cb.syncRecord(cu)
		}
	}
	ps.syncWeaponMeshes(u)
}

// syncWeaponMeshes updates the 3-D attached weapon models of unit u on both
// the controlled hero body (ps.hero) and the mission actor list (mp.actors),
// and keeps any existing hand item record (+0x1BD / +0x1BF) consistent with
// the new equipment slots (0x50C4F0 / 0x50C430 -> 0x50A480).
func (ps *playSession) syncWeaponMeshes(u int) {
	if ps.mp == nil || ps.mp.ents == nil {
		return
	}
	ents := ps.mp.ents
	r, ok := ents.Units.Get(int32(u))
	if !ok || r.Equipment == nil {
		return
	}
	if rdI32(r.Raw[:], unitOffAttEngine) == 0 {
		wantA, wantB := slotType(r.Equipment, eqSlot0), slotType(r.Equipment, eqSlot1)
		if weaponKind(r.Equipment) == 2 {
			wantA, wantB = 0, slotType(r.Equipment, eqBow)
		}
		for slot, want := range [2]int{wantA, wantB} {
			if item, valid := handItem(ents, r, slot); valid {
				if want == 0 {
					ents.Items.Delete(int32(item))
					putU16(r.Raw[:], handOff(slot), 0)
				} else if it, ok := ents.Items.Get(int32(item)); ok {
					putU16(it.Raw[:], itemOffType, uint16(int16(want)))
				}
			}
		}
	}
	var items *resources.ItemCatalogue
	if ps.mp.script != nil && ps.mp.script.items != nil {
		items = ps.mp.script.items
	} else if ps.cb != nil {
		items = ps.cb.items
	}
	var eng *Engine
	var ss *rendering.StaticStage
	if ps.pv != nil {
		ss = ps.pv.stage
		if ps.pv.hud != nil {
			eng = ps.pv.hud.e
		} else if ps.pv.objs != nil {
			eng = ps.pv.objs.e
		}
	}
	if eng == nil || ss == nil || items == nil {
		return
	}
	ws := loadEquipmentWeapons(eng, ss, items, r.Equipment)
	if int32(u) == ps.recno && ps.hero != nil {
		ps.hero.weapon, ps.hero.weaponBone = nil, ""
		ps.hero.weaponBlur, ps.hero.trailTex, ps.hero.trail = nil, "", nil
		ps.hero.weaponB, ps.hero.weaponBBone = nil, ""
		for _, w := range ws {
			if !w.slotB {
				ps.hero.weapon, ps.hero.weaponBone = w.mesh, w.bone
				ps.hero.weaponBlur, ps.hero.trailTex = w.blur, w.blurTex
				ps.hero.trail = rendering.NewSlashTrail(w.blur)
			} else {
				ps.hero.weaponB, ps.hero.weaponBBone = w.mesh, w.bone
			}
		}
	}
	if a := ps.mp.actorByRecno(int32(u)); a != nil {
		a.weapons = ws
		a.trails = newTrails(ws)
	}
	if p := ps.parked[int32(u)]; p != nil && p.a != nil {
		p.a.weapons = ws
		p.a.trails = newTrails(ws)
	}
}

// applyIcons copies the script's set_minimap_icon_display_enable values onto
// the HUD's marker set (the marker display byte of 0x65EC90).
func applyIcons(en mapmarker.Enabled, icons map[string]int) {
	for name, v := range icons {
		en.Set(name, v != 0)
	}
}
