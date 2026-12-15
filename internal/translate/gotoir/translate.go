package gotoir

import (
	"strconv"

	"cgotranslator/internal/ast/goast"
	"cgotranslator/internal/errors"
	"cgotranslator/internal/ir"
	"cgotranslator/internal/token"
)

// Translate converts a parsed Go AST file into IR. Errors found along the way
// are accumulated and returned as a single errors.List.
//
// The translator does NOT perform full semantic analysis — it just shapes the
// AST into IR while tagging the obvious things (literal types, recognised
// fmt.* calls). A later semantic pass over IR is responsible for resolving
// identifiers and propagating types through expressions.
func Translate(file *goast.File) (*ir.Program, error) {
	t := &translator{}
	prog := &ir.Program{Package: file.Package}
	for _, d := range file.Decls {
		if dd := t.translateTopDecl(d); dd != nil {
			prog.Decls = append(prog.Decls, dd...)
		}
	}
	return prog, t.errs.Err()
}

type translator struct {
	errs errors.List
}

func (t *translator) errf(pos token.Position, format string, args ...any) {
	t.errs.Add(errors.New(errors.PhaseTrans, pos, format, args...))
}

// translateTopDecl returns a slice because a single GenDecl can produce many
// IR decls (e.g. `var a, b int`).
func (t *translator) translateTopDecl(d goast.Decl) []ir.Decl {
	switch n := d.(type) {
	case *goast.FuncDecl:
		return []ir.Decl{t.translateFuncDecl(n)}
	case *goast.GenDecl:
		return t.translateGenDecl(n, true)
	}
	t.errf(d.Pos(), "unsupported top-level declaration")
	return nil
}

func (t *translator) translateFuncDecl(fn *goast.FuncDecl) *ir.FuncDecl {
	out := &ir.FuncDecl{Position: fn.Position, Name: fn.Name}
	for _, f := range fn.Params {
		ft := t.translateType(f.Type)
		if len(f.Names) == 0 {
			out.Params = append(out.Params, &ir.Param{Position: f.Position, Type: ft})
			continue
		}
		for _, name := range f.Names {
			out.Params = append(out.Params, &ir.Param{Position: f.Position, Name: name, Type: ft})
		}
	}
	switch len(fn.Results) {
	case 0:
		// no result
	case 1:
		r := fn.Results[0]
		out.ReturnType = t.translateType(r.Type)
		// Named-return single result is acceptable; we ignore the name in IR
		// since the subset doesn't use naked returns.
	default:
		t.errf(fn.Position, "multiple return values are not supported in subset")
	}
	if fn.Body != nil {
		out.Body = t.translateBlock(fn.Body)
	}
	return out
}

func (t *translator) translateGenDecl(g *goast.GenDecl, global bool) []ir.Decl {
	var out []ir.Decl
	for _, spec := range g.Specs {
		switch s := spec.(type) {
		case *goast.ValueSpec:
			out = append(out, t.translateValueSpec(s, g.Tok == token.CONST, global)...)
		case *goast.TypeSpec:
			out = append(out, t.translateTypeSpec(s))
		}
	}
	return out
}

func (t *translator) translateValueSpec(v *goast.ValueSpec, isConst, isGlobal bool) []ir.Decl {
	var typ ir.Type
	if v.Type != nil {
		typ = t.translateType(v.Type)
	}
	out := make([]ir.Decl, 0, len(v.Names))
	for i, name := range v.Names {
		var init ir.Expr
		if i < len(v.Values) {
			init = t.translateExpr(v.Values[i])
		}
		out = append(out, &ir.VarDecl{
			Position: v.Position,
			Name:     name,
			Type:     typ,
			Init:     init,
			IsGlobal: isGlobal,
			IsConst:  isConst,
		})
	}
	return out
}

func (t *translator) translateTypeSpec(s *goast.TypeSpec) ir.Decl {
	if st, ok := s.Type.(*goast.StructType); ok {
		fields := make([]*ir.Field, 0, len(st.Fields))
		for _, f := range st.Fields {
			ft := t.translateType(f.Type)
			for _, fname := range f.Names {
				fields = append(fields, &ir.Field{Position: f.Position, Name: fname, Type: ft})
			}
		}
		return &ir.StructDecl{Position: s.Position, Name: s.Name, Fields: fields}
	}
	return &ir.TypeDecl{Position: s.Position, Name: s.Name, Underlying: t.translateType(s.Type)}
}

