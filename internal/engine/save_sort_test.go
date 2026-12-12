package engine

import "testing"

// TestSaveListSortFileTime: 0x4770A0 reads the files in reverse directory
// order and 0x477BD0 sorts descending on the 64-bit FILETIME at slot +0x108
// (the low dword decides between equal high dwords; seconds do not truncate).
func TestSaveListSortFileTime(t *testing.T) {
	type it struct {
		name string
		ft   uint64
	}
	items := []it{{"a", 5 << 32}, {"b", 5<<32 | 9}, {"c", 1}, {"d", 5<<32 | 3}, {"e", 1}}
	sortSaveItems(items, func(i int) uint64 { return items[i].ft })
	got := ""
	for _, x := range items {
		got += x.name
	}
	// e before c: equal keys keep the reversed directory order [H].
	if got != "bdaec" {
		t.Fatalf("order %s", got)
	}
}
