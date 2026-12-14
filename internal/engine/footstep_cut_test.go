package engine

import (
	"strings"
	"testing"
	"time"

	"joanofarc/internal/input"
	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
)

// TestFootstepsResumeAfterMessengerCut: Forward held through the S1L1
// messenger cut scene (tactic event 4, "Event4 waypoint"): footsteps stop
// while the cut scene owns the hero and are posted again once it ends.
func TestFootstepsResumeAfterMessengerCut(t *testing.T) {
	t.Parallel()
	e, ps := bootPlay(t, 1, false)
	std, err := resources.LoadSTDSet(e.FS)
	if err != nil {
		t.Skip("no STD set")
	}
	bank, err := resources.OpenSoundBank(e.FS)
	if err != nil {
		t.Skip("no sound bank")
	}
	e.initAudioOn(std, bank, platform.NewFakeDevice())
	ps.attachAudio(e, BootOptions{})
	if ps.audio == nil {
		t.Fatal("audio not attached")
	}
	sc := ps.mp.script
	step := func(n int, down ...platform.Key) {
		for i := 0; i < n; i++ {
			dt := int(TickDeltaMS(uint64(ps.Ticks)))
			ps.feed(keys(down...))
			ps.mp.advanceUnits(dt)
			ps.tick(dt)
		}
	}
	step(5)
	for i := 0; i < 20000 && ps.cutActive(); i++ { // the mission's opening cut scene
		step(1)
	}
	if ps.cutActive() {
		t.Fatal("the opening cut scene did not end")
	}
	// Walk freely first: footsteps are posted.
	step(60, platform.KeyUp)
	if ps.audio.Sys.Footsteps == 0 {
		t.Fatal("no footsteps while running before the cut scene")
	}
	// Jump to tactic event 4 and put Joan inside the waypoint.
	sc.driver.VM.State().Stage = 6 // the mission VM's scenario state
	var wp [3]float32
	found := false
	for _, st := range ps.mp.world.Stages {
		for _, pl := range st.Places {
			if strings.EqualFold(pl.Name, "Event4 waypoint") {
				wp, found = [3]float32{st.Origin[0] + pl.X - ps.mp.stage.Origin[0], st.Origin[1] + pl.Y - ps.mp.stage.Origin[1], pl.Z}, true
			}
		}
	}
	if !found {
		t.Skip("no Event4 waypoint place")
	}
	ps.pos = wp
	ps.pos[2] = ps.mp.stage.Nav.GroundHeight(wp[0], wp[1], wp[2])
	ps.placeHero()
	sawCut := false
	atCut := ps.audio.Sys.Footsteps
	for i := 0; i < 3000 && !(sawCut && !ps.cutActive()); i++ {
		step(1, platform.KeyUp)
		sawCut = sawCut || ps.cutActive()
	}
	if !sawCut {
		t.Skip("the messenger cut scene did not start (scenario state)")
	}
	if ps.cutActive() {
		t.Fatal("the messenger cut scene did not end")
	}
	before := ps.audio.Sys.Footsteps
	t.Logf("footsteps before the cut %d, at its end %d", atCut, before)
	step(90, platform.KeyUp)
	if ps.audio.Sys.Footsteps == before {
		t.Fatalf("no footsteps after the cut scene (locked %v, current %v, pos %v)", ps.cb.heroLocked(), ps.current != nil, ps.pos)
	}
}

// The same through the interactive frame path: HUD on, dialog lines wait
// for clicks (playerCuts), Forward held all along, a click every 2 s.
func TestFootstepsResumeAfterMessengerCutClicks(t *testing.T) {
	t.Parallel()
	eng, win := uiEngine(t)
	ps, h := eng.preview.play, eng.preview.hud
	h.playerCuts = true
	std, err := resources.LoadSTDSet(eng.FS)
	if err != nil {
		t.Skip("no STD set")
	}
	bank, err := resources.OpenSoundBank(eng.FS)
	if err != nil {
		t.Skip("no sound bank")
	}
	eng.initAudioOn(std, bank, platform.NewFakeDevice())
	ps.attachAudio(eng, BootOptions{})
	sc := ps.mp.script
	fwd := platform.KeyUp
	for _, b := range ps.bindings.Get(ps.scheme, input.ActMoveForward) {
		if k, ok := input.KeyOf(input.Scancode(b.Code)); ok && b.Device == input.DeviceKeyboard {
			fwd = k
			break
		}
	}
	frame := func(i int) {
		in := platform.InputSnapshot{Focused: true, MouseX: 512, MouseY: 300,
			KeysDown: map[platform.Key]bool{fwd: true}, KeysPressed: map[platform.Key]bool{},
			MouseDown: map[platform.MouseButton]bool{platform.MouseLeft: i%60 == 0}}
		win.EnqueueInput(in)
		eng.StepFrame(33 * time.Millisecond)
	}
	i := 0
	for ; i < 6000 && (i < 10 || ps.cutActive()); i++ { // opening cut scene
		frame(i)
	}
	if ps.cutActive() {
		t.Fatal("the opening cut scene did not end")
	}
	sc.driver.VM.State().Stage = 6
	var wp [3]float32
	for _, st := range ps.mp.world.Stages {
		for _, pl := range st.Places {
			if strings.EqualFold(pl.Name, "Event4 waypoint") {
				wp = [3]float32{st.Origin[0] + pl.X - ps.mp.stage.Origin[0], st.Origin[1] + pl.Y - ps.mp.stage.Origin[1], 0}
			}
		}
	}
	ps.pos = wp
	ps.pos[2] = ps.mp.stage.Nav.GroundHeight(wp[0], wp[1], 0)
	ps.placeHero()
	sawCut := false
	for n := 0; n < 6000 && !(sawCut && !ps.cutActive()); n++ {
		frame(n)
		sawCut = sawCut || ps.cutActive()
	}
	if !sawCut || ps.cutActive() {
		t.Fatalf("messenger cut scene: started %v, still active %v", sawCut, ps.cutActive())
	}
	before := ps.audio.Sys.Footsteps
	for n := 1; n <= 90; n++ {
		frame(n) // one click (n = 60) on the way
	}
	if ps.audio.Sys.Footsteps == before {
		t.Fatalf("no footsteps after the cut scene (locked %v, current %v, pos %v)", ps.cb.heroLocked(), ps.current != nil, ps.pos)
	}
}
