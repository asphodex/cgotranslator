// Package cgen prints C source code from the common IR.
//
// The printer is intentionally direct: it walks the IR tree and writes C
// tokens to a buffer, without an intermediate C AST. A separate C AST will
// appear when (and only when) we add a C parser for the reverse direction.
package cgen

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"cgotranslator/internal/ir"
)

// Generate emits a complete C translation unit (with required #includes) for
// the given IR Program to w.
func Generate(w io.Writer, p *ir.Program) error {
	g := &gen{}
	g.collectIncludes(p)
	g.writeIncludes()
	g.writeBlankLine()

	// Emit struct / type decls before functions and globals so forward
	// references resolve. We split decls into three buckets but preserve the
	// relative order within each.
	var types, vars, funcs []ir.Decl
	for _, d := range p.Decls {
		switch d.(type) {
		case *ir.StructDecl, *ir.TypeDecl:
			types = append(types, d)
		case *ir.FuncDecl:
			funcs = append(funcs, d)
		default:
			vars = append(vars, d)
		}
	}
	for _, d := range types {
		g.decl(d)
		g.writeBlankLine()
	}
	for _, d := range vars {
		g.decl(d)
	}
	if len(vars) > 0 {
		g.writeBlankLine()
	}
	for i, d := range funcs {
		if i > 0 {
			g.writeBlankLine()
		}
		g.decl(d)
	}

	_, err := io.WriteString(w, g.buf.String())
	return err
}

type gen struct {
	buf      strings.Builder
	indent   int
	includes map[string]bool
}

func (g *gen) write(s string)            { g.buf.WriteString(s) }
func (g *gen) writef(f string, a ...any) { fmt.Fprintf(&g.buf, f, a...) }
func (g *gen) writeBlankLine()           { g.write("\n") }
func (g *gen) writeIndent() {
	for i := 0; i < g.indent; i++ {
		g.write("    ")
	}
}

// === includes ==============================================================

func (g *gen) collectIncludes(p *ir.Program) {
	g.includes = map[string]bool{}
	var walk func(n ir.Node)
	walk = func(n ir.Node) {
		switch v := n.(type) {
		case *ir.Program:
			for _, d := range v.Decls {
				walk(d)
			}
		case *ir.FuncDecl:
			if v.ReturnType != nil {
				g.noteType(v.ReturnType)
			}
			for _, p := range v.Params {
				g.noteType(p.Type)
			}
			if v.Body != nil {
				walk(v.Body)
			}
		case *ir.VarDecl:
			if v.Type != nil {
				g.noteType(v.Type)
			}
			if v.Init != nil {
				walk(v.Init)
			}
		case *ir.StructDecl:
			for _, f := range v.Fields {
				g.noteType(f.Type)
			}
		case *ir.TypeDecl:
			g.noteType(v.Underlying)
		case *ir.Block:
			for _, s := range v.Stmts {
				walk(s)
			}
		case *ir.IfStmt:
			if v.Init != nil {
				walk(v.Init)
			}
			walk(v.Cond)
			walk(v.Then)
			if v.Else != nil {
				walk(v.Else)
			}
		case *ir.ForStmt:
			if v.Init != nil {
				walk(v.Init)
			}
			if v.Cond != nil {
				walk(v.Cond)
			}
			if v.Post != nil {
				walk(v.Post)
			}
			walk(v.Body)
		case *ir.WhileStmt:
			walk(v.Cond)
			walk(v.Body)
		case *ir.DoWhileStmt:
			walk(v.Cond)
			walk(v.Body)
		case *ir.ReturnStmt:
			if v.Value != nil {
				walk(v.Value)
			}
		case *ir.AssignStmt:
			walk(v.Target)
			walk(v.Value)
		case *ir.IncDecStmt:
			walk(v.Target)
		case *ir.ExprStmt:
			walk(v.X)
		case *ir.DeclStmt:
			walk(v.Decl)
		case *ir.PrintStmt:
			g.includes["stdio.h"] = true
			for _, a := range v.Args {
				walk(a)
			}
		case *ir.ScanStmt:
			g.includes["stdio.h"] = true
			for _, a := range v.Targets {
				walk(a)
			}
		case *ir.BinaryExpr:
			walk(v.Left)
			walk(v.Right)
		case *ir.UnaryExpr:
			walk(v.Operand)
		case *ir.CallExpr:
			walk(v.Func)
			for _, a := range v.Args {
				walk(a)
			}
		case *ir.IndexExpr:
			walk(v.Array)
			walk(v.Index)
		case *ir.MemberExpr:
			walk(v.Object)
		case *ir.CastExpr:
			g.noteType(v.Type)
			walk(v.Expr)
		case *ir.CompositeLit:
			g.noteType(v.Type)
			for _, el := range v.Elts {
				walk(el)
			}
		case *ir.Literal:
			if v.Type != nil {
				g.noteType(v.Type)
			}
		}
	}
	walk(p)
}

