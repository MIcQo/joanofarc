package platform

import "testing"

func TestHatPOV(t *testing.T) {
	cases := []struct {
		u, r, d, l bool
		want       int
	}{
		{false, false, false, false, -1},
		{true, false, false, false, 0},
		{true, true, false, false, 4500},
		{false, true, false, false, 9000},
		{false, true, true, false, 13500},
		{false, false, true, false, 18000},
		{false, false, true, true, 22500},
		{false, false, false, true, 27000},
		{true, false, false, true, 31500},
		{true, false, true, false, -1},
	}
	for _, c := range cases {
		if got := HatPOV(c.u, c.r, c.d, c.l); got != c.want {
			t.Errorf("HatPOV(%v,%v,%v,%v) = %d, want %d", c.u, c.r, c.d, c.l, got, c.want)
		}
	}
}
