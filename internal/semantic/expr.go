package semantic

import (
	"cgotranslator/internal/ir"
)

// checkExpr walks an expression, filling in its Type field. Identifiers are
// looked up in the current scope and bound to their Symbol; if a lookup fails
// the analyzer records an error but leaves the Ident with Type==nil so later
// stages don't panic.
func (a *analyzer) checkExpr(e ir.Expr) {
	if e == nil {
		return
	}
	switch n := e.(type) {
	case *ir.Ident:
		a.checkIdent(n)
	case *ir.Literal:
		if n.Type == nil {
			n.Type = inferLiteralType(n)
		}
	case *ir.BinaryExpr:
		a.checkBinary(n)
	case *ir.UnaryExpr:
		a.checkUnary(n)
	case *ir.CallExpr:
		a.checkCall(n)
	case *ir.IndexExpr:
		a.checkIndex(n)
	case *ir.MemberExpr:
		a.checkMember(n)
	case *ir.CastExpr:
		a.checkExpr(n.Expr)
		n.Type = a.resolveType(n.Type)
	case *ir.CompositeLit:
		// Resolve the type and walk elements; a deeper check (matching keys
		// to struct fields, length vs array size) is in scope for later.
		n.Type = a.resolveType(n.Type)
		for _, el := range n.Elts {
			a.checkExpr(el)
		}
	}
}

func (a *analyzer) checkIdent(id *ir.Ident) {
	sym := a.scope.Lookup(id.Name)
	if sym == nil {
		// Built-in functions our front-ends sometimes leave as plain Idents
		// (e.g. an unrecognised call). Don't flood with errors — just leave
		// the type unset.
		if isBuiltinName(id.Name) {
			return
		}
		a.errf(id.Pos(), "undeclared identifier %q", id.Name)
		return
	}
	id.Sym = sym
	id.Type = sym.Type
}

func isBuiltinName(name string) bool {
	switch name {
	// Go's blank identifier — always a valid target / placeholder.
	case "_":
		return true
	// Names we know our translators leave bare when nothing better fits.
	case "len", "cap", "make", "new", "append":
		return true
	}
	return false
}

func (a *analyzer) checkBinary(n *ir.BinaryExpr) {
	a.checkExpr(n.Left)
	a.checkExpr(n.Right)
	lt := n.Left.ExprType()
	rt := n.Right.ExprType()
	pos := n.Pos()
	switch n.Op {
	case ir.BinEq, ir.BinNeq:
		if lt != nil && rt != nil && !comparable_(lt, rt) {
			a.errf(pos, "cannot compare %s and %s", typeString(lt), typeString(rt))
		}
		n.Type = ir.Bool()
	case ir.BinLt, ir.BinLeq, ir.BinGt, ir.BinGeq:
		if (lt != nil && !isNumeric(lt)) || (rt != nil && !isNumeric(rt)) {
			a.errf(pos, "ordered comparison requires numeric operands, got %s and %s",
				typeString(lt), typeString(rt))
		}
		n.Type = ir.Bool()
	case ir.BinAnd, ir.BinOr:
		if lt != nil && !isBool(lt) && !isNumeric(lt) {
			a.errf(pos, "&&/|| requires boolean operand, got %s", typeString(lt))
		}
		if rt != nil && !isBool(rt) && !isNumeric(rt) {
			a.errf(pos, "&&/|| requires boolean operand, got %s", typeString(rt))
		}
		n.Type = ir.Bool()
	case ir.BinBitAnd, ir.BinBitOr, ir.BinBitXor, ir.BinShl, ir.BinShr, ir.BinMod:
		if lt != nil && !isInteger(lt) {
			a.errf(pos, "%s requires integer left operand, got %s", n.Op, typeString(lt))
		}
		if rt != nil && !isInteger(rt) {
			a.errf(pos, "%s requires integer right operand, got %s", n.Op, typeString(rt))
		}
		if lt != nil && rt != nil {
			n.Type = arithResult(lt, rt)
		}
	default:
		// Arithmetic +, -, *, /
		if lt != nil && !isNumeric(lt) {
			a.errf(pos, "%s requires numeric left operand, got %s", n.Op, typeString(lt))
		}
		if rt != nil && !isNumeric(rt) {
			a.errf(pos, "%s requires numeric right operand, got %s", n.Op, typeString(rt))
		}
		if lt != nil && rt != nil {
			n.Type = arithResult(lt, rt)
		}
	}
}

