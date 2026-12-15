// Package ctoir converts a parsed C AST (cast.File) into the common IR.
//
// It mirrors gotoir in shape: a recursive walk, accumulated errors, no full
// semantic analysis. Identifier resolution and full type propagation are
// expected from a later semantic pass.
//
// Key normalisations:
//   - `cast.AssignExpr` at statement position becomes `ir.AssignStmt`.
//   - `cast.UnaryExpr` with `++`/`--` at statement position becomes `ir.IncDecStmt`.
//   - `printf(...)` / `scanf(...)` calls are lifted to `ir.PrintStmt` / `ir.ScanStmt`.
//   - `typedef struct Foo {...} Foo;` splits into a StructDecl plus a TypeDecl
//     whose underlying is `NamedType{"Foo"}` — same shape Go-side produces.
package ctoir

import (
	"cgotranslator/internal/ast/cast"
	"cgotranslator/internal/debug"
	"cgotranslator/internal/errors"
	"cgotranslator/internal/ir"
	"cgotranslator/internal/token"
)

// Translate converts a cast.File into an ir.Program. Errors are accumulated;
// the IR is returned alongside so callers can still inspect partial output.
func Translate(file *cast.File) (*ir.Program, error) {
	t := &translator{}
	prog := &ir.Program{}
	debug.Translate().Debug("ctoir start", "decls", len(file.Decls))
	for _, d := range file.Decls {
		for _, dd := range t.translateDecl(d, true) {
			prog.Decls = append(prog.Decls, dd)
		}
	}
	debug.Translate().Debug("ctoir done", "outDecls", len(prog.Decls), "errors", len(t.errs.Errs))
	return prog, t.errs.Err()
}

type translator struct {
	errs errors.List
}

func (t *translator) errf(pos token.Position, format string, args ...any) {
	t.errs.Add(errors.New(errors.PhaseTrans, pos, format, args...))
}

// === Declarations ==========================================================

func (t *translator) translateDecl(d cast.Decl, isGlobal bool) []ir.Decl {
	switch n := d.(type) {
	case *cast.FuncDecl:
		return []ir.Decl{t.translateFuncDecl(n)}
	case *cast.VarDecl:
		return []ir.Decl{t.translateVarDecl(n, isGlobal)}
	case *cast.StructDecl:
		return []ir.Decl{t.translateStructDecl(n)}
	case *cast.TypedefDecl:
		return t.translateTypedefDecl(n)
	}
	t.errf(d.Pos(), "unsupported declaration %T", d)
	return nil
}

func (t *translator) translateFuncDecl(fn *cast.FuncDecl) *ir.FuncDecl {
	debug.Translate().Debug("FuncDecl", "name", fn.Name, "params", len(fn.Params))
	out := &ir.FuncDecl{Position: fn.Position, Name: fn.Name}
	if fn.ReturnType != nil && !isVoid(fn.ReturnType) {
		out.ReturnType = t.translateType(fn.ReturnType)
	}
	for _, p := range fn.Params {
		out.Params = append(out.Params, &ir.Param{
			Position: p.Position,
			Name:     p.Name,
			Type:     t.translateType(p.Type),
		})
	}
	if fn.Body != nil {
		out.Body = t.translateBlock(fn.Body)
	}
	return out
}

func (t *translator) translateVarDecl(v *cast.VarDecl, isGlobal bool) *ir.VarDecl {
	var init ir.Expr
	if v.Init != nil {
		init = t.translateExpr(v.Init)
	}
	return &ir.VarDecl{
		Position: v.Position,
		Name:     v.Name,
		Type:     t.translateType(v.Type),
		Init:     init,
		IsGlobal: isGlobal || v.IsGlobal,
		IsConst:  v.Type != nil && v.Type.Const,
	}
}

func (t *translator) translateStructDecl(s *cast.StructDecl) *ir.StructDecl {
	out := &ir.StructDecl{Position: s.Position, Name: s.Name}
	for _, f := range s.Fields {
		out.Fields = append(out.Fields, &ir.Field{
			Position: f.Position,
			Name:     f.Name,
			Type:     t.translateType(f.Type),
		})
	}
	return out
}

