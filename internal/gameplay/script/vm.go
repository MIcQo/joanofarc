package script

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	fscript "joanofarc/internal/format/script"
)

// Run codes returned by a node's run (g1 Q2.1).
const (
	RunErr     = -1 // error: reset and abort
	RunBlocked = 0  // suspended; cursors are kept
	RunDone    = 1  // finished / continue
	RunExit    = 2  // exit: unwind the pass
)

// Func is a built-in. It receives the evaluated arguments (after the name).
type Func func(c *Ctx, a Args) (Value, error)

// Registry maps built-in ids (format/script table) to implementations.
type Registry map[int]Func

// Predicate is a WAIT completion test for a call: true when finished. Ids
// without a predicate are always complete (0x6509E0).
type Predicate func(c *Ctx, a Args) bool

// Predicates maps built-in ids to completion predicates.
type Predicates map[int]Predicate

// BlockingIDs are the only built-ins whose completion can block a WAIT
// (g1 Q2.1): 11 FUNC ids, the ACTION give_order and two DIALOG ids.
var BlockingIDs = map[int]string{
	0x12D: "start_cut_scene_camera", 0x130: "start_buy_interface", 0x149: "display_title_screen",
	0x14A: "pause_script", 0x181: "show_scenario_brief", 0x128: "start_cut_scene",
	0x129: "start_cut_scene_2", 0x12E: "change_camera_in_cut_scene", 0x186: "is_cut_scene_finished",
	0x12F: "is_cut_scene_status_black_screen", 0x18E: "show_letter_interface",
	fscript.IDGiveOrder: "give_order",
	// DIALOG node done-test 0x660E60: add_dialog blocks only in a cut scene,
	// add_choice_dialog until a choice is made (builtins_world.go).
	0x13C: "add_dialog", 0x13F: "add_choice_dialog",
}

// Scenario is the script-visible scenario state (i3 §2): per step four
// 32-bit dwords (bit flags, event flags 1..3; bit index is 1-based,
// (idx-1)&31) and a single global backup slot holding all four.
type Scenario struct {
	Stage      int
	Mode       int // set_scenario_mode: NORMAL 0, INTERACT 1, TRAINING 2, BATTLE 3
	Flags      uint32
	Event      [3]uint32
	FlagBackup [4]uint32
}

// GameRNG is the script (gameplay) RNG: the original LCG (0x590540) on its
// own stream, independent of the simulation RNG in internal/engine/rng.
type GameRNG struct{ S uint32 }

// Rand returns 0..n-1. 0x590540 advances the state first, so a non-positive
// range still consumes one draw; the product ends in a LOGICAL shift right by
// 15 (0x590576, i21), so a negative range wraps like the original.
func (r *GameRNG) Rand(n int) int {
	r.S = r.S*0x015A4E35 + 1
	return int(uint32(int32(n)*int32((r.S>>16)&0x7FFF)) >> 15)
}

// Config creates a VM.
type Config struct {
	Host  Host
	Funcs Registry   // nil = Core()
	Preds Predicates // nil with Funcs nil = core predicates
	State *Scenario  // nil = new
	Seed  uint32     // initial state of the script RNG (deterministic; default 0)
	// Rand, when set, replaces the private script RNG so the VM draws from the
	// one shared simulation stream (0xA45FA8, i21): the function returns 0..n-1
	// like GameRNG.Rand.
	Rand   func(n int) int
	Log    *slog.Logger
	Trace  func(name string, args []Value) // called for every built-in call
	Unimpl func(id int, name string)       // called once per unimplemented id
}

// VM runs one script tree. The tree is compiled into nodes that keep their
// own cursors, so Tick resumes exactly where the last pass blocked.
type VM struct {
	cfg   Config
	log   *slog.Logger
	state *Scenario
	reg   Registry
	preds Predicates
	src   *fscript.Script
	root  *rootNode
	vars  []Value
	// includes holds the compiled include roots by lower-case path.
	includes map[string]*includeNode

	// pauseDeadline is the one global pause_script deadline (0xA6A254).
	pauseDeadline int64
	rng           GameRNG
	warned        map[int]bool
	ctx           Ctx
	// Ticks counts Tick calls; Err is the last runtime error.
	Ticks int
	Err   error
}

