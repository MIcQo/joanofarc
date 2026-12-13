package ai

// Order is one entry of a unit's order queue (g5 section E). P holds the
// four order params (+0x22/+0x26/+0x2A/+0x2E). Team and Issuer are the
// propagation flag (+0x15) and the issuing unit's recno (+0x19) of a copy a
// team order put on a teammate [C i38 2.3].
type Order struct {
	ID       int
	Prio     int // signed char
	P        [4]int
	Deadline uint32 // clock + timeoutMs
	Team     bool
	Issuer   int
	// Restart is set on the running order when Add restarted it in place
	// (APPROACH_ENEMY with new params, 0x4BAC60 -> 0x4378A0); the executor
	// clears it and starts over.
	Restart bool
}

// OrderQueue is the per-unit queue (unit +0x2A1). Higher priority sorts first,
// FIFO among equals (0x4BAE70 inserts sorted by priority, FACTS).
type OrderQueue struct {
	items []Order
	// Cur is the unit's running order (unit +0x1D record), nil when none.
	// The port keeps the running order in items as well; the World sets Cur
	// before handing the queue out so Add can tell current from pending.
	Cur *Order
}

func (q *OrderQueue) Len() int { return len(q.items) }

// Pending is the count 0x417AD0 reads (queue +0x0C): the running order is
// moved out of the pending list by 0x4BAF10, the port keeps it in items (i60).
func (q *OrderQueue) Pending() int {
	n := len(q.items)
	if q.Cur != nil && q.Has(q.Cur.ID) {
		n--
	}
	return n
}

func (q *OrderQueue) Clear()          { q.items = nil }
func (q *OrderQueue) Orders() []Order { return append([]Order(nil), q.items...) }

// Has reports whether an order id is queued.
func (q *OrderQueue) Has(id int) bool {
	for _, o := range q.items {
		if o.ID == id {
			return true
		}
	}
	return false
}

// Head returns the first order.
func (q *OrderQueue) Head() (Order, bool) {
	if len(q.items) == 0 {
		return Order{}, false
	}
	return q.items[0], true
}

// Add is the order insert 0x4BAC60 (i44 Q3, i48 2). The kind compare
// 0x4BB9D0 tests the kind dword only:
//   - same kind as the running order (Cur): ignored, except BLOCK (4), whose
//     deadline is refreshed, and APPROACH_ENEMY (12) with a changed p1, p2
//     or p3, which takes the new p1..p4 and restarts (0x4378A0: the unit
//     stops and idles, the executor starts over; priority and deadline stay);
//   - same kind already pending: ignored (the in-place refresh after the
//     pending scan is dead code);
//   - otherwise inserted sorted by priority, FIFO among equals.
func (q *OrderQueue) Add(o Order) {
	if c := q.Cur; c != nil && c.ID == o.ID {
		switch {
		case o.ID == OrderBlock:
			c.Deadline = o.Deadline
			q.update(c.ID, func(e *Order) { e.Deadline = o.Deadline })
		case o.ID == OrderApproachEnemy && (c.P[0] != o.P[0] || c.P[1] != o.P[1] || c.P[2] != o.P[2]):
			c.P, c.Restart = o.P, true
			q.update(c.ID, func(e *Order) { e.P = o.P })
		}
		return
	}
	for i := range q.items {
		if q.items[i].ID == o.ID {
			return
		}
	}
	i := 0
	for i < len(q.items) && q.items[i].Prio >= o.Prio {
		i++
	}
	q.items = append(q.items, Order{})
	copy(q.items[i+1:], q.items[i:])
	q.items[i] = o
}

// update applies fn to the queued entry of kind id (the running order's copy).
func (q *OrderQueue) update(id int, fn func(*Order)) {
	for i := range q.items {
		if q.items[i].ID == id {
			fn(&q.items[i])
			return
		}
	}
}

// SetParam rewrites param i (0..3) of the queued order with the given id: the
// executors that freeze or flip a param (FOLLOW_FORMATION target, MOVE_ON_TRACK
// end, SPECIAL_MOVEMENT repeat count) write into the queue entry, which is the
// authoritative copy.
func (q *OrderQueue) SetParam(id, i, v int) {
	for k := range q.items {
		if q.items[k].ID == id && i >= 0 && i < 4 {
			q.items[k].P[i] = v
			return
		}
	}
}

// ClearTeam clears the path-share flag (+0x32) of the queued order with the
// given id for the rest of that order [C i65 1].
func (q *OrderQueue) ClearTeam(id int) {
	q.update(id, func(o *Order) { o.Team = false })
}

