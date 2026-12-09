package script

// Script is one parsed file: its (optional) quoted name, body and the file-local
// variables. Variable slots are unique across the whole include tree so a
// runtime can keep one value array; NumVars on the root script is the total.
type Script struct {
	Name    string // quoted block name, e.g. "S1L1.sce" or "HUMAN_ARCHER"
	Path    string // path the file was opened with (empty for the root of Parse)
	Body    *Block
	Vars    []*Var // declared in this file (not in its includes)
	NumVars int    // total slots in the tree (root script only)
}

// Var is a file-local variable.
type Var struct {
	Name string
	Type ResultType // Int or String (Float for FLOAT decls)
	Slot int
}

// Stmt is a statement node.
type Stmt interface{ StmtLine() int }

// Expr is an expression node.
type Expr interface{ exprNode() }

// Block is a "{ ... }" statement list.
type Block struct {
	Line  int
	Stmts []Stmt
}

// Decl declares one variable (INT a = expr). Init may be nil.
type Decl struct {
	Line int
	Var  *Var
	Init Expr
}

// Init is an init{} run-once block.
type Init struct {
	Line int
	Body *Block
}

// Wait is a WAIT{} block; its statements are calls and assignments only.
type Wait struct {
	Line  int
	Stmts []Stmt
}

// If has Then and Else statement lists (Else is empty without an else branch;
// "else if" puts the nested If in Else).
type If struct {
	Line int
	Cond Expr
	Then []Stmt
	Else []Stmt
}

// Exit ends the current script pass.
type Exit struct{ Line int }

// Include is SCRIPT("file"): the file was opened and parsed at parse time.
type Include struct {
	Line   int
	Path   string
	Script *Script
}

// CallStmt is a FUNC/DIALOG/CAMERA/ACTION used as a statement.
type CallStmt struct {
	Line int
	Call *Call
}

// Assign is var = expr.
type Assign struct {
	Line int
	Var  *Var
	Expr Expr
}

// StmtLine implementations.
func (s *Block) StmtLine() int    { return s.Line }
func (s *Decl) StmtLine() int     { return s.Line }
func (s *Init) StmtLine() int     { return s.Line }
func (s *Wait) StmtLine() int     { return s.Line }
func (s *If) StmtLine() int       { return s.Line }
func (s *Exit) StmtLine() int     { return s.Line }
func (s *Include) StmtLine() int  { return s.Line }
func (s *CallStmt) StmtLine() int { return s.Line }
func (s *Assign) StmtLine() int   { return s.Line }

// CallKind is the call statement keyword.
type CallKind uint8

// Call kinds (tokens 0x17-0x1A).
const (
	KindFunc CallKind = iota
	KindDialog
	KindCamera
	KindAction
)

func (k CallKind) String() string {
	return [...]string{"FUNC", "DIALOG", "CAMERA", "ACTION"}[k]
}

// Call invokes a built-in. ID and Result come from the built-in table;
// NameID is the parse-time resolution of the 2nd argument for give_order
// (order name), give_task and give_team_task (task name); 0 when unresolved.
type Call struct {
	Line   int
	Kind   CallKind
	Name   string
	ID     int
	Result ResultType
	NameID int
	Args   []Expr
}

// Num is a numeric literal.
type Num struct {
	IsFloat bool
	I       int
	F       float64
}

// Str is a string literal.
type Str struct{ S string }

// VarRef reads a variable.
type VarRef struct{ Var *Var }

// Unary is '!' or '-'.
type Unary struct {
	Op string
	X  Expr
}

// Binary is a binary operator. Eager marks the condition-level '&&'/'||' of an
// if(...) (S08 §2.1: both operands are always evaluated); inside math
// expressions '&&' short-circuits and '||' never does.
type Binary struct {
	Op    string
	L, R  Expr
	Eager bool
}

func (*Num) exprNode()    {}
func (*Str) exprNode()    {}
func (*VarRef) exprNode() {}
func (*Unary) exprNode()  {}
func (*Binary) exprNode() {}
func (*Call) exprNode()   {}