// comparable_ reports whether two operands can take part in == / !=.
// Underscore avoids clashing with Go 1.18+'s builtin `comparable`.
func comparable_(a, b ir.Type) bool {
	if sameType(a, b) {
		return true
	}
	if isNumeric(a) && isNumeric(b) {
		return true
	}
	return false
}

func (a *analyzer) checkUnary(n *ir.UnaryExpr) {
	a.checkExpr(n.Operand)
	t := n.Operand.ExprType()
	pos := n.Pos()
	switch n.Op {
	case ir.UnNot:
		if t != nil && !isBool(t) && !isNumeric(t) {
			a.errf(pos, "! requires a boolean operand, got %s", typeString(t))
		}
		n.Type = ir.Bool()
	case ir.UnBitNot:
		if t != nil && !isInteger(t) {
			a.errf(pos, "~ requires an integer operand, got %s", typeString(t))
		}
		n.Type = t
	default:
		if t != nil && !isNumeric(t) {
			a.errf(pos, "%s requires a numeric operand, got %s", n.Op, typeString(t))
		}
		n.Type = t
	}
}

func (a *analyzer) checkCall(n *ir.CallExpr) {
	// Type-conversion form `T(x)` arrives as an ordinary call in IR; recognise
	// it by checking whether the callee resolves to a *type* symbol.
	if id, ok := n.Func.(*ir.Ident); ok {
		if sym := a.scope.Lookup(id.Name); sym != nil && sym.Kind == ir.SymType {
			a.checkCallAsConversion(n, id, sym)
			return
		}
		// fall through into normal-call handling, after binding the ident.
	}
	a.checkExpr(n.Func)
	for _, arg := range n.Args {
		a.checkExpr(arg)
	}
	ft, ok := unwrap(n.Func.ExprType()).(*ir.FuncType)
	if !ok {
		// Couldn't determine the callee's type — either a builtin we left
		// alone, or an error already reported. Just leave the result Type
		// blank; downstream phases tolerate it.
		return
	}
	if len(n.Args) != len(ft.Params) {
		a.errf(n.Pos(), "call expects %d arguments, got %d", len(ft.Params), len(n.Args))
	}
	for i := 0; i < len(n.Args) && i < len(ft.Params); i++ {
		at := n.Args[i].ExprType()
		if at != nil && !assignable(ft.Params[i], at) {
			a.errf(n.Args[i].Pos(), "argument %d has type %s, want %s", i+1, typeString(at), typeString(ft.Params[i]))
		}
	}
	n.Type = ft.Result
}

func (a *analyzer) checkCallAsConversion(n *ir.CallExpr, id *ir.Ident, sym *ir.Symbol) {
	if len(n.Args) != 1 {
		a.errf(n.Pos(), "type conversion %s takes exactly one argument", id.Name)
		return
	}
	a.checkExpr(n.Args[0])
	id.Sym = sym
	id.Type = sym.Type
	n.Type = sym.Type
	// We don't rewrite the IR into a CastExpr here — that would change the
	// shape downstream codegen depends on. The cgen / gogen printers already
	// emit `T(x)` for a CallExpr whose Func is a type name when needed.
}

func (a *analyzer) checkIndex(n *ir.IndexExpr) {
	a.checkExpr(n.Array)
	a.checkExpr(n.Index)
	if it := n.Index.ExprType(); it != nil && !isInteger(it) {
		a.errf(n.Index.Pos(), "array index must be an integer, got %s", typeString(it))
	}
	at := unwrap(n.Array.ExprType())
	switch ut := at.(type) {
	case *ir.ArrayType:
		n.Type = ut.Elem
	case nil:
		// type unknown; leave result unset
	default:
		a.errf(n.Pos(), "cannot index value of type %s", typeString(at))
	}
}

func (a *analyzer) checkMember(n *ir.MemberExpr) {
	a.checkExpr(n.Object)
	t := unwrap(n.Object.ExprType())
	st, ok := t.(*ir.StructType)
	if !ok {
		if t != nil {
			a.errf(n.Pos(), "cannot access field %q on non-struct type %s", n.Field, typeString(t))
		}
		return
	}
	for _, f := range st.Fields {
		if f.Name == n.Field {
			n.Type = f.Type
			return
		}
	}
	a.errf(n.Pos(), "struct %s has no field %q", typeString(t), n.Field)
}