// === types =================================================================

// goBasicTypes maps the Go predeclared identifiers to IR basic types. The
// Go subset stays signed; unsigned ints from C come in via the C front-end.
func goBasicType(name string) ir.Type {
	switch name {
	case "int":
		return ir.Int()
	case "int8":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 8}
	case "int16":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 16}
	case "int32":
		return ir.Int32()
	case "int64":
		return ir.Int64()
	case "uint":
		return &ir.BasicType{Kind: ir.KindInt, Unsigned: true}
	case "uint8":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 8, Unsigned: true}
	case "uint16":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 16, Unsigned: true}
	case "uint32":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 32, Unsigned: true}
	case "uint64":
		return &ir.BasicType{Kind: ir.KindInt, Bits: 64, Unsigned: true}
	case "byte":
		return &ir.BasicType{Kind: ir.KindChar, Bits: 8, Unsigned: true}
	case "rune":
		return &ir.BasicType{Kind: ir.KindChar, Bits: 32}
	case "float32":
		return ir.Float32()
	case "float64":
		return ir.Float64()
	case "bool":
		return ir.Bool()
	case "string":
		return ir.String_()
	}
	return nil
}

func (t *translator) translateType(e goast.Expr) ir.Type {
	switch n := e.(type) {
	case *goast.Ident:
		if bt := goBasicType(n.Name); bt != nil {
			return bt
		}
		// Otherwise treat as a named user type; underlying is unknown until
		// the semantic pass, so we leave it as a NamedType placeholder.
		return &ir.NamedType{Name: n.Name}
	case *goast.ArrayType:
		size := 0
		if n.Len != nil {
			if lit, ok := n.Len.(*goast.BasicLit); ok && lit.Kind == token.INT {
				if v, ok := lit.Decoded.(int64); ok {
					size = int(v)
				} else if parsed, err := strconv.ParseInt(lit.Value, 0, 64); err == nil {
					size = int(parsed)
				}
			} else {
				t.errf(n.Pos(), "array length must be an integer literal in this subset")
			}
		}
		return &ir.ArrayType{Elem: t.translateType(n.Elem), Size: size}
	case *goast.StructType:
		st := &ir.StructType{}
		for _, f := range n.Fields {
			ft := t.translateType(f.Type)
			for _, name := range f.Names {
				st.Fields = append(st.Fields, &ir.Field{Name: name, Type: ft})
			}
		}
		return st
	}
	t.errf(e.Pos(), "unsupported type expression")
	return nil
}

// === statements ============================================================

