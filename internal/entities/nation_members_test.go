package entities

import "testing"

func TestNationMembersNeverDecrementOnDeath(t *testing.T) {
	w := NewWorldEntities()
	a := w.Nations.Add(Nation{})
	b := w.Nations.Add(Nation{})
	for i := 0; i < 3; i++ {
		w.AddNationMember(a)
	}
	w.AddNationMember(b)
	// A death or delete does not touch the counter (only a nation change does).
	rec := w.Units.Add(Unit{NationID: int16(a), HP: 0})
	w.Units.Delete(rec)
	if got := w.NationMembers(a); got != 3 {
		t.Fatalf("members after delete = %d, want 3", got)
	}
	w.MoveNationMember(a, b)
	if w.NationMembers(a) != 2 || w.NationMembers(b) != 2 {
		t.Fatalf("after move: %d %d", w.NationMembers(a), w.NationMembers(b))
	}
	w.MoveNationMember(a, a)
	if w.NationMembers(a) != 2 {
		t.Fatal("same-nation move must be a no-op")
	}
	w.AddNationMember(99) // missing record: ignored
	if w.NationMembers(99) != 0 {
		t.Fatal("missing nation")
	}
}
