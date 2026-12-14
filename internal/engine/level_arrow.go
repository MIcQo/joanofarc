package engine

import (
	"encoding/binary"

	"joanofarc/internal/entities"
	"joanofarc/internal/ui"
)

// Level-up arrow of the hero strip [C: set 0x522C40 l.44-45, clear 0x52C490
// l.199, draw 0x704260; GAMEPLAY {UNIT} LEVELARR 5000 / LEVSTEP 300].
const (
	unitOffLevelFlag  = 0x130 // u8: the unit levelled up less than LEVELARR ms ago
	unitOffLevelStamp = 0x131 // u32 game clock of the level-up
)

// markLevelUp is the flag store of the level-up loop 0x522C40.
func markLevelUp(sc *missionScript, rec int, clock uint32) {
	if u, ok := sc.ents.Units.Get(int32(rec)); ok {
		u.Raw[unitOffLevelFlag] = 1
		binary.LittleEndian.PutUint32(u.Raw[unitOffLevelStamp:], clock)
	}
}

// levelArrowExpire is the unit tick rule of 0x52C490: the flag drops when
// the game clock is more than LEVELARR ms past the stamp (unsigned compare).
func (h *hudRuntime) levelArrowExpire(sc *missionScript) {
	gp := h.card.gameplay(h)
	if sc == nil || sc.ents == nil || gp == nil {
		return
	}
	clock := uint32(h.e.Clock.GameTimeMS)
	sc.ents.Units.ForEachLive(func(_ int32, u *entities.Unit) {
		if u.Raw[unitOffLevelFlag] != 0 && uint32(gp.LevelArr) < clock-binary.LittleEndian.Uint32(u.Raw[unitOffLevelStamp:]) {
			u.Raw[unitOffLevelFlag] = 0
		}
	})
}

// levelArrows fills the arrow masks of the strip slots (0x704260): slot k of
// n uses stamp position 8 - n + k.
func (h *hudRuntime) levelArrows(ps *playSession, ents *entities.WorldEntities, slots []ui.HeroSlot, recs []int32) {
	gp := h.card.gameplay(h)
	if gp == nil {
		return
	}
	clock := uint32(h.e.Clock.GameTimeMS)
	n := min(len(slots), len(h.arrowStamp))
	for k := 0; k < n; k++ {
		u, ok := ents.Units.Get(recs[k])
		if !ok {
			continue
		}
		pos := len(h.arrowStamp) - n + k
		points := entities.UnitXPPoints(u) != 0 || entities.UnitComboPoints(u) != 0
		slots[k].Arrows, h.arrowStamp[pos] = ui.LevelArrows(u.Raw[unitOffLevelFlag] != 0, points, clock, h.arrowStamp[pos], gp.LevStep)
	}
}
