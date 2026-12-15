package semantic

import (
	"cgotranslator/internal/ir"
)

// checkBlock walks a block in a fresh scope so locals don't leak out.
func (a *analyzer) checkBlock(b *ir.Block) {
	if b == nil {
		return
	}
	a.pushScope()
	for _, s := range b.Stmts {
		a.checkStmt(s)
	}
	a.popScope()
}

func (a *analyzer) checkStmt(s ir.Stmt) {
	switch n := s.(type) {
	case *ir.Block:
		a.checkBlock(n)
	case *ir.DeclStmt:
		a.checkDecl(n.Decl, false)
	case *ir.IfStmt:
		a.pushScope() // contains optional init in scope
		if n.Init != nil {
			a.checkStmt(n.Init)
		}
		a.checkExpr(n.Cond)
		a.requireCondType(n.Cond, "if")
		a.checkBlock(n.Then)
		if n.Else != nil {
			a.checkBlock(n.Else)
		}
		a.popScope()
	case *ir.ForStmt:
		a.pushScope()
		if n.Init != nil {
			a.checkStmt(n.Init)
		}
		if n.Cond != nil {
			a.checkExpr(n.Cond)
			a.requireCondType(n.Cond, "for")
		}
		if n.Post != nil {
			a.checkStmt(n.Post)
		}
		a.loopDepth++
		a.checkBlock(n.Body)
		a.loopDepth--
		a.popScope()
	case *ir.WhileStmt:
		a.checkExpr(n.Cond)
		a.requireCondType(n.Cond, "while")
		a.loopDepth++
		a.checkBlock(n.Body)
		a.loopDepth--
	case *ir.DoWhileStmt:
		a.loopDepth++
		a.checkBlock(n.Body)
		a.loopDepth--
		a.checkExpr(n.Cond)
		a.requireCondType(n.Cond, "do-while")
	case *ir.ReturnStmt:
		a.checkReturn(n)
	case *ir.BreakStmt:
		if a.loopDepth == 0 {
			a.errf(n.Pos(), "break outside of a loop")
		}
	case *ir.ContinueStmt:
		if a.loopDepth == 0 {
			a.errf(n.Pos(), "continue outside of a loop")
		}
	case *ir.AssignStmt:
		a.checkExpr(n.Target)
		a.checkExpr(n.Value)
		a.checkAssignable(n)
	case *ir.IncDecStmt:
		a.checkExpr(n.Target)
		if t := n.Target.ExprType(); t != nil && !isNumeric(t) {
			a.errf(n.Pos(), "cannot ++/-- a value of type %s", typeString(t))
		}
	case *ir.ExprStmt:
		a.checkExpr(n.X)
	case *ir.PrintStmt:
		for _, arg := range n.Args {
			a.checkExpr(arg)
		}
	case *ir.ScanStmt:
		for _, tgt := range n.Targets {
			a.checkExpr(tgt)
			if t := tgt.ExprType(); t != nil && !isNumeric(t) && !isString(t) {
				a.errf(tgt.Pos(), "scan target of type %s is not readable", typeString(t))
			}
		}
	}
}

// requireCondType reports if the expression in a control-flow header can't be
// used as a condition (boolean, or — for the C-leaning side of the subset —
// at least numeric so non-zero truthiness works).
func (a *analyzer) requireCondType(e ir.Expr, ctx string) {
	if e == nil {
		return
	}
	t := e.ExprType()
	if t == nil {
		return
	}
	if isBool(t) || isNumeric(t) {
		return
	}
	a.errf(e.Pos(), "%s condition must be boolean or numeric, got %s", ctx, typeString(t))
}

func (a *analyzer) checkReturn(r *ir.ReturnStmt) {
	if r.Value != nil {
		a.checkExpr(r.Value)
	}
	fn := a.currentFunc
	if fn == nil {
		return
	}
	hasValue := r.Value != nil
	wantsValue := fn.ReturnType != nil
	switch {
	case hasValue && !wantsValue:
		a.errf(r.Pos(), "function %q returns no value", fn.Name)
	case !hasValue && wantsValue:
		a.errf(r.Pos(), "function %q must return a value of type %s", fn.Name, typeString(fn.ReturnType))
	case hasValue && wantsValue:
		if vt := r.Value.ExprType(); vt != nil {
			if !assignable(fn.ReturnType, vt) {
				a.errf(r.Pos(), "cannot return %s from function %q with return type %s",
					typeString(vt), fn.Name, typeString(fn.ReturnType))
			}
		}
	}
}

func (a *analyzer) checkAssignable(n *ir.AssignStmt) {
	if !isAssignTarget(n.Target) {
		a.errf(n.Pos(), "left side of assignment is not assignable")
		return
	}
	dst := n.Target.ExprType()
	src := n.Value.ExprType()
	if dst == nil || src == nil {
		return
	}
	switch n.Op {
	case ir.AssignSimple:
		if !assignable(dst, src) {
			a.errf(n.Pos(), "cannot assign %s to %s", typeString(src), typeString(dst))
		}
	default:
		// Compound assignment: both sides numeric (or bitwise → integer).
		if !isNumeric(dst) || !isNumeric(src) {
			a.errf(n.Pos(), "compound assignment %s requires numeric operands", n.Op)
		}
	}
}

// isAssignTarget reports whether e is an lvalue we accept. For the subset
// that's identifiers, member accesses, and array indexing.
func isAssignTarget(e ir.Expr) bool {
	switch e.(type) {
	case *ir.Ident, *ir.MemberExpr, *ir.IndexExpr:
		return true
	}
	return false
}
