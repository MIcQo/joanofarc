package engine

import (
	"strings"

	"joanofarc/internal/animation"
	"joanofarc/internal/entities"
	"joanofarc/internal/platform"
	"joanofarc/internal/ui"
)

// HUD HOLD / RESUME (docs/ghidra/i37 7): the strip button of a hero slot
// (draw 0x6F9B60, click 0x6FD670, toggle 0x5121C0).

const (
	unitOffTaskRec  = 0x2A5 // the 25-byte task record (0x4E4520 layout)
	unitOffTaskP1   = 0x2AA // task p1: 1 after a hold cue
	unitOffTaskSave = 0x2BE // the saved task record
	unitOffHidden   = 0x2F  // byte 1 = hidden
	taskRecLen      = 0x19
)

// unitOnHold is the HOLD sprite predicate: no task (+0x2A5 == 0) and the
// hold mark +0x2AA set.
func unitOnHold(b []byte) bool {
	return rdI32(b, unitOffTaskRec) == 0 && rdI32(b, unitOffTaskP1) != 0
}

// holdCue is 0x4E4520(0, 0, 1, 0, 0, 0) on a task record: id 0, priority 0,
// p1 = 1, p2..p4 and the +0x15 word 0.
func holdCue(t []byte) {
	clear(t[:taskRecLen])
	wrI32(t, 5, 1)
}

// toggleHold is 0x5121C0(squad) on unit rec (dis 0x512240..0x5122C3): a unit
// on hold gets its saved task back and the save slot is cued empty; any other
// unit saves its task, is cued empty and marked (+0x2AA = 1) and its RTS
// walk stops (stopRTSWalk). Both cancel
// the running order (+0x2A1: 0x4BB660 and the order object) and, with squad
// set on a leader, repeat for every living member (without squad). Hidden
// units (+0x2F == 1) are ignored; the controlled hero only toggles in RTS
// mode (DAT_00A5B9F8 == 4). After the toggle a unit of ranking +0x104 > 3
// says "RTS" + 0x453DA0 + "007" (resume) or "006" (hold) (holdVoice).
func (ps *playSession) toggleHold(rec int, squad bool) bool {
	sc := ps.mp.script
	if sc == nil {
		return false
	}
	u, ok := sc.ents.Units.Get(int32(rec))
	if !ok || u.Raw[unitOffHidden] == 1 {
		return false
	}
	if !ps.rts.Active && rec == int(ps.recno) {
		return false
	}
	b := u.Raw[:]
	suffix := holdVoiceHold
	if unitOnHold(b) {
		copy(b[unitOffTaskRec:unitOffTaskRec+taskRecLen], b[unitOffTaskSave:unitOffTaskSave+taskRecLen])
		holdCue(b[unitOffTaskSave:])
		suffix = holdVoiceResume
	} else {
		copy(b[unitOffTaskSave:unitOffTaskSave+taskRecLen], b[unitOffTaskRec:unitOffTaskRec+taskRecLen])
		holdCue(b[unitOffTaskRec:])
		wrI32(b, unitOffTaskP1, 1)
		ps.stopRTSWalk(rec)
	}
	if code, ok := holdVoice(b, unitCode(sc, u), suffix); ok {
		ps.audio.playCode(code)
	}
	u.SyncFromRaw()
	if rt := ps.ai; rt != nil {
		if en, ok := rt.ents[rec]; ok {
			rt.cancelRunning(en)
		}
		rt.cancelOrders(rec)
	}
	if squad && u.Sub33 != nil {
		for _, m := range ps.teamMembersOf(rec) {
			if mu, ok := sc.ents.Units.Get(int32(m)); ok && mu.HP > 0 {
				ps.toggleHold(m, false)
			}
		}
	}
	return true
}