// New compiles sc into a VM. All cursors are at the start, run-once flags are
// clear and variables hold their declared initial values, which is the state
// after a (re)load.
func New(sc *fscript.Script, cfg Config) *VM {
	vm := &VM{cfg: cfg, src: sc, warned: map[int]bool{}}
	vm.log = cfg.Log
	if vm.log == nil {
		vm.log = slog.Default()
	}
	vm.state = cfg.State
	if vm.state == nil {
		vm.state = &Scenario{}
	}
	vm.reg, vm.preds = cfg.Funcs, cfg.Preds
	if vm.reg == nil {
		vm.reg, vm.preds = Core()
	}
	vm.rng.S = cfg.Seed
	vm.ctx = Ctx{VM: vm, Host: cfg.Host, ScriptPath: sc.Path}
	vm.Reload()
	return vm
}

// Reload discards the execution state and re-compiles the script: fresh
// cursors, init{} flags clear, INT variables at their declared values, no
// pause. Retail saves do not serialise the VM, so this is what loading does
// (g1: init{} re-runs after load). The scenario state is kept.
func (vm *VM) Reload() {
	vm.vars = make([]Value, vm.src.NumVars)
	var init func(sc *fscript.Script)
	init = func(sc *fscript.Script) {
		for _, v := range sc.Vars {
			vm.vars[v.Slot] = zero(v.Type)
		}
	}
	init(vm.src)
	vm.initIncludes(vm.src.Body)
	vm.pauseDeadline = 0
	vm.root = &rootNode{}
	vm.includes = nil // a rebuild re-parses every named root: no stale cursors or run-once flags
	vm.root.kids = vm.compile(vm.src.Body.Stmts, vm.root)
	vm.Err = nil
}

func (vm *VM) initIncludes(b *fscript.Block) {
	var walk func(ss []fscript.Stmt)
	walk = func(ss []fscript.Stmt) {
		for _, s := range ss {
			switch n := s.(type) {
			case *fscript.Include:
				for _, v := range n.Script.Vars {
					vm.vars[v.Slot] = zero(v.Type)
				}
				walk(n.Script.Body.Stmts)
			case *fscript.Block:
				walk(n.Stmts)
			case *fscript.Init:
				walk(n.Body.Stmts)
			case *fscript.If:
				walk(n.Then)
				walk(n.Else)
			}
		}
	}
	walk(b.Stmts)
}

// State returns the scenario state (stage, flags, mode).
func (vm *VM) State() *Scenario { return vm.state }

// ScriptPaths returns the root script's path followed by every included
// SCRIPT(...) file's path in source order (deduplicated). Used to load every
// per-script voice RES (0x63F580 -> 0x639560).
func (vm *VM) ScriptPaths() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		k := strings.ToLower(p)
		if !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	if vm.src != nil {
		add(vm.src.Path)
		var walk func(ss []fscript.Stmt)
		walk = func(ss []fscript.Stmt) {
			for _, s := range ss {
				switch n := s.(type) {
				case *fscript.Include:
					p := n.Script.Path
					if p == "" {
						p = n.Path
					}
					add(p)
					walk(n.Script.Body.Stmts)
				case *fscript.Block:
					walk(n.Stmts)
				case *fscript.Init:
					walk(n.Body.Stmts)
				case *fscript.If:
					walk(n.Then)
					walk(n.Else)
				}
			}
		}
		walk(vm.src.Body.Stmts)
	}
	return out
}

// Var returns the value of a file-local variable by (case-insensitive) name,
// searching the root file first; for tests and debugging.
func (vm *VM) Var(name string) (Value, bool) {
	var find func(sc *fscript.Script) (Value, bool)
	find = func(sc *fscript.Script) (Value, bool) {
		for _, v := range sc.Vars {
			if equalFold(v.Name, name) {
				return vm.vars[v.Slot], true
			}
		}
		return Value{}, false
	}
	return find(vm.src)
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'Z' {
			x += 32
		}
		if y >= 'A' && y <= 'Z' {
			y += 32
		}
		if x != y {
			return false
		}
	}
	return true
}

// Tick runs the root once (root->run(0)); the result is informational, the
// driver ignores it like 0x471620 does.
func (vm *VM) Tick() int {
	vm.Ticks++
	r := vm.root.run(vm)
	return r
}

// PauseDeadline exposes the global pause_script deadline (ms on Host.Clock).
func (vm *VM) PauseDeadline() int64 { return vm.pauseDeadline }

