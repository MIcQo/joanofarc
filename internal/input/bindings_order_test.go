package input

import (
	"os"
	"testing"

	"joanofarc/internal/platform"
	"joanofarc/internal/resources"
	"joanofarc/internal/resources/vfs"
)

// An input bound to two actions of one scheme: ActionFor always answers the
// lowest action id (no map-order dependence) and a press presses both rows,
// as the per-row test 0x4CB820 does.
func TestActionForDeterministicAndPressesAll(t *testing.T) {
	b := newBindings()
	q := Binding{DeviceKeyboard, int(DIKQ)}
	for _, a := range []Action{ActQuickLoad, ActLightAttack, ActJump, ActCaptureScreen} {
		b.defaults[SchemeK][a] = []Binding{q}
	}
	b.Reset()
	for i := 0; i < 200; i++ {
		if a, ok := b.ActionFor(SchemeK, q); !ok || a != ActLightAttack {
			t.Fatalf("call %d: %v %v, want the lowest id %v", i, a, ok, ActLightAttack)
		}
	}
	all := b.ActionsFor(SchemeK, q)
	want := []Action{ActLightAttack, ActJump, ActQuickLoad, ActCaptureScreen}
	if len(all) != len(want) {
		t.Fatalf("ActionsFor %v", all)
	}
	for i := range want {
		if all[i] != want[i] {
			t.Fatalf("ActionsFor %v, want %v", all, want)
		}
	}
	sp := NewSampler(b, SchemeK)
	sp.Feed(platform.InputSnapshot{KeysPressed: map[platform.Key]bool{platform.KeyQ: true}})
	f := sp.Tick()
	for _, a := range want {
		if !f.IsPressed(a) {
			t.Fatalf("%v not pressed", a)
		}
	}
	var ep EdgePoll
	ef := ep.Poll(b, SchemeK, platform.InputSnapshot{KeysPressed: map[platform.Key]bool{platform.KeyQ: true}})
	for _, a := range want {
		if !ef.IsPressed(a) {
			t.Fatalf("edge poll: %v not pressed", a)
		}
	}
}

// The shipped STD.SET DEFAULTK binds no input to two actions within one
// scheme (K, J or FPS).
func TestShippedDefaultKNoDuplicates(t *testing.T) {
	root := os.Getenv("JOA_DATA_DIR")
	if root == "" {
		t.Skip("JOA_DATA_DIR not set")
	}
	fsys, err := vfs.OpenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	std, err := resources.LoadSTDSet(fsys)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := FromDefaultK(std.DefaultK)
	for s := SchemeK; s < schemeCount; s++ {
		seen := map[Binding]Action{}
		for a := Action(1); a < actionCount; a++ {
			for _, x := range b.Get(s, a) {
				if p, ok := seen[x]; ok {
					t.Errorf("%s %v bound to %v and %v", s, x, p, a)
				}
				seen[x] = a
				if got, ok := b.ActionFor(s, x); !ok || got != a {
					t.Errorf("%s %v -> %v, want %v", s, x, got, a)
				}
			}
		}
	}
}