func (g *gen) noteType(t ir.Type) {
	switch v := t.(type) {
	case *ir.BasicType:
		switch v.Kind {
		case ir.KindBool:
			g.includes["stdbool.h"] = true
		case ir.KindInt:
			if v.Bits != 0 {
				g.includes["stdint.h"] = true
			}
		}
	case *ir.ArrayType:
		g.noteType(v.Elem)
	}
}

func (g *gen) writeIncludes() {
	if len(g.includes) == 0 {
		return
	}
	keys := make([]string, 0, len(g.includes))
	for k := range g.includes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g.writef("#include <%s>\n", k)
	}
}

// === declarations ==========================================================

func (g *gen) decl(d ir.Decl) {
	switch n := d.(type) {
	case *ir.FuncDecl:
		g.funcDecl(n)
	case *ir.VarDecl:
		g.writeIndent()
		g.varDecl(n)
		g.write(";\n")
	case *ir.StructDecl:
		g.structDecl(n)
	case *ir.TypeDecl:
		g.writef("typedef %s;\n", declarator(n.Underlying, n.Name))
	}
}

func (g *gen) funcDecl(fn *ir.FuncDecl) {
	// `main` is special-cased: in Go it's `func main()` with no result, but
	// in C the standard signature is `int main(void)`. Emit the canonical
	// form and append `return 0;` if the body doesn't already end in a
	// return.
	isMain := fn.Name == "main" && fn.ReturnType == nil && len(fn.Params) == 0
	ret := "void"
	switch {
	case isMain:
		ret = "int"
	case fn.ReturnType != nil:
		ret = cType(fn.ReturnType)
	}
	g.writef("%s %s(", ret, fn.Name)
	if len(fn.Params) == 0 {
		g.write("void")
	} else {
		for i, p := range fn.Params {
			if i > 0 {
				g.write(", ")
			}
			name := p.Name
			if name == "" {
				name = fmt.Sprintf("_p%d", i)
			}
			g.write(declarator(p.Type, name))
		}
	}
	g.write(")")
	if fn.Body == nil {
		g.write(";\n")
		return
	}
	g.write(" ")
	body := fn.Body
	if isMain && !endsWithReturn(body) {
		// Copy-and-extend so we don't mutate the IR.
		body = &ir.Block{Stmts: append(append([]ir.Stmt(nil), body.Stmts...),
			&ir.ReturnStmt{Value: &ir.Literal{Kind: ir.LitInt, Value: int64(0), Type: ir.Int()}})}
	}
	g.block(body)
	g.write("\n")
}

func endsWithReturn(b *ir.Block) bool {
	if b == nil || len(b.Stmts) == 0 {
		return false
	}
	_, ok := b.Stmts[len(b.Stmts)-1].(*ir.ReturnStmt)
	return ok
}

func (g *gen) varDecl(v *ir.VarDecl) {
	typ := v.Type
	if typ == nil && v.Init != nil {
		typ = inferType(v.Init)
	}
	if typ == nil {
		// Fallback: assume int. The Go subset rarely hits this path.
		typ = ir.Int()
	}
	prefix := ""
	if v.IsConst {
		prefix = "const "
	}
	g.write(prefix + declarator(typ, v.Name))
	if v.Init != nil {
		g.write(" = ")
		g.initExpr(v.Init)
	}
}