// translateTypedefDecl normalises C's `typedef struct Foo { ... } Foo;` to
// the same (StructDecl, TypeDecl) pair the Go front-end produces. For plain
// aliases like `typedef int Score;` it emits only the TypeDecl.
func (t *translator) translateTypedefDecl(td *cast.TypedefDecl) []ir.Decl {
	var out []ir.Decl
	if td.EmbeddedStruct != nil {
		// The struct tag may be empty in source (`typedef struct { ... } Foo;`);
		// use the typedef name so back-ends can refer to it.
		sd := t.translateStructDecl(td.EmbeddedStruct)
		if sd.Name == "" {
			sd.Name = td.Name
		}
		if sd.Position == (token.Position{}) {
			sd.Position = td.Position
		}
		out = append(out, sd)
		// If the typedef name matches the struct tag we don't need a separate
		// TypeDecl — they already share an identifier in C and IR.
		if sd.Name == td.Name {
			return out
		}
		out = append(out, &ir.TypeDecl{
			Position:   td.Position,
			Name:       td.Name,
			Underlying: &ir.NamedType{Name: sd.Name},
		})
		return out
	}
	out = append(out, &ir.TypeDecl{
		Position:   td.Position,
		Name:       td.Name,
		Underlying: t.translateType(td.Underlying),
	})
	return out
}

// === Types =================================================================

func (t *translator) translateType(tn *cast.TypeName) ir.Type {
	if tn == nil {
		return nil
	}
	base := t.basicFromSpecs(tn)
	if base == nil {
		// Unknown type spec — best-effort NamedType so we don't lose the name.
		if len(tn.Specs) > 0 {
			base = &ir.NamedType{Name: tn.Specs[len(tn.Specs)-1]}
		} else {
			t.errf(tn.Position, "empty type spec")
			return nil
		}
	}
	// Array dimensions wrap the element type, outermost first.
	for i := len(tn.Array) - 1; i >= 0; i-- {
		base = &ir.ArrayType{Elem: base, Size: tn.Array[i]}
	}
	if tn.PtrLevel > 0 {
		// Pointers are out of the subset; record the underlying type and let
		// downstream phases reject as needed.
		t.errf(tn.Position, "pointer types are not supported in subset")
	}
	return base
}

// basicFromSpecs reduces the ordered spec list to an IR type. Recognised forms:
// "void", "int", "unsigned int", "long", "long long", "long double",
// "signed char", "float", "double", "char", "_Bool"/"bool", the standard
// {int,uint}{8,16,32,64}_t, size_t/ssize_t, and "struct <Tag>".
func (t *translator) basicFromSpecs(tn *cast.TypeName) ir.Type {
	if len(tn.Specs) >= 2 && tn.Specs[0] == "struct" {
		return &ir.NamedType{Name: tn.Specs[1]}
	}

	var (
		unsigned bool
		isLong   int
		isShort  bool
		baseKind = ""
	)
	for _, s := range tn.Specs {
		switch s {
		case "unsigned":
			unsigned = true
		case "signed":
			// default; no-op
		case "long":
			isLong++
		case "short":
			isShort = true
		case "int", "char", "float", "double", "void", "bool", "_Bool":
			baseKind = s
		default:
			// width-specific aliases — these stand alone.
			if bt := fixedWidthAlias(s); bt != nil {
				return bt
			}
			// User typedef (anything we don't recognise) — NamedType.
			if baseKind == "" {
				return &ir.NamedType{Name: s}
			}
		}
	}

	if baseKind == "" {
		// `unsigned x;` is shorthand for `unsigned int x;` in C.
		if unsigned || isLong > 0 || isShort {
			baseKind = "int"
		} else {
			return nil
		}
	}

	switch baseKind {
	case "void":
		return ir.Void()
	case "bool", "_Bool":
		return ir.Bool()
	case "char":
		bt := &ir.BasicType{Kind: ir.KindChar, Bits: 8, Unsigned: unsigned}
		return bt
	case "int":
		bits := 0
		switch {
		case isShort:
			bits = 16
		case isLong >= 2:
			bits = 64
		case isLong == 1:
			// `long int` is platform-dependent in C; pick 64 as the safer choice
			// for the subset, since that's what most 64-bit systems use.
			bits = 64
		}
		return &ir.BasicType{Kind: ir.KindInt, Bits: bits, Unsigned: unsigned}
	case "float":
		return ir.Float32()
	case "double":
		if isLong >= 1 {
			// `long double` is wider than 64 bits on some platforms; round to
			// 64 for the subset — we don't have a long-double IR kind.
			return ir.Float64()
		}
		return ir.Float64()
	}
	return nil
}

