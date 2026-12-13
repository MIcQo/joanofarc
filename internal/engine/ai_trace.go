package engine

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"joanofarc/internal/ai"
)

// aiTracer is the -ai-trace dev diagnostic: one slog line per AI think, per
// order insert (with its source) and per write of the hero's target +0x2D7.
// aiRuntime.tr is nil when the flag is off; every hook starts with that nil
// test, so a normal run pays nothing.
type aiTracer struct {
	log *slog.Logger
	f   *os.File
	// ctx names the code path currently running ("think", "exec", "script",
	// "hit", "facility", "tick"); it is the SOURCE of orders and target writes.
	ctx string
	// think state: the unit being thought for and the searches it ran.
	cur      int
	searches []string
	// heroTarget is the last hero target seen; heroNoted says a writer logged
	// the change already (the end-of-tick poll reports the rest).
	heroTarget int
}

func newAITracer(path string) (*aiTracer, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	h := slog.NewTextHandler(f, &slog.HandlerOptions{ReplaceAttr: func(g []string, a slog.Attr) slog.Attr {
		if len(g) == 0 && (a.Key == slog.TimeKey || a.Key == slog.LevelKey) {
			return slog.Attr{}
		}
		return a
	}})
	return &aiTracer{log: slog.New(h), f: f, ctx: "tick"}, nil
}

// Close flushes the trace file.
func (t *aiTracer) Close() {
	if t != nil && t.f != nil {
		t.f.Close()
		t.f = nil
	}
}

// with runs fn under source ctx and restores the previous one.
func (rt *aiRuntime) traceCtx(ctx string) (prev string) {
	if rt.tr == nil {
		return ""
	}
	prev, rt.tr.ctx = rt.tr.ctx, ctx
	return prev
}

func (rt *aiRuntime) traceRestore(prev string) {
	if rt.tr != nil {
		rt.tr.ctx = prev
	}
}

func (rt *aiRuntime) traceName(u int) string {
	if en := rt.ents[u]; en != nil {
		return en.typeName
	}
	return "?"
}

// side classifies u against the hero: hero, ally, enemy or neutral.
func (rt *aiRuntime) traceSide(u int) string {
	if u == rt.hero {
		return "hero"
	}
	en, h := rt.ents[u], rt.ents[rt.hero]
	if en == nil || h == nil {
		return "?"
	}
	if rt.hostile(en, h) {
		return "enemy"
	}
	if en.nation == h.nation {
		return "ally"
	}
	return "neutral"
}

func (rt *aiRuntime) traceDistHero(u int) int {
	if u == rt.hero || rt.ents[u] == nil || rt.ents[rt.hero] == nil {
		return 0
	}
	return int(rt.Dist(u, rt.hero))
}

// traceSearch records one search of the think in progress.
func (rt *aiRuntime) traceSearch(u int, filter string, r, fromLeader, ang1, res int) {
	t := rt.tr
	if t == nil || t.cur == 0 {
		return
	}
	who := ""
	if t.cur != u {
		who = fmt.Sprintf("[of %d]", u) // a search made on another unit (the followed unit's T)
	}
	t.searches = append(t.searches, fmt.Sprintf("%s%s@%d/fl%d/a%d=>%d(d%d)", filter, who, r, fromLeader, ang1, res, rt.traceDistHero(res)))
}

// traceThinkBegin marks the start of a think of u (before ai.Update).
func (rt *aiRuntime) traceThinkBegin(u int) {
	if t := rt.tr; t != nil {
		t.cur, t.searches, t.ctx = u, t.searches[:0], "think"
	}
}

// traceThinkEnd logs the think when ai.Update actually ran the dispatcher.
func (rt *aiRuntime) traceThinkEnd(en *aiEnt, thought bool) {
	t := rt.tr
	if t == nil {
		return
	}
	t.cur, t.ctx = 0, "tick"
	if !thought || !en.hasRow {
		return
	}
	u := en.rec
	lead := rt.Leader(u)
	task := rt.Task(u)
	followed := rt.TaskPara(u, 1)
	lt := 0
	if le := rt.ents[lead]; le != nil {
		lt = le.target
	}
	t.log.Info("think", "clk", rt.clock, "rec", u, "type", en.typeName, "nat", en.nation, "side", rt.traceSide(u),
		"task", task, "own", rt.RawTask(u),
		"p", fmt.Sprintf("%d,%d,%d,%d", followed, rt.TaskPara(u, 2), rt.TaskPara(u, 3), rt.TaskPara(u, 4)),
		"leader", lead, "tgt", en.target, "leaderT", lt, "mode", en.mode, "dHero", rt.traceDistHero(u),
		"followR", rt.FollowRadius(followed), "dFollowed", int(rt.Dist(u, followed)), "searches", strings.Join(t.searches, " "))
}

// TraceOn / TraceOrder implement ai.OrderTracer.
func (rt *aiRuntime) TraceOn() bool { return rt.tr != nil }

func (rt *aiRuntime) TraceOrder(u int, o ai.Order, kind string, issuer int, dup bool) {
	t := rt.tr
	if t == nil {
		return
	}
	src := t.ctx
	if kind != "own" {
		src = "team-0x661340/" + kind + "(" + t.ctx + ")"
	}
	t.log.Info("order", "clk", rt.clock, "rec", u, "type", rt.traceName(u), "side", rt.traceSide(u), "id", o.ID,
		"p", fmt.Sprintf("%d,%d,%d,%d", o.P[0], o.P[1], o.P[2], o.P[3]), "prio", o.Prio, "timeout", int(o.Deadline)-int(rt.clock),
		"src", src, "issuer", issuer, "dup", dup, "dHero", rt.traceDistHero(u), "tgt", rt.get(u).target,
		"tgtDist", rt.traceDistHero(o.P[0]))
}

// traceOrderPost logs an order posted straight to a unit (postOrder).
func (rt *aiRuntime) traceOrderPost(u int, o ai.Order) {
	if rt.tr != nil {
		rt.TraceOrder(u, o, "own", u, false)
	}
}

// traceTarget logs a write of unit u's target (+0x2D7) when u is the hero.
func (rt *aiRuntime) traceTarget(u, old, now int, who string) {
	t := rt.tr
	if t == nil || u != rt.hero || old == now {
		return
	}
	t.heroTarget = now
	t.log.Info("hero_target", "clk", rt.clock, "old", old, "new", now, "newType", rt.traceName(now), "who", who, "ctx", t.ctx)
}

// traceTick runs at the end of tick: it reports hero target changes no
// explicit writer logged.
func (rt *aiRuntime) traceTick() {
	t := rt.tr
	if t == nil {
		return
	}
	if h := rt.ents[rt.hero]; h != nil && h.target != t.heroTarget {
		rt.traceTarget(rt.hero, t.heroTarget, h.target, "unattributed(poll)")
	}
}
