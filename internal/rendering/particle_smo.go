package rendering

import "math"

// SmoAngles are the model-particle actor angles (yaw +0xFE, pitch +0x102,
// roll +0x106) set by 0x681070 l.141-238 from the sequence Orientation
// (ox, oy, oz) and OriR [C i55 Q7, dis 0x6814F9..0x6818C1]; each setter
// overwrites the angle it sets:
//  1. ox > 0: yaw 0; ox < 0: yaw pi.
//  2. oy > 0: yaw pi/2; oy < 0: yaw -pi/2.
//  3. oz > 0: pitch -pi/2; oz < 0: pitch pi/2.
//  4. ox != 0 && oy != 0: yaw = +-acos(ox / |(ox, oy, 0)|), negative when
//     oy < 0.
//  5. ox != 0 && oz != 0: pitch = +-acos(|ox| / |(ox, 0, oz)|); else, when
//     oy != 0 && oz != 0: pitch = +-acos(|oy| / |(0, oy, oz)|); negative when
//     oz > 0.
//  6. OriR != 0: roll = OriR degrees.
func SmoAngles(o [3]float32, oriR float32) (yaw, pitch, roll float32) {
	ox, oy, oz := o[0], o[1], o[2]
	const hp = float32(math.Pi / 2)
	switch {
	case ox > 0:
		yaw = 0
	case ox < 0:
		yaw = math.Pi
	}
	switch {
	case oy > 0:
		yaw = hp
	case oy < 0:
		yaw = -hp
	}
	switch {
	case oz > 0:
		pitch = -hp
	case oz < 0:
		pitch = hp
	}
	// The dot / length / length quotient is float32, acos (0x7B2274) double.
	acos := func(dot, la, lb float32) float32 { return float32(math.Acos(float64(dot / la / lb))) }
	l3 := func(x, y, z float32) float32 { return float32(math.Sqrt(float64(x*x + y*y + z*z))) }
	if ox != 0 && oy != 0 {
		a := acos(ox, 1, l3(ox, oy, 0))
		if oy < 0 {
			a = -a
		}
		yaw = a
	}
	if ox == 0 || oz == 0 {
		if oy != 0 && oz != 0 {
			a := acos(oy*oy, l3(0, oy, 0), l3(0, oy, oz))
			if oz > 0 {
				a = -a
			}
			pitch = a
		}
	} else {
		a := acos(ox*ox, l3(ox, 0, 0), l3(ox, 0, oz))
		if oz > 0 {
			a = -a
		}
		pitch = a
	}
	if oriR != 0 {
		roll = oriR * 0.017453292 // fmuls 0x9CF884
	}
	return yaw, pitch, roll
}