func (t *translator) translateBlock(b *goast.BlockStmt) *ir.Block {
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

func (t *translator) translateStmt(s goast.Stmt) ir.Stmt {
	switch n := s.(type) {
	case *goast.BlockStmt:
		return t.translateBlock(n)
	case *goast.DeclStmt:
		decls := t.translateGenDecl(n.Decl.(*goast.GenDecl), false)
		// Wrap each into a DeclStmt; if there's just one we still wrap it
		// for uniformity, callers flatten when generating code.
		if len(decls) == 1 {
			return &ir.DeclStmt{Position: n.Pos(), Decl: decls[0]}
		}
		blk := &ir.Block{Position: n.Pos()}
		for _, d := range decls {
			blk.Stmts = append(blk.Stmts, &ir.DeclStmt{Position: d.Pos(), Decl: d})
		}
		return blk
	case *goast.IfStmt:
		return t.translateIf(n)
	case *goast.ForStmt:
		return t.translateFor(n)
	case *goast.ReturnStmt:
		r := &ir.ReturnStmt{Position: n.Position}
		if len(n.Results) == 1 {
			r.Value = t.translateExpr(n.Results[0])
		} else if len(n.Results) > 1 {
			t.errf(n.Position, "multiple return values are not supported")
		}
		return r
	case *goast.BranchStmt:
		switch n.Tok {
		case token.BREAK:
			return &ir.BreakStmt{Position: n.Position}
		case token.CONTINUE:
			return &ir.ContinueStmt{Position: n.Position}
		}
		t.errf(n.Position, "unsupported branch %s", n.Tok)
		return nil
	case *goast.AssignStmt:
		return t.translateAssign(n)
	case *goast.IncDecStmt:
		return &ir.IncDecStmt{Position: n.Position, Target: t.translateExpr(n.X), Inc: n.Tok == token.INC}
	case *goast.ExprStmt:
		// Recognise fmt.* calls and lift them to PrintStmt / ScanStmt.
		if call, ok := n.X.(*goast.CallExpr); ok {
			if io := t.recogniseFmtCall(call); io != nil {
				return io
			}
		}
		return &ir.ExprStmt{Position: n.Pos(), X: t.translateExpr(n.X)}
	}
	t.errf(s.Pos(), "unsupported statement %T", s)
	return nil
}

func (t *translator) translateIf(n *goast.IfStmt) *ir.IfStmt {
	out := &ir.IfStmt{
		Position: n.Position,
		Cond:     t.translateExpr(n.Cond),
		Then:     t.translateBlock(n.Body),
	}
	if n.Init != nil {
		out.Init = t.translateStmt(n.Init)
	}
	switch e := n.Else.(type) {
	case nil:
		// no else
	case *goast.BlockStmt:
		out.Else = t.translateBlock(e)
	case *goast.IfStmt:
		nested := t.translateIf(e)
		out.Else = &ir.Block{Position: e.Position, Stmts: []ir.Stmt{nested}}
	default:
		t.errf(n.Position, "unsupported else branch %T", n.Else)
	}
	return out
}

// translateFor maps Go's `for` to either ForStmt or WhileStmt, picking the
// shape that round-trips most cleanly to the other side. `for cond {}` becomes
// a WhileStmt because that's what C wants; the three-form variant becomes
// ForStmt; the bare `for {}` becomes ForStmt with all-nil parts.
func (t *translator) translateFor(n *goast.ForStmt) ir.Stmt {
	body := t.translateBlock(n.Body)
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
		f.Post = t.translateStmt(n.Post)
	}
	return f
}

func (t *translator) translateAssign(n *goast.AssignStmt) ir.Stmt {
	// Short var decl: `x := e`. Each LHS must be an identifier (subset rule).
	if n.Tok == token.DEFINE {
		if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
			id, ok := n.Lhs[0].(*goast.Ident)
			if !ok {
				t.errf(n.Position, "left side of := must be an identifier")
				return nil
			}
			return &ir.DeclStmt{Position: n.Position, Decl: &ir.VarDecl{
				Position: n.Position,
				Name:     id.Name,
				Init:     t.translateExpr(n.Rhs[0]),
			}}
		}
		// Multi-assign := unrolls to a Block of single-decl statements.
		if len(n.Lhs) != len(n.Rhs) {
			t.errf(n.Position, "mismatched := count")
			return nil
		}
		blk := &ir.Block{Position: n.Position}
		for i, lhs := range n.Lhs {
			id, ok := lhs.(*goast.Ident)
			if !ok {
				t.errf(n.Position, "left side of := must be an identifier")
				continue
			}
			blk.Stmts = append(blk.Stmts, &ir.DeclStmt{Position: lhs.Pos(), Decl: &ir.VarDecl{
				Position: lhs.Pos(),
				Name:     id.Name,
				Init:     t.translateExpr(n.Rhs[i]),
			}})
		}
		return blk
	}

	// Regular assignment.
	op := goAssignOp(n.Tok)
	if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
		return &ir.AssignStmt{
			Position: n.Position,
			Target:   t.translateExpr(n.Lhs[0]),
			Value:    t.translateExpr(n.Rhs[0]),
			Op:       op,
		}
	}
	if len(n.Lhs) != len(n.Rhs) {
		t.errf(n.Position, "mismatched assignment count (%d = %d)", len(n.Lhs), len(n.Rhs))
		return nil
	}
	if op != ir.AssignSimple {
		t.errf(n.Position, "compound assignment requires single LHS/RHS")
		return nil
	}
	// Parallel-assignment idiom (a, b = b, a). Subset target languages don't
	// support it natively, so we just lower it to a sequence and let the
	// back-end / human sort it out — good enough for stage 1.
	blk := &ir.Block{Position: n.Position}
	for i, lhs := range n.Lhs {
		blk.Stmts = append(blk.Stmts, &ir.AssignStmt{
			Position: lhs.Pos(),
			Target:   t.translateExpr(lhs),
			Value:    t.translateExpr(n.Rhs[i]),
			Op:       ir.AssignSimple,
		})
	}
	return blk
}

