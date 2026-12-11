package script

import "testing"

// Mission 5 regression: after end_cut_scene_2(0,1) the script cuts the camera
// (move 0) while the screen is black. 0x6CCF00 keeps state 7, so the hold ends
// and the wipe opens again (6) onto the new view; it must not fall into the
// camera-track state 3, which left the wipe stuck (black screen).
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
		if len(cmds) != 2 || cmds[1].Move || !cmds[1].HasPose || cmds[1].Pose != [6]float64{5899, 13532, 326, 350, -95, 0} {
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