// initExpr renders an expression used as a variable initializer. The only
// difference from expr() is that a top-level composite literal drops the
// `(T)` cast wrapper, since `T x = {…}` is the more idiomatic (and C89-safe)
// form than `T x = (T){…}`.
func (g *gen) initExpr(e ir.Expr) {
	cl, ok := e.(*ir.CompositeLit)
	if !ok {
		g.expr(e)
		return
	}
	g.write("{")
	for i, el := range cl.Elts {
		if i > 0 {
			g.write(", ")
		}
		if len(cl.Keys) > 0 && cl.Keys[i] != "" {
			g.writef(".%s = ", cl.Keys[i])
		}
		g.initExpr(el) // recurse — nested {} initializer is the same shape
	}
	g.write("}")
}

func (g *gen) structDecl(s *ir.StructDecl) {
	g.writef("typedef struct %s {\n", s.Name)
	g.indent++
	for _, f := range s.Fields {
		g.writeIndent()
		g.writef("%s;\n", declarator(f.Type, f.Name))
	}
	g.indent--
	g.writef("} %s;\n", s.Name)
}

// === statements ============================================================

func (g *gen) block(b *ir.Block) {
	if b == nil {
		g.write("{}")
		return
	}
	g.write("{\n")
	g.indent++
	for _, s := range b.Stmts {
		g.stmt(s)
	}
	g.indent--
	g.writeIndent()
	g.write("}")
}

// stmt writes a statement at its own line, ending with a newline.
func (g *gen) stmt(s ir.Stmt) {
	switch n := s.(type) {
	case *ir.Block:
		g.writeIndent()
		g.block(n)
		g.write("\n")
	case *ir.IfStmt:
		g.writeIndent()
		g.ifStmt(n)
		g.write("\n")
	case *ir.ForStmt:
		g.writeIndent()
		g.forStmt(n)
		g.write("\n")
	case *ir.WhileStmt:
		g.writeIndent()
		g.write("while (")
		g.expr(n.Cond)
		g.write(") ")
		g.block(n.Body)
		g.write("\n")
	case *ir.DoWhileStmt:
		g.writeIndent()
		g.write("do ")
		g.block(n.Body)
		g.write(" while (")
		g.expr(n.Cond)
		g.write(");\n")
	case *ir.ReturnStmt:
		g.writeIndent()
		g.write("return")
		if n.Value != nil {
			g.write(" ")
			g.expr(n.Value)
		}
		g.write(";\n")
	case *ir.BreakStmt:
		g.writeIndent()
		g.write("break;\n")
	case *ir.ContinueStmt:
		g.writeIndent()
		g.write("continue;\n")
	case *ir.AssignStmt:
		g.writeIndent()
		g.assign(n)
		g.write(";\n")
	case *ir.IncDecStmt:
		g.writeIndent()
		g.expr(n.Target)
		if n.Inc {
			g.write("++")
		} else {
			g.write("--")
		}
		g.write(";\n")
	case *ir.ExprStmt:
		g.writeIndent()
		g.expr(n.X)
		g.write(";\n")
	case *ir.DeclStmt:
		switch d := n.Decl.(type) {
		case *ir.VarDecl:
			g.writeIndent()
			g.varDecl(d)
			g.write(";\n")
		default:
			g.writeIndent()
			g.decl(d)
		}
	case *ir.PrintStmt:
		g.writeIndent()
		g.printStmt(n)
		g.write("\n")
	case *ir.ScanStmt:
		g.writeIndent()
		g.scanStmt(n)
		g.write("\n")
	default:
		g.writeIndent()
		g.writef("/* unsupported stmt %T */\n", s)
	}
}

// stmtInline writes a statement *without* trailing semicolon or newline,
// suitable for the init/post slots of a `for` header.
func (g *gen) stmtInline(s ir.Stmt) {
	switch n := s.(type) {
	case *ir.AssignStmt:
		g.assign(n)
	case *ir.IncDecStmt:
		g.expr(n.Target)
		if n.Inc {
			g.write("++")
		} else {
			g.write("--")
		}
	case *ir.ExprStmt:
		g.expr(n.X)
	case *ir.DeclStmt:
		if v, ok := n.Decl.(*ir.VarDecl); ok {
			g.varDecl(v)
		} else {
			g.writef("/* unsupported for-init %T */", n.Decl)
		}
	default:
		g.writef("/* unsupported for-init %T */", s)
	}
}