func fixedWidthAlias(name string) ir.Type {
	switch name {
	case "int8_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 8}
	case "int16_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 16}
	case "int32_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 32}
	case "int64_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 64}
	case "uint8_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 8, Unsigned: true}
	case "uint16_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 16, Unsigned: true}
	case "uint32_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 32, Unsigned: true}
	case "uint64_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 64, Unsigned: true}
	case "size_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 64, Unsigned: true}
	case "ssize_t":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 64}
	}
	return nil
}

func isVoid(tn *cast.TypeName) bool {
	if tn == nil {
		return true
	}
	if tn.PtrLevel > 0 || len(tn.Array) > 0 {
		return false
	}
	return len(tn.Specs) == 1 && tn.Specs[0] == "void"
}

// === Statements ============================================================

func (t *translator) translateBlock(b *cast.BlockStmt) *ir.Block {
	if b == nil {
		return nil
	}
	out := &ir.Block{Position: b.Position}
	for _, s := range b.List {
		if ss := t.translateStmt(s); ss != nil {
			out.Stmts = append(out.Stmts, ss)
		}
	}
	return out
}

func (t *translator) translateStmt(s cast.Stmt) ir.Stmt {
	switch n := s.(type) {
	case *cast.BlockStmt:
		return t.translateBlock(n)
	case *cast.DeclStmt:
		decls := t.translateDecl(n.Decl, false)
		if len(decls) == 1 {
			return &ir.DeclStmt{Position: n.Pos(), Decl: decls[0]}
		}
		blk := &ir.Block{Position: n.Pos()}
		for _, d := range decls {
			blk.Stmts = append(blk.Stmts, &ir.DeclStmt{Position: d.Pos(), Decl: d})
		}
		return blk
	case *cast.IfStmt:
		return t.translateIf(n)
	case *cast.ForStmt:
		return t.translateFor(n)
	case *cast.WhileStmt:
		return &ir.WhileStmt{Position: n.Position, Cond: t.translateExpr(n.Cond), Body: t.blockify(n.Body)}
	case *cast.DoWhileStmt:
		return &ir.DoWhileStmt{Position: n.Position, Cond: t.translateExpr(n.Cond), Body: t.blockify(n.Body)}
	case *cast.ReturnStmt:
		r := &ir.ReturnStmt{Position: n.Position}
		if n.Value != nil {
			r.Value = t.translateExpr(n.Value)
		}
		return r
	case *cast.BranchStmt:
		switch n.Tok {
		case token.BREAK:
			return &ir.BreakStmt{Position: n.Position}
		case token.CONTINUE:
			return &ir.ContinueStmt{Position: n.Position}
		}
		t.errf(n.Position, "unsupported branch %s", n.Tok)
		return nil
	case *cast.ExprStmt:
		return t.translateExprStmt(n)
	}
	t.errf(s.Pos(), "unsupported statement %T", s)
	return nil
}

// blockify ensures that single-statement bodies (e.g. `for (...) x++;`) end up
// inside an *ir.Block, since IR-level For/While/If bodies want a Block.
func (t *translator) blockify(s cast.Stmt) *ir.Block {
	if s == nil {
		return nil
	}
	if b, ok := s.(*cast.BlockStmt); ok {
		return t.translateBlock(b)
	}
	st := t.translateStmt(s)
	if st == nil {
		return &ir.Block{Position: s.Pos()}
	}
	if b, ok := st.(*ir.Block); ok {
		return b
	}
	return &ir.Block{Position: s.Pos(), Stmts: []ir.Stmt{st}}
}