// stopRTSWalk ends the RTS move of rec the way an arrival does (idle clip).
// [PORT] RTS moves are not task records in the port (IssueOrder starts the
// walk directly), so a hold stops them and RESUME cannot restart them.
func (ps *playSession) stopRTSWalk(rec int) {
	mp := ps.mp
	if wk := mp.walker; rec == int(ps.recno) && wk != nil && wk.ap == ps.hero && wk.moving {
		wk.moving = false
		wk.ap.chain = []*animation.Action{wk.idle}
		wk.ap.anim.Play(wk.idle.Library, wk.idle.Clip, animation.PlayOptions{Loop: true, BlendMs: wk.idle.BlendMs()})
		return
	}
	if a := mp.actorByRecno(int32(rec)); a != nil && a.mover != nil {
		a.mover = nil
		a.anim.Play(a.idle.Library, a.idle.Clip, animation.PlayOptions{Loop: true, BlendMs: a.idle.BlendMs()})
	}
}

// teamMembersOf lists the leader's members (team list +2 count, +3 ids),
// last first as 0x5121C0 walks them.
func (ps *playSession) teamMembersOf(rec int) []int {
	u, ok := ps.mp.script.ents.Units.Get(int32(rec))
	if !ok || u.Sub33 == nil {
		return nil
	}
	t := u.Sub33[:]
	n := int(int8(t[2]))
	var out []int
	for i := n - 1; i >= 0 && 3+2*i+2 <= len(t); i-- {
		out = append(out, rdI16(t, 3+2*i))
	}
	return out
}

// holdSlots are the hero units of the strip in slot order (0x6FF950, matching
// hudRuntime.strip and the HUD tag list +0x125 read by 0x6FFD90 / 0x6FD670).
func (ps *playSession) holdSlots() []int {
	if ps.mp != nil && ps.mp.script != nil && ps.mp.script.ents != nil && ps.mp.script.utypes != nil {
		_, recs := heroStripRecs(ps.mp.script.ents, ps.mp.script.utypes, ps.recno, nil, nil)
		if len(recs) > 0 {
			out := make([]int, len(recs))
			for i, r := range recs {
				out[i] = int(r)
			}
			return out
		}
	}
	return []int{int(ps.recno)}
}

// holdInput is the strip button click of 0x6FD670: a left click inside slot
// k's button rectangle toggles that hero (and its squad).
func (h *hudRuntime) holdInput(in platform.InputSnapshot, click bool, ps *playSession) bool {
	if !click || ps == nil || h.e == nil || h.e.Window == nil {
		return false
	}
	fw, fh := h.e.Window.FramebufferSize()
	x, y, ok := ui.Default.WindowToCanvas(float32(in.MouseX), float32(in.MouseY), fw, fh, h.e.Rules.WidescreenUI)
	if !ok {
		return false
	}
	return ps.holdClick(x, y)
}

// holdClick toggles the slot whose button holds the canvas point.
func (ps *playSession) holdClick(x, y float32) bool {
	slots := ps.holdSlots()
	for k, rec := range slots {
		if ui.HoldButtonRect(ui.Default, len(slots), k).Contains(x, y) {
			return ps.toggleHold(rec, true)
		}
	}
	return false
}

// Hold voice suffixes of 0x5121C0: DAT_009D7560 "007" when a unit on hold
// resumes, DAT_009D755C "006" when it is put on hold.
const (
	holdVoiceResume = "007"
	holdVoiceHold   = "006"
)

// holdVoice is the voice line of 0x5121C0: "RTS" (DAT_009CFD10) + 0x453DA0
// + the suffix, played by 0x492C40 (2D) when ranking +0x104 > 3. For those
// rankings 0x453DA0 names only the ranking 4 / 5 heroes of voiceNames; any
// other unit gets NULL, which the original strncat (0x5A1550) cannot append,
// so the port plays nothing for it.
func holdVoice(b []byte, typeCode, suffix string) (string, bool) {
	r := rdI32(b, entities.UnitOffTier)
	if r <= 3 || r > 5 {
		return "", false
	}
	name, ok := voiceNames[strings.ToUpper(typeCode)]
	if !ok {
		return "", false
	}
	return "RTS" + name + suffix, true
}
