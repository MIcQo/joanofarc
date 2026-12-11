package rules

import "testing"

// A genuine 0.0 enhancer factor (Mods set) stays 0.0; unset factors read as 1.
func TestModOneKeepsRealZero(t *testing.T) {
	if modOne(true, 0) != 0 || modOne(false, 0) != 1 || modOne(false, 0.5) != 0.5 {
		t.Fatal("modOne")
	}
}