func (g *gen) ifStmt(n *ir.IfStmt) {
	// Go-style `if init; cond` has no direct C equivalent; we lower to a
	// surrounding block so the init's scope is contained.
	if n.Init != nil {
		g.write("{\n")
		g.indent++
		g.stmt(n.Init)
		g.writeIndent()
	}
	g.write("if (")
	g.expr(n.Cond)
	g.write(") ")
	g.block(n.Then)
	if n.Else != nil {
		g.write(" else ")
		// If the else block contains a single IfStmt, render it inline as
		// `else if` for readability.
		if len(n.Else.Stmts) == 1 {
			if inner, ok := n.Else.Stmts[0].(*ir.IfStmt); ok {
				g.ifStmt(inner)
				goto closeIf
			}
		}
		g.block(n.Else)
	}
closeIf:
	if n.Init != nil {
		g.write("\n")
		g.indent--
		g.writeIndent()
		g.write("}")
	}
}

func (g *gen) forStmt(n *ir.ForStmt) {
	// Infinite loop `for {}` → `for (;;) {}`.
	g.write("for (")
	if n.Init != nil {
		g.stmtInline(n.Init)
	}
	g.write("; ")
	if n.Cond != nil {
		g.expr(n.Cond)
	}
	g.write("; ")
	if n.Post != nil {
		g.stmtInline(n.Post)
	}
	g.write(") ")
	g.block(n.Body)
}

func (g *gen) assign(n *ir.AssignStmt) {
	g.expr(n.Target)
	g.writef(" %s ", n.Op.String())
	g.expr(n.Value)
}

func (g *gen) printStmt(n *ir.PrintStmt) {
	format := n.Format
	args := n.Args
	if format == "" {
		// Generate a format string from the argument types. Go's Println/Print
		// inserts spaces between args; Println adds a trailing newline.
		var parts []string
		for _, a := range args {
			parts = append(parts, formatSpecForType(inferType(a)))
		}
		sep := ""
		if len(args) > 1 {
			sep = " "
		}
		format = strings.Join(parts, sep)
		if n.Newline {
			format += "\n"
		}
	}
	g.write("printf(")
	g.write(cQuoteString(format))
	for _, a := range args {
		g.write(", ")
		g.expr(a)
	}
	g.write(");")
}

func (g *gen) scanStmt(n *ir.ScanStmt) {
	format := n.Format
	if format == "" {
		var parts []string
		for _, a := range n.Targets {
			parts = append(parts, formatSpecForType(inferType(a)))
		}
		format = strings.Join(parts, " ")
	}
	g.write("scanf(")
	g.write(cQuoteString(format))
	for _, t := range n.Targets {
		g.write(", &")
		g.expr(t)
	}
	g.write(");")
}

// === expressions ===========================================================

// expr writes an expression at "outermost" context — no surrounding operator
// to compete with, so parentheses are emitted only when sub-expressions need
// them. The precedence-aware machinery lives in exprPrec; this entry point
// just delegates.
func (g *gen) expr(e ir.Expr) { g.exprPrec(e, 0) }

// exprPrec writes e in a context whose surrounding precedence is parentPrec.
// A binary/unary child decides whether to wrap itself based on its own
// precedence vs. parentPrec.
func (g *gen) exprPrec(e ir.Expr, parentPrec int) {
	switch n := e.(type) {
	case *ir.Ident:
		g.write(n.Name)
	case *ir.Literal:
		g.literal(n)
	case *ir.BinaryExpr:
		prec := binPrec(n.Op)
		needParens := prec < parentPrec
		if needParens {
			g.write("(")
		}
		// Left side of a left-assoc op needs parens only when strictly weaker.
		g.exprPrec(n.Left, prec)
		g.writef(" %s ", n.Op.String())
		// Right side needs parens at equal precedence too (left-assoc).
		g.exprPrec(n.Right, prec+1)
		if needParens {
			g.write(")")
		}
	case *ir.UnaryExpr:
		// Unary binds tighter than any binary, so we never need outer parens.
		g.write(n.Op.String())
		g.exprPrec(n.Operand, unaryPrec)
	case *ir.CallExpr:
		g.expr(n.Func)
		g.write("(")
		for i, a := range n.Args {
			if i > 0 {
				g.write(", ")
			}
			g.expr(a)
		}
		g.write(")")
	case *ir.IndexExpr:
		g.expr(n.Array)
		g.write("[")
		g.expr(n.Index)
		g.write("]")
	case *ir.MemberExpr:
		g.expr(n.Object)
		g.writef(".%s", n.Field)
	case *ir.CastExpr:
		g.writef("((%s)", cType(n.Type))
		g.expr(n.Expr)
		g.write(")")
	case *ir.CompositeLit:
		// C99 compound literal: `(T){...}` for an rvalue.
		g.writef("(%s){", cType(n.Type))
		for i, el := range n.Elts {
			if i > 0 {
				g.write(", ")
			}
			if len(n.Keys) > 0 && n.Keys[i] != "" {
				g.writef(".%s = ", n.Keys[i])
			}
			g.expr(el)
		}
		g.write("}")
	default:
		g.writef("/* unsupported expr %T */", e)
	}
}

