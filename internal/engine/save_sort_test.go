package engine

import (
	"math/rand"
	"sort"
	"testing"
)

// TestSaveListSortFileTime: 0x4770A0 reads the files in reverse directory
// order and qsorts them with 0x477BD0, descending on the 64-bit FILETIME at
// slot +0x108 (the low dword decides between equal high dwords; seconds do
// not truncate). Equal stamps take the order of the MSVC qsort shortsort
// with a comparator that answers -1 for a tie.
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
	// Reversed: e d c b a. Shortsort moves the maximum (first found with
	// cmp > 0, i.e. the oldest) to the end each pass; the tie c / e ends as
	// c before e.
	if got != "bdace" {
		t.Fatalf("order %s", got)
	}
}

// TestMsvcQsortTies: three entries that all compare -1 come out B C A
// (shortsort 0x7B2EA9 by hand), so neither a stable nor a reversed order.
func TestMsvcQsortTies(t *testing.T) {
	a := []string{"A", "B", "C"}
	msvcQsort(a, func(x, y string) int { return -1 })
	if got := a[0] + a[1] + a[2]; got != "BCA" {
		t.Fatalf("ties %s, want BCA", got)
	}
}

// TestMsvcQsortLarge: above the 8-element cutoff the partition path runs;
// the result is sorted under the comparator, and with all keys equal the
// permutation is fixed (golden from the algorithm of 0x7B2D55).
func TestMsvcQsortLarge(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for n := 2; n < 60; n++ {
		k := make([]uint64, n)
		for i := range k {
			k[i] = uint64(r.Intn(5))
		}
		msvcQsort(k, saveCompare)
		if !sort.SliceIsSorted(k, func(i, j int) bool { return k[i] > k[j] }) {
			t.Fatalf("n=%d not sorted: %v", n, k)
		}
	}
	type e struct {
		n  int
		ft uint64
	}
	var all []e
	for i := 0; i < 12; i++ {
		all = append(all, e{i, 42})
	}
	msvcQsort(all, func(x, y e) int { return saveCompare(x.ft, y.ft) })
	var got []int
	for _, x := range all {
		got = append(got, x.n)
	}
	want := []int{1, 2, 3, 9, 10, 0, 7, 8, 4, 11, 5, 6}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("12 ties: %v, want %v", got, want)
		}
	}
}