// Ctx is passed to built-ins.
type Ctx struct {
	VM   *VM
	Host Host
	// Call is the call node being executed (name, id, parse-time NameID).
	Call *fscript.Call
	// ScriptPath is the enclosing SCRIPT file's path (0x6509A0 in 0x65FD70).
	ScriptPath string
}

// State returns the scenario state.
func (c *Ctx) State() *Scenario { return c.VM.state }

// callBuiltin dispatches one call. Unimplemented ids log once and return the
// zero value of the table's result type.
func (vm *VM) callBuiltin(call *fscript.Call, args Args) (Value, error) {
	if vm.cfg.Trace != nil {
		vm.cfg.Trace(call.Name, args)
	}
	f, ok := vm.reg[call.ID]
	var v Value
	if ok {
		c := vm.ctx
		c.Call = call
		var err error
		v, err = f(&c, args)
		if errors.Is(err, ErrUnimplemented) {
			ok = false // the host lacks the system this built-in needs
		} else if err != nil {
			return Value{}, fmt.Errorf("%s: %w", call.Name, err)
		}
	}
	if !ok {
		if !vm.warned[call.ID] {
			vm.warned[call.ID] = true
			vm.log.Debug("script built-in not implemented", "name", call.Name, "id", call.ID)
			if vm.cfg.Unimpl != nil {
				vm.cfg.Unimpl(call.ID, call.Name)
			}
		}
		return zero(call.Result), nil
	}
	return coerce(v, call.Result), nil
}

// done is a call's completion predicate.
func (vm *VM) done(call *fscript.Call, args Args) bool {
	p, ok := vm.preds[call.ID]
	if !ok {
		return true
	}
	c := vm.ctx
	c.Call = call
	return p(&c, args)
}

func (vm *VM) fail(line int, err error) int {
	vm.Err = fmt.Errorf("script line %d: %w", line, err)
	vm.log.Warn("script error", "err", vm.Err)
	return RunErr
}

// ---- expression evaluation -------------------------------------------------

func (vm *VM) eval(e fscript.Expr) (Value, error) {
	switch n := e.(type) {
	case *fscript.Num:
		if n.IsFloat {
			return Float(n.F), nil
		}
		return Int(n.I), nil
	case *fscript.Str:
		return Str(n.S), nil
	case *fscript.VarRef:
		return vm.vars[n.Var.Slot], nil
	case *fscript.Call:
		args, err := vm.evalArgs(n)
		if err != nil {
			return Value{}, err
		}
		return vm.callBuiltin(n, args)
	case *fscript.Unary:
		x, err := vm.eval(n.X)
		if err != nil {
			return Value{}, err
		}
		if n.Op == "!" {
			return Bool(!x.Truth()), nil
		}
		switch x.T {
		case fscript.Int:
			return Int(-x.I), nil
		case fscript.Float:
			return Float(-x.F), nil
		}
		return Value{}, fmt.Errorf("%w: unary - on string", errMismatch)
	case *fscript.Binary:
		l, err := vm.eval(n.L)
		if err != nil {
			return Value{}, err
		}
		switch n.Op {
		case "&&":
			// Short-circuits only inside math expressions (S08 §2.1).
			if !n.Eager && !l.Truth() {
				return Int(0), nil
			}
			r, err := vm.eval(n.R)
			if err != nil {
				return Value{}, err
			}
			return Bool(l.Truth() && r.Truth()), nil
		case "||": // never short-circuits
			r, err := vm.eval(n.R)
			if err != nil {
				return Value{}, err
			}
			return Bool(l.Truth() || r.Truth()), nil
		}
		r, err := vm.eval(n.R)
		if err != nil {
			return Value{}, err
		}
		return binop(n.Op, l, r)
	}
	return Value{}, fmt.Errorf("unknown expression node %T", e)
}

func (vm *VM) evalArgs(c *fscript.Call) (Args, error) {
	args := make(Args, len(c.Args))
	for i, a := range c.Args {
		v, err := vm.eval(a)
		if err != nil {
			return nil, err
		}
		args[i] = v
	}
	return args, nil
}

// ---- nodes ------------------------------------------------------------------

type node interface{ run(vm *VM) int }

// container is a node with a persistent cursor and a parent (for exit).
type container interface {
	node
	reset()
	parentOf() container
}

type base struct{ parent container }

func (b *base) parentOf() container { return b.parent }

