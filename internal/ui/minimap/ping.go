package minimap

// Territory ping animation of 0x71A3B0 (docs/ghidra/i30d G4, i32 4.2).

// Ping timing [C]: shown while clock - stamp < 60001 ms; within a 1125 ms
// period the rings show for the first 625 ms in 125 ms steps.
const (
	PingLifeMs   = 60001
	PingPeriodMs = 1125
	PingShowMs   = 625
	PingStepMs   = 125
)

// pingRings are the visible rings per step: 0 {1}, 1 {1,2}, 2 {1,2,3},
// 3 {2,3}, 4 {3}.
var pingRings = [5][]int{{1}, {1, 2}, {1, 2, 3}, {2, 3}, {3}}

// PingRings returns the ring numbers (1..3) visible at game clock now for a
// ping stamped at stamp; nil when the ping is over or between flashes.
func PingRings(now, stamp int64) []int {
	age := now - stamp
	if age < 0 || age >= PingLifeMs {
		return nil
	}
	t := age % PingPeriodMs
	if t >= PingShowMs {
		return nil
	}
	return pingRings[t/PingStepMs]
}

// PingPrefix is the sprite prefix by owner: N_ neutral (owner 0), F_ the
// hero's nation, E_ otherwise (atlas MINI_MP, sprites F_1..F_3 etc.).
func PingPrefix(owner, heroNation int) string {
	switch {
	case owner == 0:
		return "N_"
	case owner == heroNation:
		return "F_"
	}
	return "E_"
}

// pingScale is the settlement byte +0x25 scale: 0.25, 0.5, 1, 2, 4.
var pingScale = [5]float32{0.25, 0.5, 1, 2, 4}

// PingScale is the sprite scale: the settlement scale times ex(zoom 1) /
// ex(current zoom). Out-of-range settlements use 1 [PORT]: the original reads
// an uninitialised local (0x71A3B0), unreachable with the shipped .ter
// scales (i57 row 9).
func PingScale(settlement int, exZoom1, exCur float32) float32 {
	s := float32(1)
	if settlement >= 0 && settlement < len(pingScale) {
		s = pingScale[settlement]
	}
	if exCur > 0 {
		s *= exZoom1 / exCur
	}
	return s
}
