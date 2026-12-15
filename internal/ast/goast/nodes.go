package goast

import "cgotranslator/internal/token"

type Node interface {
	Pos() token.Position
}

// File is the top-level Go source file: a package clause, imports, and a
// list of top-level declarations.
type File struct {
	Position token.Position
	Package  string
	Imports  []*ImportSpec
	Decls    []Decl
}

func (n *File) Pos() token.Position { return n.Position }

type ImportSpec struct {
	Position token.Position
	Name     string // optional alias; "" means none
	Path     string // unquoted import path
}

func (n *ImportSpec) Pos() token.Position { return n.Position }

// === Declarations ==========================================================

type Decl interface {
	Node
	declNode()
}

type FuncDecl struct {
	Position token.Position
	Name     string
	Params   []*Field
	Results  []*Field // empty = no result; subset assumes 0 or 1 result
	Body     *BlockStmt
}

func (n *FuncDecl) Pos() token.Position { return n.Position }
func (*FuncDecl) declNode()             {}

// GenDecl groups var / const / type declarations. Both single and parenthesised
// forms collapse to the same shape.
type GenDecl struct {
	Position token.Position
	Tok      token.TokenType // VAR, CONST, TYPE
	Specs    []Spec
}

func (n *GenDecl) Pos() token.Position { return n.Position }
func (*GenDecl) declNode()             {}

type Spec interface {
	Node
	specNode()
}

type ValueSpec struct {
	Position token.Position
	Names    []string
	Type     Expr // optional
	Values   []Expr
}

func (n *ValueSpec) Pos() token.Position { return n.Position }
func (*ValueSpec) specNode()             {}

type TypeSpec struct {
	Position token.Position
	Name     string
	Type     Expr
}

func (n *TypeSpec) Pos() token.Position { return n.Position }
func (*TypeSpec) specNode()             {}

type Field struct {
	Position token.Position
	Names    []string // empty for return-only fields without names
	Type     Expr
}

func (n *Field) Pos() token.Position { return n.Position }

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

type AssignStmt struct {
	Position token.Position
	Lhs      []Expr
	Tok      token.TokenType // ASSIGN, DEFINE, PLUS_EQ, ...
	Rhs      []Expr
}

func (n *AssignStmt) Pos() token.Position { return n.Position }
func (*AssignStmt) stmtNode()             {}

type IncDecStmt struct {
	Position token.Position
	X        Expr
	Tok      token.TokenType // INC or DEC
}

func (n *IncDecStmt) Pos() token.Position { return n.Position }
func (*IncDecStmt) stmtNode()             {}

type IfStmt struct {
	Position token.Position
	Init     Stmt // nullable
	Cond     Expr
	Body     *BlockStmt
	Else     Stmt // *IfStmt | *BlockStmt | nil
}

func (n *IfStmt) Pos() token.Position { return n.Position }
func (*IfStmt) stmtNode()             {}

type ForStmt struct {
	Position token.Position
	Init     Stmt // optional
	Cond     Expr // optional
	Post     Stmt // optional
	Body     *BlockStmt
}

func (n *ForStmt) Pos() token.Position { return n.Position }
func (*ForStmt) stmtNode()             {}

type ReturnStmt struct {
	Position token.Position
	Results  []Expr
}

func (n *ReturnStmt) Pos() token.Position { return n.Position }
func (*ReturnStmt) stmtNode()             {}

type BranchStmt struct {
	Position token.Position
	Tok      token.TokenType // BREAK or CONTINUE
}

func (n *BranchStmt) Pos() token.Position { return n.Position }
func (*BranchStmt) stmtNode()             {}

type DeclStmt struct {
	Decl Decl
}

func (n *DeclStmt) Pos() token.Position { return n.Decl.Pos() }
func (*DeclStmt) stmtNode()             {}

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
	Kind     token.TokenType // INT, FLOAT, STRING, RAW_STRING, CHAR
	Value    string          // raw lexeme (without surrounding quotes for STRING)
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

type UnaryExpr struct {
	Position token.Position
	Op       token.TokenType
	X        Expr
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
}

func (n *SelectorExpr) Pos() token.Position { return n.Position }
func (*SelectorExpr) exprNode()             {}

type ParenExpr struct {
	Position token.Position
	X        Expr
}

func (n *ParenExpr) Pos() token.Position { return n.Position }
func (*ParenExpr) exprNode()             {}

type ArrayType struct {
	Position token.Position
	Len      Expr // *BasicLit (INT) for fixed-size; nil reserved for slices (out of subset)
	Elem     Expr
}

func (n *ArrayType) Pos() token.Position { return n.Position }
func (*ArrayType) exprNode()             {}

type StructType struct {
	Position token.Position
	Fields   []*Field
}

func (n *StructType) Pos() token.Position { return n.Position }
func (*StructType) exprNode()             {}

type CompositeLit struct {
	Position token.Position
	Type     Expr // may be nil if inferred from context
	Elts     []Expr
}

func (n *CompositeLit) Pos() token.Position { return n.Position }
func (*CompositeLit) exprNode()             {}

// KeyValueExpr is used inside CompositeLit for `Field: value` form.
type KeyValueExpr struct {
	Position token.Position
	Key      Expr
	Value    Expr
}

func (n *KeyValueExpr) Pos() token.Position { return n.Position }
func (*KeyValueExpr) exprNode()             {}
