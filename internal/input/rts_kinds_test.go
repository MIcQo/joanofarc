package input

import "testing"

type fakeWorld struct {
	units map[int32]RTSUnitInfo
	hero  int32
}

func (w *fakeWorld) RTSUnit(id int32) (RTSUnitInfo, bool) { u, ok := w.units[id]; return u, ok }
func (w *fakeWorld) ControlledHero() int32                { return w.hero }

type actSink struct {
	orders, actions []OrderRequest
}

func (s *actSink) IssueOrder(o OrderRequest) bool { s.orders = append(s.orders, o); return true }
func (s *actSink) RTSAction(o OrderRequest) bool  { s.actions = append(s.actions, o); return true }

// kindWorld: hero 1 (leader, level 4), light infantry 2 and 3 (level 1,
// group 5), knight 4 (level 3), target leader 10 (level 4, group 7).
func kindWorld() *fakeWorld {
	return &fakeWorld{hero: 1, units: map[int32]RTSUnitInfo{
		1:  {Alive: true, Leader: true, Level: 4, Side: 1, Class: 1, Group: 1},
		2:  {Alive: true, Level: 1, Side: 1, LightInfantry: true, Class: 1, Group: 5},
		3:  {Alive: true, Level: 1, Side: 1, LightInfantry: true, Class: 1, Group: 5},
		4:  {Alive: true, Level: 3, Side: 1, Class: 2, Group: 5},
		10: {Alive: true, Leader: true, Level: 4, Side: 1, Class: 2, Group: 7, Pos: [3]float32{50, 0, 0}},
	}}
}

func kindRTS(w *fakeWorld, sel ...int32) *RTS {
	r := NewRTS()
	r.Active = true
	r.World = w
	for _, id := range sel {
		r.Selected[id] = true
	}
	return r
}

func pickUnit(id int32, friendly bool) Pick {
	return Pick{Unit: &ScreenUnit{Recno: id, Friendly: friendly}, Ground: [3]float32{9, 9, 0}, OnMap: true}
}

// The unit kinds of 0x44AC60 in their test order 0xB, 1, 6, 8, 9, 7 [i56 Q4].
func TestRTSRightClickKinds(t *testing.T) {
	// 0xB: the hero alone, target talks, within 100; it wins over hostile.
	w := kindWorld()
	tu := w.units[10]
	tu.Talk = true
	w.units[10] = tu
	r := kindRTS(w, 1)
	if o, ok := r.Order(pickUnit(10, false), false); !ok || o.Kind != RTSKindTalk || o.Task != 0 || len(o.Units) != 1 || o.Units[0] != 1 {
		t.Fatalf("talk %+v", o)
	}
	tu.Pos = [3]float32{101, 0, 0} // out of reach: the hostile test follows
	w.units[10] = tu
	if o, _ := r.Order(pickUnit(10, false), false); o.Kind != RTSKindAttack || o.Task != TaskRTSAttackUnit {
		t.Fatalf("hostile after talk %+v", o)
	}
	tu.Pos, tu.Talk = [3]float32{}, true
	w.units[10] = tu
	w.hero = 4 // the leader is not the controlled hero: no talk
	if o, _ := r.Order(pickUnit(10, true), false); o.Kind == RTSKindTalk {
		t.Fatal("talk needs the controlled hero")
	}

	// 6: a crew engine with a free row and selected light infantry; it is
	// tested before follow (8).
	w = kindWorld()
	w.units[20] = RTSUnitInfo{Alive: true, Crew: true, CrewOpen: true, Level: 4, Side: 1}
	r = kindRTS(w, 2, 3, 4)
	o, ok := r.Order(pickUnit(20, true), false)
	if !ok || o.Kind != RTSKindCrew || o.Task != TaskLargeWeaponPush || len(o.Units) != 2 || o.Units[0] != 2 || o.Units[1] != 3 {
		t.Fatalf("crew %+v", o)
	}
	if r.Selected[2] || r.Selected[3] || !r.Selected[4] {
		t.Fatalf("crew leaves the selection: %v", r.Selection())
	}
	c := w.units[20]
	c.CrewOpen = false // rows full: no crew; level 4 + selected level 3 -> follow
	w.units[20] = c
	r = kindRTS(w, 2, 3, 4)
	if o, _ := r.Order(pickUnit(20, true), false); o.Kind != RTSKindFollow || o.Task != TaskFollowUnit || len(o.Units) != 1 || o.Units[0] != 4 {
		t.Fatalf("follow %+v", o)
	}

	// 9: another side (not hostile on screen) or a target without a squad.
	w = kindWorld()
	w.units[30] = RTSUnitInfo{Alive: true, Level: 1, Side: 2}
	w.units[31] = RTSUnitInfo{Alive: true, Level: 1, Side: 1}
	r = kindRTS(w, 2, 3)
	for _, id := range []int32{30, 31} {
		if o, ok := r.Order(Pick{Unit: &ScreenUnit{Recno: id, Friendly: id == 31, Neutral: id == 30}}, false); !ok || o.Kind != RTSKindNone || len(o.Units) != 0 {
			t.Fatalf("none %d: %+v", id, o)
		}
	}

	// 7: same-side leader, light infantry of another group join it.
	r = kindRTS(w, 2, 3)
	if o, ok := r.Order(pickUnit(10, true), false); !ok || o.Kind != RTSKindJoin || len(o.Units) != 2 {
		t.Fatalf("join %+v", o)
	}
	// With a level-3 unit selected and a level-4 target, follow (8) wins over join.
	r = kindRTS(w, 4, 2)
	if o, _ := r.Order(pickUnit(10, true), false); o.Kind != RTSKindFollow {
		t.Fatalf("level-3 unit with a level-4 leader follows: %+v", o)
	}
	// A unit above level 2 met first in slot order refuses the join; no kind
	// matches, so the ground pick follows.
	w.units[10] = RTSUnitInfo{Alive: true, Leader: true, Level: 3, Side: 1, Group: 7}
	w.units[1] = RTSUnitInfo{Alive: true, Level: 3, Side: 1, Group: 1}
	r = kindRTS(w, 1, 2)
	if o, ok := r.Order(pickUnit(10, true), false); !ok || o.Kind != RTSKindGround || o.Task != TaskRTSMoveTo || o.Point != [3]float32{9, 9, 0} {
		t.Fatalf("refused join falls to the ground: %+v", o)
	}
}

// Update routes the talk / join / none kinds to RTSAction, never to
// IssueOrder (which would move the units).
func TestRTSActionKindsBypassIssueOrder(t *testing.T) {
	w := kindWorld()
	r := kindRTS(w, 2, 3)
	s := &actSink{}
	f := &Frame{RightClick: true}
	if o, ok := r.Update(f, false, nil, pickUnit(10, true), s); !ok || o.Kind != RTSKindJoin {
		t.Fatalf("join via update %+v", o)
	}
	if len(s.orders) != 0 || len(s.actions) != 1 {
		t.Fatalf("orders %v actions %v", s.orders, s.actions)
	}
	plain := sinkFunc(func(OrderRequest) bool { t.Fatal("IssueOrder got a non-task kind"); return true })
	if _, ok := r.Update(f, false, nil, pickUnit(10, true), plain); ok {
		t.Fatal("a sink without RTSAction drops the kind")
	}
}
