package engine

import (
	"log/slog"
	"os"
	"sort"
	"strconv"
	"strings"

	"joanofarc/internal/engine/rng"
	"joanofarc/internal/rendering"
)

// Developer hook for checking particle effects in a -capture frame (no
// original counterpart): JOA_FX lists effects to start when the world
// objects are created, "name@x,y,z" separated by ';' (stage-local
// coordinates; "name@pivot" uses the camera pivot, "name@pivot+dx,dy,dz" an
// offset from it). JOA_FX_MS (default 1500) is the game time run before the
// first frame, in 33 ms world steps.
func (fx *particleFX) devSpawn(pivot [3]float32) {
	spec := os.Getenv("JOA_FX")
	if fx == nil || spec == "" {
		return
	}
	for _, item := range strings.Split(spec, ";") {
		name, at, ok := strings.Cut(strings.TrimSpace(item), "@")
		if !ok {
			continue
		}
		pos, base := [3]float32{}, [3]float32{}
		if rest, isPivot := strings.CutPrefix(at, "pivot"); isPivot {
			base = pivot
			at = strings.TrimPrefix(rest, "+")
		}
		if at != "" {
			parts := strings.Split(at, ",")
			for i := 0; i < len(parts) && i < 3; i++ {
				v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 32)
				if err == nil {
					pos[i] = float32(v)
				}
			}
		}
		fx.spawn(name, base, pos, 0, 0, 0, 0)
	}
	ms := 1500
	if v, err := strconv.Atoi(os.Getenv("JOA_FX_MS")); err == nil && v >= 0 {
		ms = v
	}
	// The warm-up runs on a private generator so the dev hook does not move
	// the gameplay stream before play starts.
	g := fx.g
	fx.g = rng.New(0x46580000)
	for t := 0; t < ms; t += 33 {
		fx.tick(33)
	}
	fx.g = g
}

// devSelect (JOA_SELECT=n): switches the play session to RTS mode and
// selects the n mission units nearest the camera pivot, so a -capture frame
// shows the selection indicators. Developer hook only.
func (wo *worldObjects) devSelect(pivot [3]float32) {
	n, err := strconv.Atoi(os.Getenv("JOA_SELECT"))
	ps := wo.pv.play
	if err != nil || n <= 0 || ps == nil || ps.rts == nil || wo.pv.mission == nil {
		return
	}
	type cand struct {
		rec int32
		d   float32
	}
	var cs []cand
	for _, a := range wo.pv.mission.actors {
		dx, dy := a.pos[0]-pivot[0], a.pos[1]-pivot[1]
		cs = append(cs, cand{a.recno, dx*dx + dy*dy})
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].d < cs[j].d })
	ps.rts.Active = true
	if ps.rts.Selected == nil {
		ps.rts.Selected = map[int32]bool{}
	}
	for i := 0; i < n && i < len(cs); i++ {
		ps.rts.Selected[cs[i].rec] = true
		if a := wo.pv.mission.actorByRecno(cs[i].rec); a != nil && wo.e != nil && wo.e.Logger != nil {
			wo.e.Logger.Info("JOA_SELECT", "rec", a.recno, "pos", a.pos)
		}
	}
}

// devBolt (JOA_BOLT=1): starts one thunder bolt in front of the camera and
// its flash, so a -capture frame shows them. Developer hook only (private
// generator: the Sim stream is not touched).
func (wo *worldObjects) devBolt() {
	ps := wo.pv.play
	if os.Getenv("JOA_BOLT") == "" || ps == nil || ps.lightning == nil {
		return
	}
	lt := ps.lightning
	now := uint32(ps.mm.clock)
	lt.l.Burst(now, 1, lightningCamera(wo.pv.pose), rng.New(7))
	lt.Visible = lt.l.Draw(now, lt.Visible[:0])
}