func (vm *VM) compile(ss []fscript.Stmt, parent container) []node {
	var out []node
	for _, s := range ss {
		out = append(out, vm.compileStmt(s, parent))
	}
	return out
}

func (vm *VM) compileStmt(s fscript.Stmt, parent container) node {
	switch n := s.(type) {
	case *fscript.Block:
		b := &blockNode{base: base{parent}}
		b.kids = vm.compile(n.Stmts, b)
		return b
	case *fscript.Include:
		// The included script is a standalone root (parent 0): exit inside
		// it resets only its own containers (i3 §1).
		// 0x645DE0 parses a named root once and every include site points at
		// that root, so all sites share its cursors, run-once state and
		// variables (i21): the node is built at the first site only.
		key := strings.ToLower(n.Path)
		if b, ok := vm.includes[key]; ok {
			return b
		}
		p := n.Script.Path
		if p == "" {
			p = n.Path
		}
		b := &includeNode{path: p}
		if vm.includes == nil {
			vm.includes = map[string]*includeNode{}
		}
		vm.includes[key] = b
		b.kids = vm.compile(n.Script.Body.Stmts, b)
		return b
	case *fscript.Init:
		b := &onceNode{base: base{parent}}
		b.kids = vm.compile(n.Body.Stmts, b)
		return b
	case *fscript.If:
		in := &ifNode{base: base{parent}, line: n.Line, cond: n.Cond}
		in.then = vm.compile(n.Then, in)
		in.els = vm.compile(n.Else, in)
		return in
	case *fscript.Wait:
		w := &waitNode{base: base{parent}}
		for _, st := range n.Stmts {
			w.kids = append(w.kids, vm.compileStmt(st, w))
		}
		return w
	case *fscript.Exit:
		return &exitNode{parent: parent}
	case *fscript.CallStmt:
		return &callNode{line: n.Line, call: n.Call}
	case *fscript.Assign:
		a := &assignNode{line: n.Line, v: n.Var, e: n.Expr}
		a.call, _ = n.Expr.(*fscript.Call)
		return a
	case *fscript.Decl:
		return &declNode{line: n.Line, v: n.Var, init: n.Init}
	}
	panic(fmt.Sprintf("script: unknown statement %T", s))
}

// run drives a child list with a cursor. exitCode is what a child's RunExit
// becomes (root: RunDone).
func runKids(vm *VM, kids []node, cur *int, exitCode int) (int, bool) {
	if len(kids) == 0 {
		return RunDone, true
	}
	for {
		switch r := kids[*cur].run(vm); r {
		case RunBlocked:
			return RunBlocked, true
		case RunErr:
			*cur = 0
			return RunErr, true
		case RunExit:
			return exitCode, true
		default:
			*cur++
			if *cur >= len(kids) {
				*cur = 0
				return RunDone, false
			}
		}
	}
}

// rootNode is the script root (0x649060): exit ends the pass with 1.
type rootNode struct {
	base
	kids []node
	cur  int
}

func (n *rootNode) reset() { n.cur = 0 }
func (n *rootNode) run(vm *VM) int {
	r, _ := runKids(vm, n.kids, &n.cur, RunDone)
	return r
}

// includeNode is a SCRIPT("file") include (0x645D40): the included root runs
// standalone, so exit (code 2) ends only the included pass; the parent then
// continues. Only a blocked pass (0) suspends the parent (i3 §1).
type includeNode struct {
	base
	path string
	kids []node
	cur  int
}

func (n *includeNode) reset() { n.cur = 0 }
func (n *includeNode) run(vm *VM) int {
	prev := vm.ctx.ScriptPath
	vm.ctx.ScriptPath = n.path
	r, _ := runKids(vm, n.kids, &n.cur, RunDone)
	vm.ctx.ScriptPath = prev
	if r == RunBlocked {
		return RunBlocked
	}
	return RunDone
}

// blockNode is a plain {} block (0x63F790): exit propagates.
type blockNode struct {
	base
	kids []node
	cur  int
}

func (n *blockNode) reset() { n.cur = 0 }
func (n *blockNode) run(vm *VM) int {
	r, _ := runKids(vm, n.kids, &n.cur, RunExit)
	return r
}

// onceNode is init{} (0x63FB80/0x63FDE0): the flag is set only after a
// complete traversal; exit inside restarts it.
type onceNode struct {
	base
	kids []node
	cur  int
	done bool
}