// Remove drops the order with the given id (an executor finished it).
func (q *OrderQueue) Remove(id int) {
	out := q.items[:0]
	for _, o := range q.items {
		if o.ID != id {
			out = append(out, o)
		}
	}
	q.items = out
}

// Expire drops entries whose deadline < now (0x4BAF80).
func (q *OrderQueue) Expire(now uint32) {
	out := q.items[:0]
	for _, o := range q.items {
		if o.Deadline >= now {
			out = append(out, o)
		}
	}
	q.items = out
}

// ExpireKeep is Expire except that the order with id keep survives (the BLOCK
// executor decides for itself when its deadline ends the guard, 0x4BF240).
func (q *OrderQueue) ExpireKeep(now uint32, keep int) {
	out := q.items[:0]
	for _, o := range q.items {
		if o.Deadline >= now || o.ID == keep {
			out = append(out, o)
		}
	}
	q.items = out
}

// Issue is ORDER (0x661340): queue the order on u with deadline clock+timeout,
// and when team is set (or the order is APPROACH_ENEMY) also on every living
// member of u's leader's team, then on the leader itself, each with
// priority-1, the same params and deadline, Team set and Issuer = u
// [C i38 2.3].
func Issue(w World, u, id, prio int, team bool, p1, p2, p3, p4, timeoutMs int) {
	o := Order{ID: id, Prio: prio, P: [4]int{p1, p2, p3, p4}, Deadline: w.Clock() + uint32(timeoutMs)}
	tr := tracerOf(w)
	add := func(m int, o Order, kind string) {
		q := w.Queue(m)
		if tr != nil {
			tr.TraceOrder(m, o, kind, u, q.Has(o.ID) || (q.Cur != nil && q.Cur.ID == o.ID))
		}
		q.Add(o)
	}
	add(u, o, "own")
	if !team && id != OrderApproachEnemy {
		return
	}
	leader := w.Leader(u)
	if leader == 0 {
		return
	}
	members := w.TeamMembers(leader)
	if id == OrderFollowFormation {
		// 0x4BB8D0: no propagation when a living teammate already runs or
		// queues FOLLOW_FORMATION. The issuer's own order is queued either way.
		for _, m := range members {
			if m != u && !w.Dead(m) && (w.CurrentOrder(m) == OrderFollowFormation || w.Queue(m).Has(OrderFollowFormation)) {
				return
			}
		}
	}
	tl := w.RawTask(leader)
	mo := o
	mo.Prio, mo.Team, mo.Issuer = prio-1, true, u
	// approachBusy is the order-12 skip: the unit has a target (+0x2D7) or is
	// running APPROACH_ENEMY (the current order, not the whole queue).
	approachBusy := func(m int) bool {
		return id == OrderApproachEnemy && (w.Target(m) != 0 || w.CurrentOrder(m) == OrderApproachEnemy)
	}
	for _, m := range members {
		// The original does not skip m == u; the de-duplication makes the
		// re-queue harmless, so the issuer is skipped here.
		if m == u || m == leader || w.Dead(m) {
			continue
		}
		tm := w.RawTask(m)
		if !(tm == tl || tm == 0 || tl == 0) {
			continue
		}
		if approachBusy(m) {
			continue
		}
		if id == OrderFollowFormation && w.Class(m) == 8 {
			continue
		}
		add(m, mo, "member")
	}
	// Leader block after the member loop.
	if leader == u || id == OrderFollowFormation || w.Dead(leader) {
		return
	}
	if ti := w.RawTask(u); !(tl == 0 || ti == 0 || tl == ti) || approachBusy(leader) {
		return
	}
	add(leader, mo, "leader")
}

// order is shorthand for a non-team order with up to 4 params.
func order(w World, u, id, prio int, p ...int) { issueN(w, u, id, prio, false, p) }

func teamOrder(w World, u, id, prio int, p ...int) { issueN(w, u, id, prio, true, p) }

// issueN: last element of p is the timeout in ms; preceding are params 1..4.
func issueN(w World, u, id, prio int, team bool, p []int) {
	var a [4]int
	n := len(p) - 1
	copy(a[:], p[:n])
	Issue(w, u, id, prio, team, a[0], a[1], a[2], a[3], p[n])
}

// OrderTracer is the optional -ai-trace hook of a World: Issue reports every
// order insert (kind own, member or leader; dup when the queue already holds
// or runs that id). TraceOn false (or no implementation) costs nothing.
type OrderTracer interface {
	TraceOn() bool
	TraceOrder(u int, o Order, kind string, issuer int, dup bool)
}

func tracerOf(w World) OrderTracer {
	if t, ok := w.(OrderTracer); ok && t.TraceOn() {
		return t
	}
	return nil
}