func (g *gen) literal(l *ir.Literal) {
	switch l.Kind {
	case ir.LitInt:
		g.writef("%d", l.Value)
	case ir.LitFloat:
		// Go float literals carry full precision; %g is concise but lossy.
		// Use strconv for a round-trip-safe form.
		if v, ok := l.Value.(float64); ok {
			s := strconv.FormatFloat(v, 'g', -1, 64)
			// Ensure it parses as a C double (must contain '.' or exponent).
			if !strings.ContainsAny(s, ".eE") {
				s += ".0"
			}
			g.write(s)
		} else {
			g.writef("%v", l.Value)
		}
	case ir.LitBool:
		if l.Value.(bool) {
			g.write("true")
		} else {
			g.write("false")
		}
	case ir.LitString:
		s, _ := l.Value.(string)
		g.write(cQuoteString(s))
	case ir.LitChar:
		r, _ := l.Value.(rune)
		g.write(cQuoteRune(r))
	case ir.LitNil:
		g.write("NULL")
	}
}

// === precedence ============================================================

// binPrec returns the binding strength of a binary operator. Higher = tighter.
// The numbers are arbitrary; only the relative order matters. The table is
// shared with gogen because Go and C agree on the precedence of the operators
// in our subset (and where they don't, our subset only uses the common part).
func binPrec(op ir.BinOp) int {
	switch op {
	case ir.BinOr:
		return 1
	case ir.BinAnd:
		return 2
	case ir.BinBitOr:
		return 3
	case ir.BinBitXor:
		return 4
	case ir.BinBitAnd:
		return 5
	case ir.BinEq, ir.BinNeq:
		return 6
	case ir.BinLt, ir.BinLeq, ir.BinGt, ir.BinGeq:
		return 7
	case ir.BinShl, ir.BinShr:
		return 8
	case ir.BinAdd, ir.BinSub:
		return 9
	case ir.BinMul, ir.BinDiv, ir.BinMod:
		return 10
	}
	return 0
}

// unaryPrec is the precedence used when an inner expression sits under a
// unary operator. Bigger than any binPrec result so child binaries always
// parenthesise themselves.
const unaryPrec = 100

// === type helpers ==========================================================

// declarator produces a C declarator string for `<type> <name>`, with the
// extra wrinkle that array dimensions sit between the name and trailing
// punctuation (`int a[5]`, not `int[5] a`). Used for variables, fields, and
// function parameters.
func declarator(t ir.Type, name string) string {
	if t == nil {
		return "int " + name
	}
	switch v := t.(type) {
	case *ir.ArrayType:
		// Recursive: handle int a[3][4] correctly.
		return declarator(v.Elem, fmt.Sprintf("%s[%d]", name, v.Size))
	}
	return cType(t) + " " + name
}

// cType returns the bare C spelling of a type (no declarator name).
func cType(t ir.Type) string {
	if t == nil {
		return "void"
	}
	switch v := t.(type) {
	case *ir.BasicType:
		return cBasicType(v)
	case *ir.NamedType:
		return v.Name
	case *ir.StructType:
		// Anonymous struct (rare in Go subset, but possible).
		var b strings.Builder
		b.WriteString("struct { ")
		for _, f := range v.Fields {
			b.WriteString(declarator(f.Type, f.Name))
			b.WriteString("; ")
		}
		b.WriteString("}")
		return b.String()
	case *ir.ArrayType:
		// Used as a bare type (e.g. return type) — not strictly legal in C
		// without a typedef, but we emit a pointer-like form so output is
		// still inspectable.
		return cType(v.Elem) + "*"
	}
	return "/*?*/"
}

