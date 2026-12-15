package ir

import "cgotranslator/internal/token"

// Node is the root interface for every IR construct.
type Node interface {
	irNode()
	Pos() token.Position
}

type Program struct {
	Position token.Position
	Package  string // name from `package main` (Go) or "" (C)
	Decls    []Decl
}

func (n *Program) Pos() token.Position { return n.Position }
func (*Program) irNode()               {}

// === Declarations ==========================================================

type Decl interface {
	Node
	declNode()
}

type FuncDecl struct {
	Position   token.Position
	Name       string
	Params     []*Param
	ReturnType Type // nil = void / no result
	Body       *Block
}

func (n *FuncDecl) Pos() token.Position { return n.Position }
func (*FuncDecl) irNode()               {}
func (*FuncDecl) declNode()             {}

type Param struct {
	Position token.Position
	Name     string
	Type     Type
}

func (n *Param) Pos() token.Position { return n.Position }

type VarDecl struct {
	Position token.Position
	Name     string
	Type     Type // may be nil if Init drives type inference
	Init     Expr // optional
	IsGlobal bool
	IsConst  bool
}

func (n *VarDecl) Pos() token.Position { return n.Position }
func (*VarDecl) irNode()               {}
func (*VarDecl) declNode()             {}

type StructDecl struct {
	Position token.Position
	Name     string
	Fields   []*Field
}

func (n *StructDecl) Pos() token.Position { return n.Position }
func (*StructDecl) irNode()               {}
func (*StructDecl) declNode()             {}

type Field struct {
	Position token.Position
	Name     string
	Type     Type
}

func (n *Field) Pos() token.Position { return n.Position }

// TypeDecl handles `type Foo Bar` style aliases when the underlying isn't a
// struct (which uses StructDecl directly).
type TypeDecl struct {
	Position   token.Position
	Name       string
	Underlying Type
}

func (n *TypeDecl) Pos() token.Position { return n.Position }
func (*TypeDecl) irNode()               {}
func (*TypeDecl) declNode()             {}

// === Statements ============================================================

type Stmt interface {
	Node
	stmtNode()
}

type Block struct {
	Position token.Position
	Stmts    []Stmt
}

func (n *Block) Pos() token.Position { return n.Position }
func (*Block) irNode()               {}
func (*Block) stmtNode()             {}

type IfStmt struct {
	Position token.Position
	Init     Stmt // optional simple statement (Go-style `if x := ...; ...`)
	Cond     Expr
	Then     *Block
	Else     *Block // nil if absent. Sequence of `else if` is nested.
}

func (n *IfStmt) Pos() token.Position { return n.Position }
func (*IfStmt) irNode()               {}
func (*IfStmt) stmtNode()             {}

type ForStmt struct {
	Position token.Position
	Init     Stmt
	Cond     Expr // may be nil (infinite loop)
	Post     Stmt
	Body     *Block
}

func (n *ForStmt) Pos() token.Position { return n.Position }
func (*ForStmt) irNode()               {}
func (*ForStmt) stmtNode()             {}

// WhileStmt is kept distinct from ForStmt to give back-ends an idiomatic
// rendering target (`while` in C). Go-side prints it as `for cond {}`.
type WhileStmt struct {
	Position token.Position
	Cond     Expr
	Body     *Block
}

func (n *WhileStmt) Pos() token.Position { return n.Position }
func (*WhileStmt) irNode()               {}
func (*WhileStmt) stmtNode()             {}

type DoWhileStmt struct {
	Position token.Position
	Cond     Expr
	Body     *Block
}

func (n *DoWhileStmt) Pos() token.Position { return n.Position }
func (*DoWhileStmt) irNode()               {}
func (*DoWhileStmt) stmtNode()             {}

type ReturnStmt struct {
	Position token.Position
	Value    Expr // nil for bare `return`
}

func (n *ReturnStmt) Pos() token.Position { return n.Position }
func (*ReturnStmt) irNode()               {}
func (*ReturnStmt) stmtNode()             {}

