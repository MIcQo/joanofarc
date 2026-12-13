package engine

import "testing"

// The hit alert lasts 1000 ms, frames advance every 100 ms and the sequence
// does not depend on the step length (2 ms vs 33 ms).
func TestHUDAlertFramesAndLife(t *testing.T) {
	for _, dt := range []int64{2, 33} {
		var a hudAlert
		a.hit(1000)
		shown := 0
		for clock := int64(1000); clock < 2200; clock += dt {
			sword, icon := a.step(clock, 100, 100)
			age := clock - 1000
			if age > 999 {
				if sword != 0 {
					t.Fatalf("dt %d age %d: alert still shown", dt, age)
				}
				continue
			}
			if want := int(age/100)%9 + 1; sword != want || !icon {
				t.Fatalf("dt %d age %d: sword %d want %d icon %v", dt, age, sword, want, icon)
			}
			shown++
		}
		if shown == 0 {
			t.Fatal("never shown")
		}
	}
}

// Below INDANGER the alert runs without a hit and DICON blinks on frame % 3.
func TestHUDAlertLowHP(t *testing.T) {
	for _, dt := range []int64{2, 33} {
		var a hudAlert
		seen := map[int]bool{}
		for clock := int64(5000); clock < 6000; clock += dt {
			sword, icon := a.step(clock, 10, 100)
			if sword < 1 || sword > 9 {
				t.Fatalf("dt %d: sword %d", dt, sword)
			}
			if icon != ((sword-1)%3 != 0) {
				t.Fatalf("dt %d: sword %d icon %v", dt, sword, icon)
			}
			seen[sword] = true
		}
		if len(seen) < 9 {
			t.Fatalf("dt %d: frames seen %v", dt, seen)
		}
	}
	var a hudAlert
	if s, _ := a.step(0, 100, 100); s != 0 {
		t.Fatal("healthy without hit must show nothing")
	}
}