// devGhost (JOA_GHOST=n): the n mission units nearest the camera pivot draw
// in the unit ghost mode (unit_ghost.go), so a -capture frame shows it.
// Developer hook only: the combat state is not touched.
func (wo *worldObjects) devGhost(pivot [3]float32) {
	n, err := strconv.Atoi(os.Getenv("JOA_GHOST"))
	mp := wo.pv.mission
	if err != nil || n <= 0 || mp == nil {
		return
	}
	type cand struct {
		rec int32
		d   float32
	}
	var cs []cand
	for _, a := range mp.actors {
		dx, dy := a.pos[0]-pivot[0], a.pos[1]-pivot[1]
		cs = append(cs, cand{a.recno, dx*dx + dy*dy})
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].d < cs[j].d })
	set := map[int]bool{}
	for i := 0; i < n && i < len(cs); i++ {
		set[int(cs[i].rec)] = true
	}
	prev := mp.ghost
	mp.ghost = func(rec int) (bool, bool) {
		if set[rec] {
			return true, true
		}
		if prev != nil {
			return prev(rec)
		}
		return false, false
	}
}

// devHand (JOA_HAND="CODE[:loaded]"): the mission unit nearest the camera
// pivot holds item CODE as the shot arrow, at the nock (level 1, attach
// bone) or loaded on a crossbow (level 3, left hand), so a -capture frame
// shows the shot swap models (hero_shot_swap.go). Developer hook only.
func (wo *worldObjects) devHand(pivot [3]float32) {
	spec := os.Getenv("JOA_HAND")
	ps, mp := wo.pv.play, wo.pv.mission
	if spec == "" || ps == nil || mp == nil || ps.cb == nil || ps.cb.items == nil || ps.ai == nil || ps.ai.handModel == nil {
		return
	}
	code, mode, _ := strings.Cut(spec, ":")
	it, ok := ps.cb.items.ByCode(code)
	if !ok {
		return
	}
	model, bone, ok := shotHandModel(it, mode == "loaded")
	if !ok {
		return
	}
	var best *missionActor
	bd := float32(0)
	for _, a := range mp.actors {
		dx, dy := a.pos[0]-pivot[0], a.pos[1]-pivot[1]
		if d := dx*dx + dy*dy; best == nil || d < bd {
			best, bd = a, d
		}
	}
	if best == nil {
		return
	}
	ps.devHand = &devHandArrow{rec: best.recno, w: unitWeapon{mesh: ps.ai.handModel(model), bone: bone}}
	best.hand = &ps.devHand.w // a -capture frame runs no tick
	if wo.e != nil && wo.e.Logger != nil {
		wo.e.Logger.Info("JOA_HAND", "rec", best.recno, "model", model, "bone", bone)
	}
}

// devHandArrow is the JOA_HAND override of one unit's hand arrow.
type devHandArrow struct {
	rec int32
	w   unitWeapon
}

// devCapture runs the hooks a -capture frame needs before it is drawn:
// JOA_GLOW_MS=n steps the object glows n game ms at the capture camera
// (glow_play.go); JOA_RTS_GHOST=1 runs the RTS translucency pass 0x452D20
// for the capture camera (camera_collide.go). Developer hook only.
func (ps *playSession) devCapture(cam rendering.Camera) {
	if v, err := strconv.Atoi(os.Getenv("JOA_GLOW_MS")); err == nil && v > 0 && ps.glows != nil {
		eye := cam.EyePosition()
		now := uint32(ps.mm.clock)
		for t := 0; t < v; t += 33 {
			now += 33
			ps.glows.update([3]float32{eye[0], eye[1], eye[2]}, now, func(g *glow) bool { return ps.glowHidden(g, eye) })
		}
		for _, g := range ps.glows.list {
			slog.Info("JOA_GLOW_MS", "pos", g.pos, "alpha", g.alpha, "visible", g.visible)
		}
	}
	if os.Getenv("JOA_RTS_GHOST") != "" && ps.camWorld != nil {
		cw := ps.camWorld
		if !cw.built {
			cw.build(cw.e)
		}
		cw.rtsTranslucency(cam)
		n := 0
		for _, on := range cw.translucent {
			if on {
				n++
			}
		}
		slog.Info("JOA_RTS_GHOST", "translucent", n)
	}
}