func (t *translator) translateIf(n *cast.IfStmt) *ir.IfStmt {
	out := &ir.IfStmt{
		Position: n.Position,
		Cond:     t.translateExpr(n.Cond),
		Then:     t.blockify(n.Then),
	}
	switch e := n.Else.(type) {
	case nil:
		// no else
	case *cast.BlockStmt:
		out.Else = t.translateBlock(e)
	case *cast.IfStmt:
		nested := t.translateIf(e)
		out.Else = &ir.Block{Position: e.Position, Stmts: []ir.Stmt{nested}}
	default:
		out.Else = t.blockify(e)
	}
	return out
}

func (t *translator) translateFor(n *cast.ForStmt) ir.Stmt {
	body := t.blockify(n.Body)
	if n.Init == nil && n.Post == nil {
		if n.Cond == nil {
			return &ir.ForStmt{Position: n.Position, Body: body}
		}
		return &ir.WhileStmt{Position: n.Position, Cond: t.translateExpr(n.Cond), Body: body}
	}
	f := &ir.ForStmt{Position: n.Position, Body: body}
	if n.Init != nil {
		f.Init = t.translateStmt(n.Init)
	}
	if n.Cond != nil {
		f.Cond = t.translateExpr(n.Cond)
	}
	if n.Post != nil {
		f.Post = t.exprAsStmt(n.Post, n.Position)
	}
	return f
}

// translateExprStmt lifts a few expression shapes to dedicated IR statements:
//
//   - printf / scanf calls   → PrintStmt / ScanStmt
//   - assignment expressions → AssignStmt
//   - prefix / postfix ++/-- → IncDecStmt
//
// Everything else stays an ExprStmt wrapping the translated expression.
func (t *translator) translateExprStmt(n *cast.ExprStmt) ir.Stmt {
	return t.exprAsStmt(n.X, n.Pos())
}

func (t *translator) exprAsStmt(e cast.Expr, pos token.Position) ir.Stmt {
	switch x := e.(type) {
	case *cast.CallExpr:
		if io := t.recogniseStdioCall(x); io != nil {
			return io
		}
	case *cast.AssignExpr:
		return &ir.AssignStmt{
			Position: x.Position,
			Op:       cAssignOp(x.Op),
			Target:   t.translateExpr(x.Lhs),
			Value:    t.translateExpr(x.Rhs),
		}
	case *cast.UnaryExpr:
		if x.Op == token.INC || x.Op == token.DEC {
			return &ir.IncDecStmt{
				Position: x.Position,
				Target:   t.translateExpr(x.X),
				Inc:      x.Op == token.INC,
			}
		}
	}
	expr := t.translateExpr(e)
	if expr == nil {
		return nil
	}
	return &ir.ExprStmt{Position: pos, X: expr}
}

// === Expressions ===========================================================