type BreakStmt struct{ Position token.Position }

func (n *BreakStmt) Pos() token.Position { return n.Position }
func (*BreakStmt) irNode()               {}
func (*BreakStmt) stmtNode()             {}

type ContinueStmt struct{ Position token.Position }

func (n *ContinueStmt) Pos() token.Position { return n.Position }
func (*ContinueStmt) irNode()               {}
func (*ContinueStmt) stmtNode()             {}

type AssignOp int

const (
	AssignSimple AssignOp = iota
	AssignAdd
	AssignSub
	AssignMul
	AssignDiv
	AssignMod
	AssignBitAnd
	AssignBitOr
	AssignBitXor
	AssignShl
	AssignShr
)

func (op AssignOp) String() string {
	switch op {
	case AssignSimple:
		return "="
	case AssignAdd:
		return "+="
	case AssignSub:
		return "-="
	case AssignMul:
		return "*="
	case AssignDiv:
		return "/="
	case AssignMod:
		return "%="
	case AssignBitAnd:
		return "&="
	case AssignBitOr:
		return "|="
	case AssignBitXor:
		return "^="
	case AssignShl:
		return "<<="
	case AssignShr:
		return ">>="
	}
	return "?="
}

type AssignStmt struct {
	Position token.Position
	Target   Expr
	Value    Expr
	Op       AssignOp
}

func (n *AssignStmt) Pos() token.Position { return n.Position }
func (*AssignStmt) irNode()               {}
func (*AssignStmt) stmtNode()             {}

type IncDecStmt struct {
	Position token.Position
	Target   Expr
	Inc      bool // true = ++, false = --
}

func (n *IncDecStmt) Pos() token.Position { return n.Position }
func (*IncDecStmt) irNode()               {}
func (*IncDecStmt) stmtNode()             {}

type ExprStmt struct {
	Position token.Position
	X        Expr
}

func (n *ExprStmt) Pos() token.Position { return n.Position }
func (*ExprStmt) irNode()               {}
func (*ExprStmt) stmtNode()             {}

type DeclStmt struct {
	Position token.Position
	Decl     Decl
}

func (n *DeclStmt) Pos() token.Position { return n.Position }
func (*DeclStmt) irNode()               {}
func (*DeclStmt) stmtNode()             {}

// PrintStmt represents a recognised I/O write (printf / fmt.Printf / fmt.Println).
//
// Format == "" means there is no format string and arguments should be
// pretty-printed in order (Go's `fmt.Println` style). Newline indicates a
// trailing '\n' is implied (true for `Println`, false for `Printf`).
type PrintStmt struct {
	Position token.Position
	Format   string
	Args     []Expr
	Newline  bool
}

func (n *PrintStmt) Pos() token.Position { return n.Position }
func (*PrintStmt) irNode()               {}
func (*PrintStmt) stmtNode()             {}

// ScanStmt represents recognised I/O read (scanf / fmt.Scan / fmt.Scanf).
type ScanStmt struct {
	Position token.Position
	Format   string
	Targets  []Expr
}

func (n *ScanStmt) Pos() token.Position { return n.Position }
func (*ScanStmt) irNode()               {}
func (*ScanStmt) stmtNode()             {}

// === Expressions ===========================================================

type Expr interface {
	Node
	exprNode()
	ExprType() Type
}

type BinOp int

const (
	BinAdd BinOp = iota
	BinSub
	BinMul
	BinDiv
	BinMod
	BinEq
	BinNeq
	BinLt
	BinLeq
	BinGt
	BinGeq
	BinAnd // &&
	BinOr  // ||
	BinBitAnd
	BinBitOr
	BinBitXor
	BinShl
	BinShr
)

func (op BinOp) String() string {
	return [...]string{
		"+", "-", "*", "/", "%",
		"==", "!=", "<", "<=", ">", ">=",
		"&&", "||",
		"&", "|", "^", "<<", ">>",
	}[op]
}

type UnOp int

