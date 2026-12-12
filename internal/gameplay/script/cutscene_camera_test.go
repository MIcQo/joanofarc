package script

import "testing"

// Mission 5 regression: after end_cut_scene_2(0,1) the script cuts the camera
// (move 0) while the screen is black. The wipe must not fall into the
// camera-track state 3, which left the wipe stuck (black screen): the hold
// ends and the wipe opens (6). 0x6CCF00 refuses the call because
// end_cut_scene set the fade rate +7 to -128 (needs +7 >= 0), so only the
// first camera command is queued and the wipe opens onto the gameplay camera
// (0x6CA660 restores slot +0x30 when the hold expires).
func TestM5CameraCutDuringBlackHold(t *testing.T) {
	seq := func(step int64) (states []int, cmds []CameraCmd) {
		src := `{
			INT n
			init {
			FUNC("set_cut_scene_flag", 1)
			FUNC("change_camera_in_cut_scene", 0, 20252, 30594, 177, 187, -91, 20)
			FUNC("end_cut_scene_2", 0, 1)
			WAIT { FUNC("is_cut_scene_status_black_screen") }
			n = FUNC("change_camera_in_cut_scene", 0, 5899, 13532, 326, 350, -95, 0)
			WAIT { FUNC("is_cut_scene_finished") }
			}
		}`
		h := &fakeHost{}
		vm := New(parse(t, src, nil), Config{Host: h})
		last := -1
		for i := 0; i < 20000 && h.Now < 12000; i++ {
			vm.Tick()
			if vm.Err != nil {
				t.Fatal(vm.Err)
			}
			if s := h.World().CutStateAt(h.Now); s != last {
				states, last = append(states, s), s
			}
			cmds = append(cmds, h.World().DrainCamera()...)
			h.Now += step
		}
		return states, cmds
	}
	want := []int{8, 7, 6, 0}
	for _, step := range []int64{2, 33} {
		got, cmds := seq(step)
		if len(got) != len(want) {
			t.Fatalf("step %d: states %v, want %v", step, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("step %d: states %v, want %v", step, got, want)
			}
		}
		if len(cmds) != 1 || !cmds[0].HasPose || cmds[0].Pose != [6]float64{20252, 30594, 177, 187, -91, 20} {
			t.Fatalf("step %d: camera commands %+v", step, cmds)
		}
	}
}

// The first change_camera argument is the move flag: 0 cuts (state 2), 1 runs
// the cut_scene_move track (state 3 until it ends).
func TestChangeCameraMoveFlag(t *testing.T) {
	for _, move := range []int{0, 1} {
		h := &fakeHost{}
		w := h.World()
		w.startCut(0, false, false)
		src := map[int]string{0: `{ INT a a = FUNC("change_camera_in_cut_scene", 0, 1, 2, 3, 4, 5, 6) }`,
			1: `{ INT a a = FUNC("change_camera_in_cut_scene", 1, 1, 2, 3, 4, 5, 6) }`}[move]
		vm := New(parse(t, src, nil), Config{Host: h})
		vm.Tick()
		if got, want := w.Cut.State, map[int]int{0: 2, 1: 3}[move]; got != want {
			t.Fatalf("move %d: state %d, want %d", move, got, want)
		}
	}
}

// State 4 (plain end) draws only the shrinking bars, no black quad.
func TestPlainEndHasNoQuad(t *testing.T) {
	w := NewWorldState()
	w.startCut(0, false, false)
	w.endCut(0, false)
	if o := w.Cut.Overlay(); o.Visible {
		t.Fatalf("state 4 overlay %+v", o)
	}
}

// end_cut_scene(1) (0x6CC6A0 camera flag): the return track is queued and the
// cut scene (and the control lock) lasts until the bars have faded AND the
// cut_scene_move track (5200 ms) has played, not just the 2 s fade; a second
// end while ending is ignored (+0x40). 2 ms and 33 ms steps agree.
func TestEndCutCameraReturnHoldsUntilTrackEnds(t *testing.T) {
	for _, step := range []int64{2, 33} {
		h := &fakeHost{}
		w := h.World()
		w.startCut(0, false, false)
		vm := New(parse(t, `{ INT a INT b init { a = FUNC("end_cut_scene", 1) b = FUNC("end_cut_scene_2", 0, 1) } }`, nil), Config{Host: h})
		vm.Tick()
		if vm.Err != nil {
			t.Fatal(vm.Err)
		}
		cmds := w.DrainCamera()
		if len(cmds) != 1 || !cmds[0].Return || cmds[0].Wipe || w.Cut.State != 4 || w.Cut.Wipe {
			t.Fatalf("step %d: cmds %+v cut %+v", step, cmds, w.Cut)
		}
		end := int64(-1)
		for h.Now = 0; h.Now <= 7000; h.Now += step {
			if w.CutStateAt(h.Now); end < 0 && !w.Cut.Busy && !w.Cut.Active {
				end = h.Now
			}
		}
		if end < DefaultCutMoveMs || end > DefaultCutMoveMs+step {
			t.Fatalf("step %d: cut scene ended at %d, want %d", step, end, DefaultCutMoveMs)
		}
	}
	// Without the camera flag the plain fade ends at alpha 0 (about 2 s).
	h := &fakeHost{}
	w := h.World()
	w.startCut(0, false, false)
	w.endCutCam(0, false, false)
	if w.CutStateAt(2100); w.Cut.Busy || len(w.DrainCamera()) != 0 {
		t.Fatalf("plain end still running: %+v", w.Cut)
	}
}

// start_cut_scene_camera runs the named animated stage .cm track for
// ftol(lastKey / speed) ms after its delay (0x428850): S2L1's
// joan_cut_scene_1 ends at 52000 ms at speed 1.0 (the port used 3000 ms).
// The WAIT completes on the same game time at 2 ms and 33 ms steps; an
// unknown track returns 0 and starts nothing.
func TestStartCutSceneCameraRunsTrackLength(t *testing.T) {
	for _, tc := range []struct {
		args   string
		doneAt int64
		ret    int
	}{
		{`1, "Joan_Cut_Scene_1", 0, 1.0, 0, 1`, 52000, 1},
		{`1, "joan_cut_scene_1", 500, 2.0, 0, 1`, 500 + 26000, 1},
		{`1, "nope", 0, 1.0, 0, 1`, 0, 0},
	} {
		for _, step := range []int64{2, 33} {
			src := `{
				INT r
				init {
				FUNC("set_cut_scene_flag", 1)
				r = FUNC("start_cut_scene_camera", ` + tc.args + `)
				WAIT { FUNC("start_cut_scene_camera", ` + tc.args + `) }
				r = r + 10
				}
			}`
			h := &fakeHost{}
			h.World().CameraTrackMs = map[string]int{"joan_cut_scene_1": 52000}
			vm := New(parse(t, src, nil), Config{Host: h})
			var done int64 = -1
			for i := 0; i < 40000 && h.Now < 60000; i++ {
				vm.Tick()
				if vm.Err != nil {
					t.Fatal(vm.Err)
				}
				if v, _ := vm.Var("r"); v.I >= 10 && done < 0 {
					done = h.Now
					if v.I-10 != tc.ret {
						t.Fatalf("%s: returned %d, want %d", tc.args, v.I-10, tc.ret)
					}
				}
				h.Now += step
			}
			if tc.ret == 0 {
				continue
			}
			if done < tc.doneAt || done > tc.doneAt+step {
				t.Fatalf("%s step %d: WAIT done at %d, want %d", tc.args, step, done, tc.doneAt)
			}
		}
	}
}
