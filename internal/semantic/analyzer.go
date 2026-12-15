// Package semantic walks the IR Program produced by gotoir / ctoir and fills
// in the bits the front-ends couldn't determine on their own: symbol
// resolution (Ident.Sym), expression types (BinaryExpr.Type, …), and
// implicit conversions between numeric kinds.
//
// The analyzer mutates the IR in place. Each Ident, Expr, and call argument
// gets its Type / Sym field populated. Errors are accumulated into an
// errors.List so callers see the whole picture in one pass.
//
// What it *doesn't* do (deliberately, for the subset):
//   - constant folding
//   - escape / lifetime analysis
//   - generic / template inference
//   - exhaustiveness for switch (we don't have switch in the subset)
package semantic

import (
	"cgotranslator/internal/debug"
	"cgotranslator/internal/errors"
	"cgotranslator/internal/ir"
	"cgotranslator/internal/token"
)

// Analyze runs the semantic pass on prog, mutating it in place. The returned
// error (if any) is an *errors.List with every issue we found.
func Analyze(prog *ir.Program) error {
	a := newAnalyzer()
	a.collectGlobals(prog)
	for _, d := range prog.Decls {
		a.checkDecl(d, true /*global*/)
	}
	debug.Translate().Debug("semantic done", "errors", len(a.errs.Errs))
	return a.errs.Err()
}

type analyzer struct {
	errs errors.List

	// scope is the current name-resolution scope (innermost first).
	scope *ir.Scope

	// types maps user type names (struct tags, typedefs) to their IR types.
	// Separate from `scope` because type-names and value-names share namespaces
	// in C but not in Go; keeping them separate makes resolution unambiguous.
	types map[string]ir.Type

	// currentFunc is the function whose body we're checking — used by Return
	// to validate the value type.
	currentFunc *ir.FuncDecl

	// loopDepth tracks how deep we are inside For/While/DoWhile, so we can
	// reject break / continue outside any loop.
	loopDepth int
}

func newAnalyzer() *analyzer {
	a := &analyzer{
		scope: ir.NewScope(nil),
		types: map[string]ir.Type{},
	}
	return a
}

// pushScope opens a fresh nested scope (for blocks, function bodies, for-init).
func (a *analyzer) pushScope() { a.scope = ir.NewScope(a.scope) }

// popScope drops back to the parent.
func (a *analyzer) popScope() {
	if a.scope.Parent() != nil {
		a.scope = a.scope.Parent()
	}
}

func (a *analyzer) errf(pos token.Position, format string, args ...any) {
	a.errs.Add(errors.New(errors.PhaseSem, pos, format, args...))
}

// === global collection =====================================================

// collectGlobals registers every top-level name before checking any body, so
// that forward references between functions and types resolve regardless of
// order. Mirrors how go/types and most C compilers do it.
func (a *analyzer) collectGlobals(prog *ir.Program) {
	for _, d := range prog.Decls {
		switch n := d.(type) {
		case *ir.FuncDecl:
			a.defineFunc(n)
		case *ir.VarDecl:
			a.defineVar(n, true)
		case *ir.StructDecl:
			a.defineStruct(n)
		case *ir.TypeDecl:
			a.defineTypeAlias(n)
		}
	}
}

func (a *analyzer) defineFunc(fn *ir.FuncDecl) {
	sym := &ir.Symbol{
		Name: fn.Name,
		Kind: ir.SymFunc,
		Type: funcTypeOf(fn),
		Decl: fn,
	}
	if !a.scope.Define(sym) {
		a.errf(fn.Pos(), "redeclaration of %q", fn.Name)
	}
}

func (a *analyzer) defineVar(v *ir.VarDecl, isGlobal bool) {
	v.IsGlobal = v.IsGlobal || isGlobal
	t := a.resolveType(v.Type)
	if t == nil && v.Init != nil {
		t = a.resolveType(inferLiteralType(v.Init))
		v.Type = t
	}
	kind := ir.SymVar
	if v.IsConst {
		kind = ir.SymConst
	}
	sym := &ir.Symbol{Name: v.Name, Kind: kind, Type: t, Decl: v}
	if !a.scope.Define(sym) {
		a.errf(v.Pos(), "redeclaration of %q", v.Name)
	}
}

func (a *analyzer) defineStruct(s *ir.StructDecl) {
	st := &ir.StructType{Name: s.Name, Fields: s.Fields}
	a.types[s.Name] = st
	sym := &ir.Symbol{Name: s.Name, Kind: ir.SymType, Type: st, Decl: s}
	a.scope.Define(sym) // duplicate is fine; we already errored if any
}

func (a *analyzer) defineTypeAlias(td *ir.TypeDecl) {
	under := a.resolveType(td.Underlying)
	named := &ir.NamedType{Name: td.Name, Underlying: under}
	a.types[td.Name] = named
	sym := &ir.Symbol{Name: td.Name, Kind: ir.SymType, Type: named, Decl: td}
	a.scope.Define(sym)
}

func funcTypeOf(fn *ir.FuncDecl) *ir.FuncType {
	params := make([]ir.Type, 0, len(fn.Params))
	for _, p := range fn.Params {
		params = append(params, p.Type)
	}
	return &ir.FuncType{Params: params, Result: fn.ReturnType}
}

// === decl-level pass =======================================================

func (a *analyzer) checkDecl(d ir.Decl, isGlobal bool) {
	switch n := d.(type) {
	case *ir.FuncDecl:
		a.checkFuncDecl(n)
	case *ir.VarDecl:
		// For locals we define the symbol here (globals were pre-collected).
		if !isGlobal {
			a.defineVar(n, false)
		}
		if n.Init != nil {
			a.checkExpr(n.Init)
			if t := n.Init.ExprType(); t != nil && n.Type != nil {
				if !assignable(n.Type, t) {
					a.errf(n.Pos(), "cannot initialise %q (%s) with value of type %s", n.Name, typeString(n.Type), typeString(t))
				}
			} else if n.Type == nil && t != nil {
				n.Type = t
				if sym := a.scope.LookupLocal(n.Name); sym != nil {
					sym.Type = t
				}
			}
		}
	case *ir.StructDecl:
		// Field types resolved at registration; nothing more to check today.
	case *ir.TypeDecl:
		// Likewise.
	}
}

func (a *analyzer) checkFuncDecl(fn *ir.FuncDecl) {
	if fn.Body == nil {
		return
	}
	prev := a.currentFunc
	a.currentFunc = fn
	a.pushScope()
	for _, p := range fn.Params {
		t := a.resolveType(p.Type)
		p.Type = t
		sym := &ir.Symbol{Name: p.Name, Kind: ir.SymParam, Type: t}
		if p.Name != "" && !a.scope.Define(sym) {
			a.errf(p.Pos(), "duplicate parameter %q in %s", p.Name, fn.Name)
		}
	}
	a.checkBlock(fn.Body)
	a.popScope()
	a.currentFunc = prev
}