func (n *onceNode) reset() { n.cur = 0 }
func (n *onceNode) run(vm *VM) int {
	if n.done {
		return RunDone
	}
	r, _ := runKids(vm, n.kids, &n.cur, RunExit)
	if r == RunDone {
		n.done = true
	}
	return r
}

// ifNode (0x6456F0): the condition is evaluated once on entry; later ticks
// resume inside the chosen branch without re-evaluating it.
type ifNode struct {
	base
	line      int
	cond      fscript.Expr
	then, els []node
	active    bool
	branch    []node
	cur       int
}

func (n *ifNode) reset() { n.active, n.branch, n.cur = false, nil, 0 }
func (n *ifNode) run(vm *VM) int {
	if !n.active {
		v, err := vm.eval(n.cond)
		if err != nil {
			return vm.fail(n.line, err)
		}
		n.active, n.cur = true, 0
		if v.Truth() {
			n.branch = n.then
		} else {
			n.branch = n.els
		}
	}
	for n.cur < len(n.branch) {
		switch r := n.branch[n.cur].run(vm); r {
		case RunBlocked:
			return RunBlocked
		case RunErr, RunExit:
			n.reset()
			return r
		}
		n.cur++
	}
	n.reset()
	return RunDone
}

// exitNode resets every enclosing container's cursor and returns 2 (0x640690).
type exitNode struct{ parent container }

func (n *exitNode) run(vm *VM) int {
	for p := n.parent; p != nil; p = p.parentOf() {
		p.reset()
	}
	return RunExit
}

// callNode is a call statement; it remembers its last evaluated arguments for
// the WAIT completion test.
type callNode struct {
	line int
	call *fscript.Call
	args Args
}

func (n *callNode) run(vm *VM) int {
	args, err := vm.evalArgs(n.call)
	if err != nil {
		return vm.fail(n.line, err)
	}
	n.args = args
	if _, err := vm.callBuiltin(n.call, args); err != nil {
		return vm.fail(n.line, err)
	}
	return RunDone
}
func (n *callNode) done(vm *VM) bool { return vm.done(n.call, n.args) }

type assignNode struct {
	line int
	v    *fscript.Var
	e    fscript.Expr
	call *fscript.Call // set when the right-hand side is a bare call
	args Args
}

func (n *assignNode) run(vm *VM) int {
	if n.call != nil {
		args, err := vm.evalArgs(n.call)
		if err != nil {
			return vm.fail(n.line, err)
		}
		n.args = args
		v, err := vm.callBuiltin(n.call, args)
		if err != nil {
			return vm.fail(n.line, err)
		}
		vm.vars[n.v.Slot] = coerce(v, n.v.Type)
		return RunDone
	}
	v, err := vm.eval(n.e)
	if err != nil {
		return vm.fail(n.line, err)
	}
	vm.vars[n.v.Slot] = coerce(v, n.v.Type)
	return RunDone
}
func (n *assignNode) done(vm *VM) bool {
	if n.call == nil {
		return true
	}
	return vm.done(n.call, n.args)
}

// declNode evaluates a declaration initialiser once.
type declNode struct {
	line   int
	v      *fscript.Var
	init   fscript.Expr
	inited bool
}

func (n *declNode) run(vm *VM) int {
	if n.init == nil || n.inited {
		return RunDone
	}
	v, err := vm.eval(n.init)
	if err != nil {
		return vm.fail(n.line, err)
	}
	n.inited = true
	vm.vars[n.v.Slot] = coerce(v, n.v.Type)
	return RunDone
}

// waitNode (0x640370): first entry runs every statement once ("kick off"),
// later ticks only poll the completion predicates of the calls.
type waitNode struct {
	base
	kids    []node
	started bool
}

func (n *waitNode) reset() {}
func (n *waitNode) run(vm *VM) int {
	if len(n.kids) == 0 {
		return RunDone
	}
	if !n.started {
		for _, k := range n.kids {
			if r := k.run(vm); r == RunErr {
				return RunErr
			}
		}
		n.started = true
	}
	for _, k := range n.kids {
		var ok bool
		switch c := k.(type) {
		case *callNode:
			ok = c.done(vm)
		case *assignNode:
			ok = c.done(vm)
		default:
			ok = true
		}
		if !ok {
			return RunBlocked
		}
	}
	n.started = false
	return RunDone
}
