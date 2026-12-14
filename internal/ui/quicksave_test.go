package ui

import (
	"strings"
	"testing"
)

// runQuick advances q with dt-ms frames until it closes; it returns the
// elapsed ms, the frame times of the clearSMS and load signals (-1 = never).
func runQuick(t *testing.T, q *QuickSave, dt int) (total, clearAt, loadAt int) {
	t.Helper()
	clearAt, loadAt = -1, -1
	for q.Open {
		c, l := q.Advance(dt)
		if c {
			if clearAt >= 0 {
				t.Fatal("clearSMS raised twice")
			}
			clearAt = total
		}
		if l {
			if loadAt >= 0 {
				t.Fatal("load raised twice")
			}
			loadAt = total
		}
		total += dt
		if total > 60000 {
			t.Fatalf("quick strip never closed (state %d)", q.state)
		}
	}
	return
}

func TestQuickSaveStrip(t *testing.T) {
	a := newFake()
	a.strs["QSAVE/4"] = "Game saved"
	var q QuickSave
	q.Start(a, QuickModeSave)
	if q.Pausing() || q.Popup != nil {
		t.Fatal("the save strip must not pause or ask")
	}
	// Slide in, then check the held frame: bar and text at x 0, y 516.
	for i := 0; i < 2000 && q.state != 3; i++ {
		q.Advance(5)
	}
	if q.state != 3 || q.saveBar.X != 0 || q.saveText.X != 0 {
		t.Fatalf("hold not reached: state %d bar %d text %d", q.state, q.saveBar.X, q.saveText.X)
	}
	s := BuildQuickSave(a, Default, &q).String()
	if !strings.Contains(s, "QSAVE/qs_bar @0,516") {
		t.Errorf("held strip draw:\n%s", s)
	}
	// Frame-length independence: 2 ms and 33 ms runs take the same time
	// within two long frames per state change.
	var times []int
	for _, dt := range []int{2, 33} {
		var q QuickSave
		q.Start(a, QuickModeSave)
		total, c, l := runQuick(t, &q, dt)
		if c >= 0 || l >= 0 {
			t.Errorf("save mode raised load signals (%d, %d)", c, l)
		}
		times = append(times, total)
	}
	if d := times[1] - times[0]; d < -33 || d > 6*33 {
		t.Errorf("save strip length: %d ms at 2 ms frames, %d ms at 33 ms frames", times[0], times[1])
	}
	if times[0] < quickHoldMs {
		t.Errorf("strip shorter than its %d ms hold: %d", quickHoldMs, times[0])
	}
	if BuildQuickSave(a, Default, &q).String() == "" && q.Open {
		t.Error("open strip drew nothing")
	}
}

func TestQuickLoadStrip(t *testing.T) {
	a := newFake()
	a.strs["QSAVE/1"] = "Load the last Quick Save game now?"
	var q QuickSave
	q.Start(a, QuickModeLoad)
	if q.Popup == nil || q.Popup.Flags != 3 || q.Popup.Body != "Load the last Quick Save game now?" || q.Popup.W != 456 || !q.Pausing() {
		t.Fatalf("popup: %+v pausing=%v", q.Popup, q.Pausing())
	}
	if c, l := q.Advance(1000); c || l || q.state != 0 {
		t.Fatal("the strip ran behind the popup")
	}
	q.Confirm(false) // Cancel: closed, nothing loads
	if q.Open || q.Pausing() {
		t.Fatal("cancel left the interface open")
	}
	var loads []int
	for _, dt := range []int{2, 33} {
		q.Start(a, QuickModeLoad)
		q.Confirm(true)
		if !q.Open || !q.Pausing() {
			t.Fatal("OK must keep the pause until the load")
		}
		total, c, l := runQuick(t, &q, dt)
		if c != 0 {
			t.Errorf("dt %d: SMS clear at %d, want the first frame", dt, c)
		}
		if l < quickLoadWaitMs || total < l+quickSwapWaitMs+quickHoldMs {
			t.Errorf("dt %d: load at %d, closed at %d", dt, l, total)
		}
		loads = append(loads, l)
	}
	if d := loads[1] - loads[0]; d < -33 || d > 4*33 {
		t.Errorf("load time: %d ms at 2 ms frames, %d ms at 33 ms frames", loads[0], loads[1])
	}
	// After the load the pause is released while the strip still shows.
	q.Start(a, QuickModeLoad)
	q.Confirm(true)
	for {
		if _, l := q.Advance(10); l {
			break
		}
	}
	if q.Pausing() || !q.Open {
		t.Error("the load must release the pause and keep the strip")
	}
}