func cBasicType(b *ir.BasicType) string {
	switch b.Kind {
	case ir.KindVoid:
		return "void"
	case ir.KindBool:
		return "bool"
	case ir.KindInt:
		if b.Bits == 0 {
			if b.Unsigned {
				return "unsigned int"
			}
			return "int"
		}
		if b.Unsigned {
			return fmt.Sprintf("uint%d_t", b.Bits)
		}
		return fmt.Sprintf("int%d_t", b.Bits)
	case ir.KindFloat:
		switch b.Bits {
		case 32:
			return "float"
		case 64:
			return "double"
		default:
			return "double"
		}
	case ir.KindChar:
		if b.Bits == 32 {
			// Go's rune is int32; the closest portable C type is int32_t.
			return "int32_t"
		}
		return "char"
	case ir.KindString:
		return "const char*"
	}
	return "int"
}

// inferType returns a best-effort Type for an expression based on what the
// translator filled in. It does not perform a full semantic analysis — it's
// enough to make printf format strings sensible for the common cases.
func inferType(e ir.Expr) ir.Type {
	if e == nil {
		return nil
	}
	if t := e.ExprType(); t != nil {
		return t
	}
	switch n := e.(type) {
	case *ir.CastExpr:
		return n.Type
	case *ir.BinaryExpr:
		// Comparison / logical ops yield bool; arithmetic mirrors the wider
		// side, but without a typed left operand we just default to int.
		switch n.Op {
		case ir.BinEq, ir.BinNeq, ir.BinLt, ir.BinLeq, ir.BinGt, ir.BinGeq,
			ir.BinAnd, ir.BinOr:
			return ir.Bool()
		}
		if l := inferType(n.Left); l != nil {
			return l
		}
		return inferType(n.Right)
	case *ir.UnaryExpr:
		return inferType(n.Operand)
	}
	return nil
}

func formatSpecForType(t ir.Type) string {
	if t == nil {
		return "%d"
	}
	switch v := t.(type) {
	case *ir.BasicType:
		switch v.Kind {
		case ir.KindBool:
			return "%d"
		case ir.KindInt:
			return "%d"
		case ir.KindFloat:
			if v.Bits == 32 {
				return "%f"
			}
			return "%lf"
		case ir.KindChar:
			return "%c"
		case ir.KindString:
			return "%s"
		}
	}
	return "%d"
}

// === string / rune escaping ===============================================

func cQuoteString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		writeCEscape(&b, r, false)
	}
	b.WriteByte('"')
	return b.String()
}

func cQuoteRune(r rune) string {
	var b strings.Builder
	b.WriteByte('\'')
	writeCEscape(&b, r, true)
	b.WriteByte('\'')
	return b.String()
}

func writeCEscape(b *strings.Builder, r rune, isChar bool) {
	switch r {
	case '\\':
		b.WriteString(`\\`)
	case '\n':
		b.WriteString(`\n`)
	case '\r':
		b.WriteString(`\r`)
	case '\t':
		b.WriteString(`\t`)
	case '\a':
		b.WriteString(`\a`)
	case '\b':
		b.WriteString(`\b`)
	case '\f':
		b.WriteString(`\f`)
	case '\v':
		b.WriteString(`\v`)
	case 0:
		b.WriteString(`\0`)
	case '"':
		if isChar {
			b.WriteRune(r)
		} else {
			b.WriteString(`\"`)
		}
	case '\'':
		if isChar {
			b.WriteString(`\'`)
		} else {
			b.WriteRune(r)
		}
	default:
		if r >= 0x20 && r < 0x7f {
			b.WriteRune(r)
		} else if r < 0x100 {
			fmt.Fprintf(b, `\x%02x`, r)
		} else {
			fmt.Fprintf(b, `\u%04x`, r)
		}
	}
}