func (t *translator) translateExpr(e cast.Expr) ir.Expr {
	switch n := e.(type) {
	case *cast.Ident:
		// C's `true`/`false` are macros from <stdbool.h>; in the subset we still
		// honour them as bool literals when the parser handed them as idents.
		switch n.Name {
		case "true":
			return &ir.Literal{Position: n.Position, Kind: ir.LitBool, Value: true, Type: ir.Bool()}
		case "false":
			return &ir.Literal{Position: n.Position, Kind: ir.LitBool, Value: false, Type: ir.Bool()}
		case "NULL":
			return &ir.Literal{Position: n.Position, Kind: ir.LitNil}
		}
		return &ir.Ident{Position: n.Position, Name: n.Name}
	case *cast.BasicLit:
		return t.translateLit(n)
	case *cast.ParenExpr:
		return t.translateExpr(n.X)
	case *cast.UnaryExpr:
		// Prefix ++/-- as an expression — IR has no such expr node. Emit a
		// CallExpr-shaped placeholder so the tree stays valid, with an error.
		if n.Op == token.INC || n.Op == token.DEC {
			t.errf(n.Position, "%s in expression position is not supported; use as statement", n.Op)
			return t.translateExpr(n.X)
		}
		op, ok := cUnaryOp(n.Op)
		if !ok {
			t.errf(n.Position, "unsupported unary operator %s", n.Op)
			return nil
		}
		return &ir.UnaryExpr{Position: n.Position, Op: op, Operand: t.translateExpr(n.X)}
	case *cast.BinaryExpr:
		op, ok := cBinaryOp(n.Op)
		if !ok {
			t.errf(n.Position, "unsupported binary operator %s", n.Op)
			return nil
		}
		return &ir.BinaryExpr{
			Position: n.Position,
			Op:       op,
			Left:     t.translateExpr(n.X),
			Right:    t.translateExpr(n.Y),
		}
	case *cast.AssignExpr:
		// Assignment inside a larger expression is legal C but not in the
		// subset (and IR has no AssignExpr). Flag it and lower to the RHS so
		// the tree still type-checks.
		t.errf(n.Position, "assignment in expression position is not supported")
		return t.translateExpr(n.Rhs)
	case *cast.CallExpr:
		args := make([]ir.Expr, 0, len(n.Args))
		for _, a := range n.Args {
			args = append(args, t.translateExpr(a))
		}
		return &ir.CallExpr{Position: n.Position, Func: t.translateExpr(n.Fun), Args: args}
	case *cast.IndexExpr:
		return &ir.IndexExpr{
			Position: n.Position,
			Array:    t.translateExpr(n.X),
			Index:    t.translateExpr(n.Index),
		}
	case *cast.SelectorExpr:
		// `p->field` and `p.field` flatten to the same MemberExpr; the
		// indirection-vs-direct distinction is lost in IR (we don't model
		// pointers in the subset).
		return &ir.MemberExpr{
			Position: n.Position,
			Object:   t.translateExpr(n.X),
			Field:    n.Sel,
		}
	case *cast.CastExpr:
		return &ir.CastExpr{
			Position: n.Position,
			Expr:     t.translateExpr(n.X),
			Type:     t.translateType(n.Type),
		}
	}
	t.errf(e.Pos(), "unsupported expression %T", e)
	return nil
}

func (t *translator) translateLit(lit *cast.BasicLit) ir.Expr {
	switch lit.Kind {
	case token.INT:
		v, _ := lit.Decoded.(int64)
		return &ir.Literal{Position: lit.Position, Kind: ir.LitInt, Value: v, Type: ir.Int()}
	case token.FLOAT:
		v, _ := lit.Decoded.(float64)
		return &ir.Literal{Position: lit.Position, Kind: ir.LitFloat, Value: v, Type: ir.Float64()}
	case token.STRING:
		v, _ := lit.Decoded.(string)
		return &ir.Literal{Position: lit.Position, Kind: ir.LitString, Value: v, Type: ir.String_()}
	case token.CHAR:
		v, _ := lit.Decoded.(rune)
		return &ir.Literal{Position: lit.Position, Kind: ir.LitChar, Value: v, Type: ir.Char()}
	}
	t.errf(lit.Position, "unknown literal kind %s", lit.Kind)
	return nil
}

func cUnaryOp(tt token.TokenType) (ir.UnOp, bool) {
	switch tt {
	case token.PLUS:
		return ir.UnPlus, true
	case token.MINUS:
		return ir.UnMinus, true
	case token.NOT:
		return ir.UnNot, true
	case token.TILDE:
		return ir.UnBitNot, true
	}
	return 0, false
}

