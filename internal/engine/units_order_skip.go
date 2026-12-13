package engine

// OrderSkip is the cut-scene shortcut of give_order's completion 0x661CA0
// (core.go tests the cut state first): a unit with an order queue whose running
// order is id has it stopped by 0x4BB660; otherwise the queued entry with that
// id is removed by 0x4BAEE0 -> 0x584A10. Either way the wait is complete [C: dq
// 0x661CA0, 0x4BB660, 0x584A10]. It reports whether it did either.
func (h *unitsHost) OrderSkip(u, order int) bool {
	if h.Orders.Skip == nil || !h.UnitValid(u) {
		return false
	}
	return h.Orders.Skip(u, order)
}

// skipOrder is the AI-side body of OrderSkip.
func (rt *aiRuntime) skipOrder(u, id int) bool {
	en, ok := rt.ents[u]
	if !ok {
		// Unit without an actor yet: its order waits in pendingOrders.
		pend := rt.pendingOrders[u]
		for i := len(pend) - 1; i >= 0; i-- {
			if pend[i].ID == id {
				rt.pendingOrders[u] = append(pend[:i:i], pend[i+1:]...)
				return true
			}
		}
		return false
	}
	if en.cur != nil && en.cur.ID == id {
		rt.cancelRunning(en)
		return true
	}
	if en.queue.Has(id) {
		en.queue.Remove(id)
		return true
	}
	return false
}
