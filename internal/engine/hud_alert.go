package engine

// Hero-strip hit alert (0x6F9B60 l.680-960) [C i58 Q3]. DICON / DSWORD1..9 is
// not a group marker: it is a 1-second "under attack" alert. A hit reaction
// (event 1 of 0x75D540) sets the flag and the stamp; while the flag is set
// the frame is ((clock - stamp) / 100) % 9 and the flag clears once
// clock - stamp > 999. Below INDANGER (GAMEPLAY.RES DANGER, 0.2) the low-HP
// branch shows the alert continuously with frame++ every 100 ms and DICON
// blinking on frame % 3 != 0. All times are the game clock, so the alert is
// independent of the frame length.
const (
	alertLifeMs  = 999
	alertFrameMs = 100
	alertDanger  = 0.2 // GAMEPLAY.RES {DANGER} [C i58]
)

// hudAlert is the per-slot state: flag +0x11D+s, stamp +0xFD+4s and the frame.
type hudAlert struct {
	flag  bool
	stamp int64
	frame int
	low   bool // the low-HP branch was running last step
}

// hit is the event-1 branch: set the flag and restart the stamp.
func (a *hudAlert) hit(clock int64) {
	a.flag, a.stamp = true, clock
}

// step returns the DSWORD sprite number (1..9, 0 = none) and whether DICON is
// drawn for the slot at this clock.
func (a *hudAlert) step(clock int64, hp, maxHP int) (sword int, icon bool) {
	low := maxHP > 0 && float64(hp)/float64(maxHP) < alertDanger
	if low != a.low {
		a.low = low
		if low { // [H] the low-HP clock starts when the branch is entered
			a.stamp, a.frame = clock, 0
		}
	}
	if low {
		if clock-(a.stamp+int64(a.frame)*alertFrameMs) > alertFrameMs-1 {
			a.frame++
			if a.frame > 8 {
				a.frame = 0
				a.stamp = clock
			}
		}
		return a.frame%9 + 1, a.frame%3 != 0
	}
	if !a.flag {
		return 0, false
	}
	if clock-a.stamp > alertLifeMs {
		a.flag = false
		return 0, false
	}
	a.frame = int((clock-a.stamp)/alertFrameMs) % 9
	return a.frame%9 + 1, true
}