func goAssignOp(tt token.TokenType) ir.AssignOp {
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

// === expressions ===========================================================

func (t *translator) translateExpr(e goast.Expr) ir.Expr {
	switch n := e.(type) {
	case *goast.Ident:
		// Bool literals appear as identifiers in Go's grammar.
		switch n.Name {
		case "true":
			return &ir.Literal{Position: n.Position, Kind: ir.LitBool, Value: true, Type: ir.Bool()}
		case "false":
			return &ir.Literal{Position: n.Position, Kind: ir.LitBool, Value: false, Type: ir.Bool()}
		case "nil":
			return &ir.Literal{Position: n.Position, Kind: ir.LitNil, Type: nil}
		}
		return &ir.Ident{Position: n.Position, Name: n.Name}
	case *goast.BasicLit:
		return t.translateLit(n)
	case *goast.ParenExpr:
		return t.translateExpr(n.X)
	case *goast.UnaryExpr:
		return &ir.UnaryExpr{
			Position: n.Position,
			Op:       goUnaryOp(n.Op),
			Operand:  t.translateExpr(n.X),
		}
	case *goast.BinaryExpr:
		op, ok := goBinaryOp(n.Op)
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
	case *goast.CallExpr:
		// A call whose callee is a type identifier is actually a conversion,
		// e.g. `float64(x)`. We special-case that to a CastExpr so the C
		// back-end can emit `(double)x`.
		if conv := t.callAsConversion(n); conv != nil {
			return conv
		}
		args := make([]ir.Expr, 0, len(n.Args))
		for _, a := range n.Args {
			args = append(args, t.translateExpr(a))
		}
		return &ir.CallExpr{Position: n.Position, Func: t.translateExpr(n.Fun), Args: args}
	case *goast.IndexExpr:
		return &ir.IndexExpr{
			Position: n.Position,
			Array:    t.translateExpr(n.X),
			Index:    t.translateExpr(n.Index),
		}
	case *goast.SelectorExpr:
		return &ir.MemberExpr{
			Position: n.Position,
			Object:   t.translateExpr(n.X),
			Field:    n.Sel,
		}
	case *goast.CompositeLit:
		return t.translateCompositeLit(n)
	}
	t.errf(e.Pos(), "unsupported expression %T", e)
	return nil
}

func (t *translator) translateCompositeLit(n *goast.CompositeLit) ir.Expr {
	var typ ir.Type
	if n.Type != nil {
		typ = t.translateType(n.Type)
	}
	cl := &ir.CompositeLit{Position: n.Position, Type: typ}
	keyed := false
	for _, el := range n.Elts {
		if _, ok := el.(*goast.KeyValueExpr); ok {
			keyed = true
			break
		}
	}
	if keyed {
		cl.Keys = make([]string, 0, len(n.Elts))
	}
	for _, el := range n.Elts {
		if kv, ok := el.(*goast.KeyValueExpr); ok {
			key := ""
			if id, ok := kv.Key.(*goast.Ident); ok {
				key = id.Name
			} else {
				t.errf(kv.Position, "composite literal key must be a field name in this subset")
			}
			cl.Keys = append(cl.Keys, key)
			cl.Elts = append(cl.Elts, t.translateExpr(kv.Value))
		} else {
			if keyed {
				cl.Keys = append(cl.Keys, "")
			}
			cl.Elts = append(cl.Elts, t.translateExpr(el))
		}
	}
	return cl
}

func (t *translator) translateLit(lit *goast.BasicLit) ir.Expr {
	switch lit.Kind {
	case token.INT:
		v, _ := lit.Decoded.(int64)
		return &ir.Literal{Position: lit.Position, Kind: ir.LitInt, Value: v, Type: ir.Int()}
	case token.FLOAT:
		v, _ := lit.Decoded.(float64)
		return &ir.Literal{Position: lit.Position, Kind: ir.LitFloat, Value: v, Type: ir.Float64()}
	case token.STRING, token.RAW_STRING:
		v, _ := lit.Decoded.(string)
		return &ir.Literal{Position: lit.Position, Kind: ir.LitString, Value: v, Type: ir.String_()}
	case token.CHAR:
		v, _ := lit.Decoded.(rune)
		return &ir.Literal{Position: lit.Position, Kind: ir.LitChar, Value: v, Type: ir.Char()}
	}
	t.errf(lit.Position, "unknown literal kind %s", lit.Kind)
	return nil
}

func goUnaryOp(t token.TokenType) ir.UnOp {
	switch t {
	case token.MINUS:
		return ir.UnMinus
	case token.PLUS:
		return ir.UnPlus
	case token.NOT:
		return ir.UnNot
	case token.CARET:
		return ir.UnBitNot
	}
	return ir.UnPlus
}

func goBinaryOp(t token.TokenType) (ir.BinOp, bool) {
	switch t {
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

// callAsConversion returns a CastExpr if the call is actually a type
// conversion (single-arg call where the callee is a known basic-type name).
func (t *translator) callAsConversion(call *goast.CallExpr) ir.Expr {
	if len(call.Args) != 1 {
		return nil
	}
	id, ok := call.Fun.(*goast.Ident)
	if !ok {
		return nil
	}
	bt := goBasicType(id.Name)
	if bt == nil {
		return nil
	}
	return &ir.CastExpr{
		Position: call.Position,
		Expr:     t.translateExpr(call.Args[0]),
		Type:     bt,
	}
}

// === fmt.* recognition ====================================================

// recogniseFmtCall returns a PrintStmt / ScanStmt if the call matches one of
// the supported fmt functions; otherwise nil.
func (t *translator) recogniseFmtCall(call *goast.CallExpr) ir.Stmt {
	sel, ok := call.Fun.(*goast.SelectorExpr)
	if !ok {
		return nil
	}
	pkg, ok := sel.X.(*goast.Ident)
	if !ok || pkg.Name != "fmt" {
		return nil
	}

	switch sel.Sel {
	case "Println", "Print":
		args := make([]ir.Expr, 0, len(call.Args))
		for _, a := range call.Args {
			args = append(args, t.translateExpr(a))
		}
		return &ir.PrintStmt{Position: call.Position, Args: args, Newline: sel.Sel == "Println"}
	case "Printf":
		if len(call.Args) == 0 {
			t.errf(call.Position, "fmt.Printf needs at least a format string")
			return nil
		}
		format, ok := constString(call.Args[0])
		if !ok {
			t.errf(call.Position, "fmt.Printf format must be a string literal in subset")
			return nil
		}
		args := make([]ir.Expr, 0, len(call.Args)-1)
		for _, a := range call.Args[1:] {
			args = append(args, t.translateExpr(a))
		}
		return &ir.PrintStmt{Position: call.Position, Format: format, Args: args, Newline: false}
	case "Scan":
		targets := t.scanTargets(call.Args)
		return &ir.ScanStmt{Position: call.Position, Targets: targets}
	case "Scanf":
		if len(call.Args) == 0 {
			t.errf(call.Position, "fmt.Scanf needs at least a format string")
			return nil
		}
		format, ok := constString(call.Args[0])
		if !ok {
			t.errf(call.Position, "fmt.Scanf format must be a string literal in subset")
			return nil
		}
		return &ir.ScanStmt{Position: call.Position, Format: format, Targets: t.scanTargets(call.Args[1:])}
	}
	return nil
}

func (t *translator) scanTargets(args []goast.Expr) []ir.Expr {
	out := make([]ir.Expr, 0, len(args))
	for _, a := range args {
		// fmt.Scan takes pointers (`&x`); strip the `&` here so the IR sees
		// the destination directly. The C back-end re-adds it later.
		if u, ok := a.(*goast.UnaryExpr); ok && u.Op == token.AMP {
			out = append(out, t.translateExpr(u.X))
			continue
		}
		out = append(out, t.translateExpr(a))
	}
	return out
}

// constString extracts a Go string literal value, if e is one.
func constString(e goast.Expr) (string, bool) {
	lit, ok := e.(*goast.BasicLit)
	if !ok {
		return "", false
	}
	if lit.Kind != token.STRING && lit.Kind != token.RAW_STRING {
		return "", false
	}
	if s, ok := lit.Decoded.(string); ok {
		return s, true
	}
	return lit.Value, true
}
