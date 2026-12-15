// Package cast holds the C abstract syntax tree.
//
// Compared to goast we add a CTypeExpr / CDeclarator pair so the parser can
// represent C's "declaration specifiers + declarator" split before the
// translator collapses it to an IR Type.
package cast

import "cgotranslator/internal/token"

type Node interface {
	Pos() token.Position
}

// File is one .c translation unit.
type File struct {
	Position token.Position
	Decls    []Decl
}

func (n *File) Pos() token.Position { return n.Position }

// === Declarations ==========================================================

type Decl interface {
	Node
	declNode()
}

// FuncDecl is either a prototype (Body == nil) or a definition.
type FuncDecl struct {
	Position   token.Position
	Name       string
	ReturnType *TypeName
	Params     []*Param
	Variadic   bool
	Body       *BlockStmt // nil for prototypes
	Static     bool
	Extern     bool
}

func (n *FuncDecl) Pos() token.Position { return n.Position }
func (*FuncDecl) declNode()             {}

type Param struct {
	Position token.Position
	Type     *TypeName
	Name     string // may be "" for unnamed prototypes
}

func (n *Param) Pos() token.Position { return n.Position }

// VarDecl is a single variable declaration. A `int x, y;` source line produces
// two VarDecls in the AST (the parser de-shares the type spec).
type VarDecl struct {
	Position token.Position
	Type     *TypeName
	Name     string
	Init     Expr // optional
	IsGlobal bool
	Static   bool
	Extern   bool
}

func (n *VarDecl) Pos() token.Position { return n.Position }
func (*VarDecl) declNode()             {}

// StructDecl declares a struct type. When emitted standalone the form is
// `struct Name { fields };`. When wrapped in a typedef it appears under
// TypedefDecl.Underlying instead.
type StructDecl struct {
	Position token.Position
	Name     string
	Fields   []*Field
}

func (n *StructDecl) Pos() token.Position { return n.Position }
func (*StructDecl) declNode()             {}

type Field struct {
	Position token.Position
	Type     *TypeName
	Name     string
}

func (n *Field) Pos() token.Position { return n.Position }

// TypedefDecl is `typedef <underlying> <name>;`. Underlying carries the full
// type spelling, possibly a struct definition for the common
// `typedef struct Foo { ... } Foo;` idiom.
type TypedefDecl struct {
	Position   token.Position
	Name       string
	Underlying *TypeName
	// EmbeddedStruct is set when the typedef wraps an inline struct definition;
	// the translator hoists it into a StructDecl + TypedefDecl in IR.
	EmbeddedStruct *StructDecl
}

func (n *TypedefDecl) Pos() token.Position { return n.Position }
func (*TypedefDecl) declNode()             {}

// === Types =================================================================

// TypeName represents a C type spelling such as `int`, `unsigned long`,
// `struct Foo`, or `Point`. Arrays appear at the declarator level (next to
// the variable name), not here, since C's grammar is declarator-based.
type TypeName struct {
	Position token.Position
	Specs    []string // ordered list, e.g. {"unsigned", "int"} or {"struct", "Foo"}
	Const    bool
	// Array dimensions attached to the variable, outermost first. Nil = scalar.
	Array []int
	// Pointer level (number of *). Out of subset; kept so the parser doesn't
	// have to error mid-expression.
	PtrLevel int
}

func (n *TypeName) Pos() token.Position { return n.Position }

// === Statements ============================================================

type Stmt interface {
	Node
	stmtNode()
}

type BlockStmt struct {
	Position token.Position
	List     []Stmt
}

func (n *BlockStmt) Pos() token.Position { return n.Position }
func (*BlockStmt) stmtNode()             {}

type ExprStmt struct {
	X Expr
}

func (n *ExprStmt) Pos() token.Position { return n.X.Pos() }
func (*ExprStmt) stmtNode()             {}

// DeclStmt wraps a local declaration (var or typedef).
type DeclStmt struct {
	Decl Decl
}