const (
	UnPlus UnOp = iota
	UnMinus
	UnNot
	UnBitNot
)

func (op UnOp) String() string {
	return [...]string{"+", "-", "!", "^"}[op]
}

type BinaryExpr struct {
	Position    token.Position
	Op          BinOp
	Left, Right Expr
	Type        Type
}

func (n *BinaryExpr) Pos() token.Position { return n.Position }
func (*BinaryExpr) irNode()               {}
func (*BinaryExpr) exprNode()             {}
func (e *BinaryExpr) ExprType() Type      { return e.Type }

type UnaryExpr struct {
	Position token.Position
	Op       UnOp
	Operand  Expr
	Type     Type
}

func (n *UnaryExpr) Pos() token.Position { return n.Position }
func (*UnaryExpr) irNode()               {}
func (*UnaryExpr) exprNode()             {}
func (e *UnaryExpr) ExprType() Type      { return e.Type }

type CallExpr struct {
	Position token.Position
	Func     Expr
	Args     []Expr
	Type     Type
}

func (n *CallExpr) Pos() token.Position { return n.Position }
func (*CallExpr) irNode()               {}
func (*CallExpr) exprNode()             {}
func (e *CallExpr) ExprType() Type      { return e.Type }

type IndexExpr struct {
	Position token.Position
	Array    Expr
	Index    Expr
	Type     Type
}

func (n *IndexExpr) Pos() token.Position { return n.Position }
func (*IndexExpr) irNode()               {}
func (*IndexExpr) exprNode()             {}
func (e *IndexExpr) ExprType() Type      { return e.Type }

type MemberExpr struct {
	Position token.Position
	Object   Expr
	Field    string
	Type     Type
}

func (n *MemberExpr) Pos() token.Position { return n.Position }
func (*MemberExpr) irNode()               {}
func (*MemberExpr) exprNode()             {}
func (e *MemberExpr) ExprType() Type      { return e.Type }

type Ident struct {
	Position token.Position
	Name     string
	Type     Type
	Sym      *Symbol // resolved during semantic analysis; may be nil before
}

func (n *Ident) Pos() token.Position { return n.Position }
func (*Ident) irNode()               {}
func (*Ident) exprNode()             {}
func (e *Ident) ExprType() Type      { return e.Type }

type LitKind int

const (
	LitInt LitKind = iota
	LitFloat
	LitBool
	LitString
	LitChar
	LitNil
)

type Literal struct {
	Position token.Position
	Kind     LitKind
	Value    any // int64 / float64 / bool / string / rune
	Type     Type
}

func (n *Literal) Pos() token.Position { return n.Position }
func (*Literal) irNode()               {}
func (*Literal) exprNode()             {}
func (e *Literal) ExprType() Type      { return e.Type }

// CastExpr is an explicit type conversion. Inserted by the semantic pass for
// implicit C conversions, kept by Go because Go writes them out anyway.
type CastExpr struct {
	Position token.Position
	Expr     Expr
	Type     Type
}

func (n *CastExpr) Pos() token.Position { return n.Position }
func (*CastExpr) irNode()               {}
func (*CastExpr) exprNode()             {}
func (e *CastExpr) ExprType() Type      { return e.Type }

// CompositeLit is a struct or array literal: `Point{1, 2}` / `[3]int{1, 2, 3}`.
// Elements can be positional (Keys empty) or keyed (`Point{X: 1, Y: 2}`); in
// the keyed form Keys[i] is the field name for Elts[i] and Keys[i] is "" for
// any positional element mixed in (Go allows this, C doesn't).
type CompositeLit struct {
	Position token.Position
	Type     Type
	Keys     []string // len == len(Elts) when any are keyed; otherwise nil
	Elts     []Expr
}

func (n *CompositeLit) Pos() token.Position { return n.Position }
func (*CompositeLit) irNode()               {}
func (*CompositeLit) exprNode()             {}
func (e *CompositeLit) ExprType() Type      { return e.Type }