func cBinaryOp(tt token.TokenType) (ir.BinOp, bool) {
	switch tt {
	case token.PLUS:
		return ir.BinAdd, true
	case token.MINUS:
		return ir.BinSub, true
	case token.STAR:
		return ir.BinMul, true
	case token.SLASH:
		return ir.BinDiv, true
	case token.PERCENT:
		return ir.BinMod, true
	case token.EQ:
		return ir.BinEq, true
	case token.NEQ:
		return ir.BinNeq, true
	case token.LT:
		return ir.BinLt, true
	case token.LEQ:
		return ir.BinLeq, true
	case token.GT:
		return ir.BinGt, true
	case token.GEQ:
		return ir.BinGeq, true
	case token.LAND:
		return ir.BinAnd, true
	case token.LOR:
		return ir.BinOr, true
	case token.AMP:
		return ir.BinBitAnd, true
	case token.PIPE:
		return ir.BinBitOr, true
	case token.CARET:
		return ir.BinBitXor, true
	case token.LSHIFT:
		return ir.BinShl, true
	case token.RSHIFT:
		return ir.BinShr, true
	}
	return 0, false
}

func cAssignOp(tt token.TokenType) ir.AssignOp {
	switch tt {
	case token.ASSIGN:
		return ir.AssignSimple
	case token.PLUS_EQ:
		return ir.AssignAdd
	case token.MINUS_EQ:
		return ir.AssignSub
	case token.STAR_EQ:
		return ir.AssignMul
	case token.SLASH_EQ:
		return ir.AssignDiv
	case token.PERCENT_EQ:
		return ir.AssignMod
	case token.AMP_EQ:
		return ir.AssignBitAnd
	case token.PIPE_EQ:
		return ir.AssignBitOr
	case token.CARET_EQ:
		return ir.AssignBitXor
	case token.LSHIFT_EQ:
		return ir.AssignShl
	case token.RSHIFT_EQ:
		return ir.AssignShr
	}
	return ir.AssignSimple
}

// === stdio recognition =====================================================

// recogniseStdioCall lifts printf / scanf calls to IR Print/Scan statements.
// Anything unrecognised stays a regular call expression — the caller decides
// how to wrap it.
func (t *translator) recogniseStdioCall(call *cast.CallExpr) ir.Stmt {
	id, ok := call.Fun.(*cast.Ident)
	if !ok {
		return nil
	}
	switch id.Name {
	case "printf":
		if len(call.Args) == 0 {
			t.errf(call.Position, "printf needs at least a format string")
			return nil
		}
		format, ok := constString(call.Args[0])
		if !ok {
			t.errf(call.Position, "printf format must be a string literal in subset")
			return nil
		}
		args := make([]ir.Expr, 0, len(call.Args)-1)
		for _, a := range call.Args[1:] {
			args = append(args, t.translateExpr(a))
		}
		return &ir.PrintStmt{Position: call.Position, Format: format, Args: args}
	case "puts":
		// puts("s") => Println-equivalent. We don't have an explicit "println"
		// op, so emit a PrintStmt with format "%s" and Newline=true.
		if len(call.Args) != 1 {
			t.errf(call.Position, "puts expects exactly one argument")
			return nil
		}
		return &ir.PrintStmt{
			Position: call.Position,
			Format:   "%s",
			Args:     []ir.Expr{t.translateExpr(call.Args[0])},
			Newline:  true,
		}
	case "scanf":
		if len(call.Args) == 0 {
			t.errf(call.Position, "scanf needs at least a format string")
			return nil
		}
		format, ok := constString(call.Args[0])
		if !ok {
			t.errf(call.Position, "scanf format must be a string literal in subset")
			return nil
		}
		targets := make([]ir.Expr, 0, len(call.Args)-1)
		for _, a := range call.Args[1:] {
			// scanf takes pointers (`&x`); strip the `&` so IR sees the target.
			if u, ok := a.(*cast.UnaryExpr); ok && u.Op == token.AMP {
				targets = append(targets, t.translateExpr(u.X))
				continue
			}
			targets = append(targets, t.translateExpr(a))
		}
		return &ir.ScanStmt{Position: call.Position, Format: format, Targets: targets}
	}
	return nil
}

func constString(e cast.Expr) (string, bool) {
	lit, ok := e.(*cast.BasicLit)
	if !ok {
		return "", false
	}
	if lit.Kind != token.STRING {
		return "", false
	}
	if s, ok := lit.Decoded.(string); ok {
		return s, true
	}
	return lit.Value, true
}
