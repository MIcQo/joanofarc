package structure

import "testing"

// The SWITCH relay 0x479270: the named target is resolved on the first event,
// an interact from a unit in reach is forwarded as an event of the switch's
// own trigger type with the switch as an item source.
func TestSwitchRelay(t *testing.T) {
	mk := func(trig uint32) (*Set, *Structure, *Structure, *Structure) {
		set := NewSet()
		low := New(1, &Proto{Class: ClassGate, HP: 100}, [3]float32{1000, 0, 0}, 0, 0)
		low.Name = "Door"
		gate := New(2, &Proto{Class: ClassGate, HP: 100}, [3]float32{2000, 0, 0}, 0, 0)
		gate.Name = "door"
		sw := New(3, &Proto{Class: ClassSwitch}, [3]float32{}, 0, 0)
		sw.Trigger, sw.TargetName = trig, "DOOR"
		set.Add(low)
		set.Add(gate)
		set.Add(sw)
		return set, sw, gate, low
	}
	near := &Operator{ID: 7, Shown: true, Pos: [3]float32{100, 0, 0}}
	interact := Event{Kind: EvInteract, Sub: 1, Op: near}

	if sw := New(9, &Proto{Class: ClassSwitch}, [3]float32{}, 0, 0); sw.Trigger != 0 {
		t.Fatalf("switch constructor +0x7E = %#x", sw.Trigger)
	}

	// TRIGGER_GATE: the gate takes the forwarded 0x20 and toggles. The name
	// matches without case and the highest recno wins (0x49F420).
	set, sw, gate, low := mk(EvGateOrder)
	if r := set.Post(sw, interact); !r.Toggled || gate.State == GateClosed || low.State != GateClosed {
		t.Fatalf("forwarded 0x20: toggled %v gate %d low %d", r.Toggled, gate.State, low.State)
	}
	if sw.Target != 2 || sw.TargetName != "" {
		t.Fatalf("target %d name %q", sw.Target, sw.TargetName)
	}

	// TRIGGER_INTERACT: the gate handler wants a unit source and ignores it.
	set, sw, gate, _ = mk(EvInteract)
	if set.Post(sw, interact); gate.State != GateClosed {
		t.Fatal("a gate took a 0x200 whose source is an item")
	}

	// The name is resolved by any event and only once.
	set, sw, gate, _ = mk(EvGateOrder)
	set.Post(sw, Event{Kind: EvMelee, Sub: 1})
	if sw.Target != 2 || sw.TargetName != "" || gate.State != GateClosed {
		t.Fatalf("melee on a switch: target %d state %d", sw.Target, gate.State)
	}
	gate.Name = "other"
	if set.Post(sw, interact); gate.State == GateClosed {
		t.Fatal("the resolved target was looked up again")
	}

	// No trigger type, a unit out of reach, a hidden unit, a foreign switch,
	// a non-unit source or a removed target: nothing is forwarded.
	for name, f := range map[string]func(sw, gate *Structure, ev *Event){
		"trigger 0": func(sw, _ *Structure, _ *Event) { sw.Trigger = 0 },
		"far":       func(_, _ *Structure, ev *Event) { ev.Op = &Operator{ID: 7, Shown: true, Pos: [3]float32{201, 0, 0}} },
		"hidden":    func(_, _ *Structure, ev *Event) { ev.Op = &Operator{ID: 7, Pos: near.Pos} },
		"foreign": func(sw, _ *Structure, ev *Event) {
			sw.Nation = 2
			ev.Op = &Operator{ID: 7, Shown: true, Nation: 1, Pos: near.Pos}
		},
		"item":       func(_, _ *Structure, ev *Event) { ev.Sub, ev.Op = 2, nil },
		"removed":    func(_, gate *Structure, _ *Event) { gate.Removed = true },
		"other kind": func(_, _ *Structure, ev *Event) { ev.Kind = EvGateOrder },
	} {
		set, sw, gate, low := mk(EvGateOrder)
		ev := interact
		f(sw, gate, &ev)
		set.Post(sw, ev)
		if gate.State != GateClosed || name != "removed" && low.State != GateClosed {
			t.Fatalf("%s: forwarded (gate %d, low %d)", name, gate.State, low.State)
		}
	}

	// A switch in reach at exactly 200 forwards (inclusive, 0x428600).
	set, sw, gate, _ = mk(EvGateOrder)
	ev := interact
	ev.Op = &Operator{ID: 7, Shown: true, Pos: [3]float32{200, 0, 0}}
	if set.Post(sw, ev); gate.State == GateClosed {
		t.Fatal("reach 200 refused")
	}
}
