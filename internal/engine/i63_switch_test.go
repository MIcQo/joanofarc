package engine

import (
	"slices"
	"testing"

	"joanofarc/internal/animation"
	"joanofarc/internal/input"
	"joanofarc/internal/resources"
	"joanofarc/internal/world"
)

func switchChar() *animation.Character {
	row := func(move string) *animation.Action {
		return &animation.Action{Row: resources.ActionRow{Position: "STAND", Movement: move}, HasClip: true, Library: &animation.Library{}}
	}
	return &animation.Character{Actions: &animation.ActionSet{Actions: []*animation.Action{row("IDLE"), row("RUN")}}}
}

// i63 Q7.2: the live switch moves the controller to the new hero's body: the
// old hero becomes an AI-driven actor at its pose, the new hero's actor
// leaves the AI set and its animator drives the controlled body; combat and
// the camera follow ctl[0], and the camera keeps its yaw (K/J).
func TestSwitchToSwapsBodiesAndCamera(t *testing.T) {
	cb, a, v := synthetic(t)
	ps := cb.ps
	ps.cb = cb
	old := cb.units[cb.hero]
	h := &unitsHost{ents: ps.mp.ents}
	ps.mp.script = &missionScript{unitsHost: h, changes: map[int32]bool{}}
	ps.mp.stage = &world.Stage{}
	ps.rts = input.NewRTS()
	ps.cam = input.NewCamera()
	ps.cam.ResetPose(false)
	h.State().Main[1] = int(ps.recno)

	ps.hero = &actorPreview{unit: resources.UnitDef{Code: "JOAN_OF_ARC"}, char: switchChar(), anim: old.anim}
	ps.pv = &stagePreview{actor: ps.hero}
	ps.pos, ps.heading = [3]float32{10, 20, 0}, 45
	v.act.char, v.act.anim = switchChar(), v.anim
	v.act.unit = resources.UnitDef{Code: "LAHIRE"}
	v.act.pos, v.act.heading = [3]float32{300, 40, 5}, 200
	ps.mp.actors = []*missionActor{a.act, v.act}
	ps.cam.Update(&input.Frame{}, ps.pos, ps.heading, 33)
	yaw := ps.cam.Pose.HDir
	oldRec, oldAnim, newAct := ps.recno, ps.hero.anim, v.act

	ps.switchTo(v.rec)

	if ps.recno != int32(v.rec) || cb.hero != v.rec || ps.pos != newAct.pos || ps.heading != 200 {
		t.Fatalf("controller: recno %d hero %d pos %v", ps.recno, cb.hero, ps.pos)
	}
	if ps.hero.anim != v.anim || ps.hero.unit.Code != "LAHIRE" || ps.current != ps.anims["IDLE"] {
		t.Fatal("the new hero's body and idle drive the controller")
	}
	if ps.pv.actor != ps.hero {
		t.Fatal("the drawn main character (trail, shadow, blur, selection) is not the switched hero")
	}
	if !v.hero || v.act != nil || !slices.Contains(ps.mp.actors, a.act) {
		t.Fatal("new hero combat entry is the controlled one")
	}
	if slices.ContainsFunc(ps.mp.actors, func(x *missionActor) bool { return x.recno == int32(v.rec) }) {
		t.Fatal("the new hero keeps no AI actor")
	}
	if old.hero || old.act == nil || old.act.recno != oldRec || old.act.anim != oldAnim || old.act.pos != [3]float32{10, 20, 0} || old.act.heading != 45 {
		t.Fatalf("old hero AI body: %+v", old.act)
	}
	if !slices.Contains(ps.mp.actors, old.act) {
		t.Fatal("old hero actor not drawn")
	}
	if ru, _ := ps.mp.ents.Units.Get(oldRec); ru.Raw[0x102] != 1 {
		t.Fatal("old hero +0x102 = 1")
	}
	// Camera: pivot on the new hero, yaw unchanged.
	if ps.cam.Pose.X != 300 || ps.cam.Pose.Y != 40 {
		t.Fatalf("camera pivot %v,%v", ps.cam.Pose.X, ps.cam.Pose.Y)
	}
	ps.cam.Update(&input.Frame{}, ps.pos, ps.heading, 33)
	if d := ps.cam.Pose.HDir - yaw; d > 1e-3 || d < -1e-3 {
		t.Fatalf("yaw moved %v -> %v", yaw, ps.cam.Pose.HDir)
	}

	// Switching back reuses the old hero's body.
	ps.switchTo(int(oldRec))
	if ps.recno != oldRec || ps.hero.anim != oldAnim || ps.pv.actor != ps.hero || old.act != nil || v.act == nil || v.act.anim != v.anim {
		t.Fatal("switch back")
	}
}

// The RTS exit runs the switch with ctl[4] still 4: the RTS branch of
// 0x432300 (new +0x102 = 1, no task steps) [C i63 Q1.2, Q7.2 step 10].
func TestSwitchInRTSExitTakesRTSBranch(t *testing.T) {
	cb, _, v := synthetic(t)
	ps := cb.ps
	h := &unitsHost{ents: ps.mp.ents}
	ps.mp.script = &missionScript{unitsHost: h, changes: map[int32]bool{}}
	ps.rts = input.NewRTS()
	h.State().Main[1] = int(ps.recno)
	rv := cb.record(v)
	rv.Raw[0x2A5] = 7
	ps.switchRTS = true
	ps.rebindState(v.rec)
	if rv.Raw[0x102] != 1 || rv.Raw[0x2A5] != 7 {
		t.Fatalf("RTS-exit switch: +0x102 %d task %d", rv.Raw[0x102], rv.Raw[0x2A5])
	}
}
