package savecompat

import "testing"

func TestCalendarRecDayOfYear(t *testing.T) {
	for _, c := range []struct {
		y, m, d int
		want    uint32
	}{{1429, 4, 29, 0x77}, {1429, 12, 31, 365}, {1432, 3, 1, 61}} {
		b := CalendarRec(NewCalendarView(c.y, c.m, c.d, 0, 0, 0))
		if got := get32(b, 0x48); got != c.want {
			t.Fatalf("%d-%d-%d: +0x48 = %d, want %d", c.y, c.m, c.d, got, c.want)
		}
	}
}