func (n *DeclStmt) Pos() token.Position { return n.Decl.Pos() }
func (*DeclStmt) stmtNode()             {}

type IfStmt struct {
	Position token.Position
	Cond     Expr
	Then     Stmt
	Else     Stmt // nil if absent
}

func (n *IfStmt) Pos() token.Position { return n.Position }
func (*IfStmt) stmtNode()             {}

type ForStmt struct {
	Position token.Position
	Init     Stmt // may be DeclStmt, ExprStmt, or nil
	Cond     Expr // may be nil
	Post     Expr // may be nil
	Body     Stmt
}

func (n *ForStmt) Pos() token.Position { return n.Position }
func (*ForStmt) stmtNode()             {}

type WhileStmt struct {
	Position token.Position
	Cond     Expr
	Body     Stmt
}

func (n *WhileStmt) Pos() token.Position { return n.Position }
func (*WhileStmt) stmtNode()             {}

type DoWhileStmt struct {
	Position token.Position
	Body     Stmt
	Cond     Expr
}

func (n *DoWhileStmt) Pos() token.Position { return n.Position }
func (*DoWhileStmt) stmtNode()             {}

type ReturnStmt struct {
	Position token.Position
	Value    Expr // nil for bare `return;`
}

func (n *ReturnStmt) Pos() token.Position { return n.Position }
func (*ReturnStmt) stmtNode()             {}

type BranchStmt struct {
	Position token.Position
	Tok      token.TokenType // BREAK or CONTINUE
}

func (n *BranchStmt) Pos() token.Position { return n.Position }
func (*BranchStmt) stmtNode()             {}

// === Expressions ===========================================================

type Expr interface {
	Node
	exprNode()
}

type Ident struct {
	Position token.Position
	Name     string
}

func (n *Ident) Pos() token.Position { return n.Position }
func (*Ident) exprNode()             {}

type BasicLit struct {
	Position token.Position
	Kind     token.TokenType // INT, FLOAT, STRING, CHAR
	Value    string          // raw lexeme
	Decoded  any             // int64 / float64 / string / rune
}

func (n *BasicLit) Pos() token.Position { return n.Position }
func (*BasicLit) exprNode()             {}

type BinaryExpr struct {
	Position token.Position
	Op       token.TokenType
	X, Y     Expr
}

func (n *BinaryExpr) Pos() token.Position { return n.Position }
func (*BinaryExpr) exprNode()             {}

type AssignExpr struct {
	Position token.Position
	Op       token.TokenType // ASSIGN or compound
	Lhs, Rhs Expr
}

func (n *AssignExpr) Pos() token.Position { return n.Position }
func (*AssignExpr) exprNode()             {}

type UnaryExpr struct {
	Position token.Position
	Op       token.TokenType
	X        Expr
	Postfix  bool // true for `x++` / `x--`, false otherwise
}

func (n *UnaryExpr) Pos() token.Position { return n.Position }
func (*UnaryExpr) exprNode()             {}

type CallExpr struct {
	Position token.Position
	Fun      Expr
	Args     []Expr
}

func (n *CallExpr) Pos() token.Position { return n.Position }
func (*CallExpr) exprNode()             {}

type IndexExpr struct {
	Position token.Position
	X, Index Expr
}

func (n *IndexExpr) Pos() token.Position { return n.Position }
func (*IndexExpr) exprNode()             {}

type SelectorExpr struct {
	Position token.Position
	X        Expr
	Sel      string
	Arrow    bool // true for `p->field`, false for `p.field`
}

func (n *SelectorExpr) Pos() token.Position { return n.Position }
func (*SelectorExpr) exprNode()             {}

type ParenExpr struct {
	Position token.Position
	X        Expr
}

func (n *ParenExpr) Pos() token.Position { return n.Position }
func (*ParenExpr) exprNode()             {}

type CastExpr struct {
	Position token.Position
	Type     *TypeName
	X        Expr
}

func (n *CastExpr) Pos() token.Position { return n.Position }
func (*CastExpr) exprNode()             {}
