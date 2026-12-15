package semantic

import (
	"cgotranslator/internal/ir"
	"cgotranslator/internal/token"
)

// resolveType walks an IR type and replaces any NamedType whose Underlying
// hasn't been linked yet with the canonical entry from the analyzer's type
// table. We do this lazily so global decl order doesn't matter.
func (a *analyzer) resolveType(t ir.Type) ir.Type {
	if t == nil {
		return nil
	}
	switch v := t.(type) {
	case *ir.NamedType:
		if v.Underlying != nil {
			return v
		}
		if known, ok := a.types[v.Name]; ok {
			// Back-patch with the canonical underlying so consumers can see
			// through (via unwrap) without losing the name printers depend on.
			v.Underlying = known
			return v
		}
		// We don't have a position for Type-level errors; pass empty.
		a.errf(token.Position{}, "unknown type %q", v.Name)
		return v
	case *ir.ArrayType:
		v.Elem = a.resolveType(v.Elem)
		return v
	case *ir.StructType:
		for _, f := range v.Fields {
			f.Type = a.resolveType(f.Type)
		}
		return v
	case *ir.FuncType:
		for i, p := range v.Params {
			v.Params[i] = a.resolveType(p)
		}
		v.Result = a.resolveType(v.Result)
		return v
	}
	return t
}

// unwrap walks NamedType chains to their structural underlying. Returns nil
// if the chain dead-ends at an unresolved name.
func unwrap(t ir.Type) ir.Type {
	for {
		n, ok := t.(*ir.NamedType)
		if !ok {
			return t
		}
		if n.Underlying == nil {
			return n
		}
		t = n.Underlying
	}
}

// typeString is a stable spelling for error messages.
func typeString(t ir.Type) string {
	if t == nil {
		return "<unknown>"
	}
	return t.String()
}

// === compatibility ========================================================

// isNumeric reports whether t can participate in arithmetic.
func isNumeric(t ir.Type) bool {
	bt, ok := unwrap(t).(*ir.BasicType)
	if !ok {
		return false
	}
	switch bt.Kind {
	case ir.KindInt, ir.KindFloat, ir.KindChar:
		return true
	}
	return false
}

func isInteger(t ir.Type) bool {
	bt, ok := unwrap(t).(*ir.BasicType)
	if !ok {
		return false
	}
	return bt.Kind == ir.KindInt || bt.Kind == ir.KindChar
}

func isBool(t ir.Type) bool {
	bt, ok := unwrap(t).(*ir.BasicType)
	return ok && bt.Kind == ir.KindBool
}

func isString(t ir.Type) bool {
	bt, ok := unwrap(t).(*ir.BasicType)
	return ok && bt.Kind == ir.KindString
}

// sameType compares two IR types structurally. NamedType{"Point"} equals
// NamedType{"Point"} regardless of the cached Underlying, and NamedType{X}
// equals StructType{Name:X} so that resolved/unresolved pairs unify after the
// semantic pass.
func sameType(a, b ir.Type) bool {
	if a == nil || b == nil {
		return a == b
	}
	a, b = unwrap(a), unwrap(b)
	// Named ↔ struct equivalence when names match: this is what lets a
	// declared `Point` variable accept a `Point{...}` literal whose Type
	// resolved to the canonical *StructType.
	if na, ok := a.(*ir.NamedType); ok {
		if sb, ok := b.(*ir.StructType); ok && sb.Name == na.Name {
			return true
		}
	}
	if nb, ok := b.(*ir.NamedType); ok {
		if sa, ok := a.(*ir.StructType); ok && sa.Name == nb.Name {
			return true
		}
	}
	switch x := a.(type) {
	case *ir.BasicType:
		y, ok := b.(*ir.BasicType)
		if !ok {
			return false
		}
		return x.Kind == y.Kind && x.Bits == y.Bits && x.Unsigned == y.Unsigned
	case *ir.NamedType:
		y, ok := b.(*ir.NamedType)
		return ok && x.Name == y.Name
	case *ir.ArrayType:
		y, ok := b.(*ir.ArrayType)
		return ok && x.Size == y.Size && sameType(x.Elem, y.Elem)
	case *ir.StructType:
		y, ok := b.(*ir.StructType)
		if !ok {
			return false
		}
		if x.Name != "" && y.Name != "" {
			return x.Name == y.Name
		}
		if len(x.Fields) != len(y.Fields) {
			return false
		}
		for i := range x.Fields {
			if x.Fields[i].Name != y.Fields[i].Name {
				return false
			}
			if !sameType(x.Fields[i].Type, y.Fields[i].Type) {
				return false
			}
		}
		return true
	}
	return false
}

// assignable reports whether a value of type src can be assigned to a slot of
// type dst, possibly via an implicit conversion. For the subset:
//
//   - Exact match always works.
//   - Any numeric → numeric is allowed (lossy or not, we trust the source).
//   - Bool → bool only.
//   - String → string only.
//   - Composite types must match exactly.
func assignable(dst, src ir.Type) bool {
	if dst == nil || src == nil {
		// Treat unknown sides as compatible to avoid cascading errors when
		// the analyzer couldn't infer a type earlier.
		return true
	}
	if sameType(dst, src) {
		return true
	}
	if isNumeric(dst) && isNumeric(src) {
		return true
	}
	return false
}

// arithResult returns the type produced by mixing two numeric operands.
// Promotion rule: float wins over int wins over char; within ints the wider
// bit-width wins; if equal, signedness ties to dst (or unsigned if either is).
func arithResult(a, b ir.Type) ir.Type {
	ab, _ := unwrap(a).(*ir.BasicType)
	bb, _ := unwrap(b).(*ir.BasicType)
	if ab == nil {
		return b
	}
	if bb == nil {
		return a
	}
	// Float beats anything else.
	if ab.Kind == ir.KindFloat || bb.Kind == ir.KindFloat {
		bits := ab.Bits
		if bb.Bits > bits {
			bits = bb.Bits
		}
		if bits == 0 {
			bits = 64
		}
		return &ir.BasicType{Kind: ir.KindFloat, Bits: bits}
	}
	// Char promotes to int.
	if ab.Kind == ir.KindChar && bb.Kind == ir.KindInt {
		return bb
	}
	if bb.Kind == ir.KindChar && ab.Kind == ir.KindInt {
		return ab
	}
	if ab.Kind == ir.KindChar && bb.Kind == ir.KindChar {
		return ir.Int()
	}
	// Two ints: widen to the larger Bits; default 0 is "machine int" which we
	// treat as the widest for ranking.
	rankA := intRank(ab)
	rankB := intRank(bb)
	if rankA >= rankB {
		return ab
	}
	return bb
}

func intRank(b *ir.BasicType) int {
	switch b.Bits {
	case 0:
		return 64 // "int" / "uint" — assume widest in the subset
	default:
		return b.Bits
	}
}

// === literal-type inference ===============================================

// inferLiteralType is a cheap pre-pass used during global var collection,
// before we visit expressions properly. It only handles the literal cases —
// anything more interesting waits for checkExpr.
func inferLiteralType(e ir.Expr) ir.Type {
	if e == nil {
		return nil
	}
	if t := e.ExprType(); t != nil {
		return t
	}
	if lit, ok := e.(*ir.Literal); ok {
		switch lit.Kind {
		case ir.LitInt:
			return ir.Int()
		case ir.LitFloat:
			return ir.Float64()
		case ir.LitBool:
			return ir.Bool()
		case ir.LitString:
			return ir.String_()
		case ir.LitChar:
			return ir.Char()
		}
	}
	return nil
}
