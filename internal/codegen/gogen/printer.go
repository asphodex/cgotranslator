// Package gogen prints Go source from the common IR.
//
// Like cgen, this is a direct tree-walk printer with no intermediate Go AST.
// It mirrors cgen's structure: collect imports, emit decls in three buckets
// (types, vars, funcs), then walk statements and expressions.
package gogen

import (
	"fmt"
	"go/format"
	"io"
	"sort"
	"strconv"
	"strings"

	"cgotranslator/internal/ir"
)

// Generate writes a complete Go file (package + imports + decls) for the
// given IR program to w. If the program has no explicit package name, "main"
// is assumed — this is the common case for C → Go conversion.
func Generate(w io.Writer, p *ir.Program) error {
	g := &gen{}
	pkg := p.Package
	if pkg == "" {
		pkg = "main"
	}
	g.writef("package %s\n\n", pkg)

	g.collectImports(p)
	g.writeImports()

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
		g.write("\n")
	}
	for _, d := range vars {
		g.decl(d)
	}
	if len(vars) > 0 {
		g.write("\n")
	}
	for i, d := range funcs {
		if i > 0 {
			g.write("\n")
		}
		g.decl(d)
	}

	// Final pass: run the output through go/format so that operator
	// spacing, alignment and trailing newlines match canonical gofmt
	// conventions (e.g. tight binding around `*`/`-` when the expression
	// also contains lower-precedence operators).
	src := g.buf.String()
	if formatted, err := format.Source([]byte(src)); err == nil {
		src = string(formatted)
	}
	_, err := io.WriteString(w, src)
	return err
}

type gen struct {
	buf     strings.Builder
	indent  int
	imports map[string]bool
}

func (g *gen) write(s string)            { g.buf.WriteString(s) }
func (g *gen) writef(f string, a ...any) { fmt.Fprintf(&g.buf, f, a...) }
func (g *gen) writeIndent() {
	for i := 0; i < g.indent; i++ {
		g.write("\t")
	}
}

// === imports ===============================================================

func (g *gen) collectImports(p *ir.Program) {
	g.imports = map[string]bool{}
	var walk func(n ir.Node)
	walk = func(n ir.Node) {
		switch v := n.(type) {
		case *ir.Program:
			for _, d := range v.Decls {
				walk(d)
			}
		case *ir.FuncDecl:
			if v.Body != nil {
				walk(v.Body)
			}
		case *ir.VarDecl:
			if v.Init != nil {
				walk(v.Init)
			}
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
		case *ir.PrintStmt, *ir.ScanStmt:
			g.imports["fmt"] = true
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
			walk(v.Expr)
		case *ir.CompositeLit:
			for _, el := range v.Elts {
				walk(el)
			}
		}
	}
	walk(p)
}

func (g *gen) writeImports() {
	if len(g.imports) == 0 {
		return
	}
	keys := make([]string, 0, len(g.imports))
	for k := range g.imports {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 1 {
		g.writef("import %q\n\n", keys[0])
		return
	}
	g.write("import (\n")
	for _, k := range keys {
		g.writef("\t%q\n", k)
	}
	g.write(")\n\n")
}

// === declarations ==========================================================

func (g *gen) decl(d ir.Decl) {
	switch n := d.(type) {
	case *ir.FuncDecl:
		g.funcDecl(n)
	case *ir.VarDecl:
		g.writeIndent()
		g.varDecl(n, true /*useVarKeyword*/)
		g.write("\n")
	case *ir.StructDecl:
		g.structDecl(n)
	case *ir.TypeDecl:
		g.writef("type %s %s\n", n.Name, goType(n.Underlying))
	}
}

func (g *gen) funcDecl(fn *ir.FuncDecl) {
	// `main` is special: Go requires `func main()` with no parameters and no
	// return value. IR from C sources will carry `int` and a trailing
	// `return 0`; strip both so the output is idiomatic and compiles.
	isMain := fn.Name == "main" && len(fn.Params) == 0
	g.writef("func %s(", fn.Name)
	for i, p := range fn.Params {
		if i > 0 {
			g.write(", ")
		}
		name := p.Name
		if name == "" {
			name = fmt.Sprintf("_p%d", i)
		}
		g.writef("%s %s", name, goType(p.Type))
	}
	g.write(")")
	if !isMain && fn.ReturnType != nil && !isVoid(fn.ReturnType) {
		g.writef(" %s", goType(fn.ReturnType))
	}
	if fn.Body == nil {
		g.write("\n")
		return
	}
	g.write(" ")
	body := fn.Body
	if isMain {
		body = stripTrailingZeroReturn(body)
	}
	g.block(body)
	g.write("\n")
}

func stripTrailingZeroReturn(b *ir.Block) *ir.Block {
	if b == nil || len(b.Stmts) == 0 {
		return b
	}
	last, ok := b.Stmts[len(b.Stmts)-1].(*ir.ReturnStmt)
	if !ok {
		return b
	}
	lit, ok := last.Value.(*ir.Literal)
	if !ok || lit.Kind != ir.LitInt {
		return b
	}
	if v, ok := lit.Value.(int64); !ok || v != 0 {
		return b
	}
	return &ir.Block{Stmts: b.Stmts[:len(b.Stmts)-1]}
}

// varDecl emits a Go variable declaration. When useVarKeyword is true the form
// is `var name T = init` (or `var name T`); when false (inside a `for` init
// slot, for example) we emit the short form `name := init`.
func (g *gen) varDecl(v *ir.VarDecl, useVarKeyword bool) {
	if !useVarKeyword && v.Init != nil {
		// Prefer `:=` for locals with an initializer; the type is inferable.
		g.writef("%s := ", v.Name)
		g.expr(v.Init)
		return
	}
	kw := "var "
	if v.IsConst {
		kw = "const "
	}
	g.write(kw)
	g.write(v.Name)
	if v.Type != nil && !isVoid(v.Type) {
		g.writef(" %s", goType(v.Type))
	}
	if v.Init != nil {
		g.write(" = ")
		g.expr(v.Init)
	}
}

func (g *gen) structDecl(s *ir.StructDecl) {
	g.writef("type %s struct {\n", s.Name)
	g.indent++
	for _, f := range s.Fields {
		g.writeIndent()
		g.writef("%s %s\n", f.Name, goType(f.Type))
	}
	g.indent--
	g.write("}\n")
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
		g.write("for ")
		g.expr(n.Cond)
		g.write(" ")
		g.block(n.Body)
		g.write("\n")
	case *ir.DoWhileStmt:
		// Go has no `do-while`. Lower to `for { body; if !cond { break } }`.
		g.writeIndent()
		g.write("for {\n")
		g.indent++
		if n.Body != nil {
			for _, s := range n.Body.Stmts {
				g.stmt(s)
			}
		}
		g.writeIndent()
		g.write("if !(")
		g.expr(n.Cond)
		g.write(") {\n")
		g.indent++
		g.writeIndent()
		g.write("break\n")
		g.indent--
		g.writeIndent()
		g.write("}\n")
		g.indent--
		g.writeIndent()
		g.write("}\n")
	case *ir.ReturnStmt:
		g.writeIndent()
		g.write("return")
		if n.Value != nil {
			g.write(" ")
			g.expr(n.Value)
		}
		g.write("\n")
	case *ir.BreakStmt:
		g.writeIndent()
		g.write("break\n")
	case *ir.ContinueStmt:
		g.writeIndent()
		g.write("continue\n")
	case *ir.AssignStmt:
		g.writeIndent()
		g.assign(n)
		g.write("\n")
	case *ir.IncDecStmt:
		g.writeIndent()
		g.expr(n.Target)
		if n.Inc {
			g.write("++")
		} else {
			g.write("--")
		}
		g.write("\n")
	case *ir.ExprStmt:
		g.writeIndent()
		g.expr(n.X)
		g.write("\n")
	case *ir.DeclStmt:
		switch d := n.Decl.(type) {
		case *ir.VarDecl:
			g.writeIndent()
			// Inside a function body, prefer `:=` when an initializer is
			// available — that's the idiomatic Go shape and survives round-trips.
			g.varDecl(d, d.Init == nil)
			g.write("\n")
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

// stmtInline writes a statement without leading indent or trailing newline,
// for the init / post slots of a `for` header.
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
			g.varDecl(v, false /*useVarKeyword*/)
		} else {
			g.writef("/* unsupported for-init %T */", n.Decl)
		}
	default:
		g.writef("/* unsupported for-init %T */", s)
	}
}

func (g *gen) ifStmt(n *ir.IfStmt) {
	g.write("if ")
	if n.Init != nil {
		g.stmtInline(n.Init)
		g.write("; ")
	}
	g.expr(n.Cond)
	g.write(" ")
	g.block(n.Then)
	if n.Else == nil {
		return
	}
	g.write(" else ")
	if len(n.Else.Stmts) == 1 {
		if inner, ok := n.Else.Stmts[0].(*ir.IfStmt); ok {
			g.ifStmt(inner)
			return
		}
	}
	g.block(n.Else)
}

func (g *gen) forStmt(n *ir.ForStmt) {
	// Go's `for` doesn't take parens. An all-empty header is just `for { ... }`.
	if n.Init == nil && n.Cond == nil && n.Post == nil {
		g.write("for ")
		g.block(n.Body)
		return
	}
	g.write("for ")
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
	g.write(" ")
	g.block(n.Body)
}

func (g *gen) assign(n *ir.AssignStmt) {
	g.expr(n.Target)
	g.writef(" %s ", n.Op.String())
	g.expr(n.Value)
}

// printStmt renders Print/Println/Printf depending on whether a format string
// was attached during translation.
func (g *gen) printStmt(n *ir.PrintStmt) {
	switch {
	case n.Format != "":
		g.write("fmt.Printf(")
		g.write(goQuoteString(n.Format))
		for _, a := range n.Args {
			g.write(", ")
			g.expr(a)
		}
		g.write(")")
	case n.Newline:
		g.write("fmt.Println(")
		for i, a := range n.Args {
			if i > 0 {
				g.write(", ")
			}
			g.expr(a)
		}
		g.write(")")
	default:
		g.write("fmt.Print(")
		for i, a := range n.Args {
			if i > 0 {
				g.write(", ")
			}
			g.expr(a)
		}
		g.write(")")
	}
}

func (g *gen) scanStmt(n *ir.ScanStmt) {
	if n.Format != "" {
		g.write("fmt.Scanf(")
		g.write(goQuoteString(n.Format))
		for _, t := range n.Targets {
			g.write(", &")
			g.expr(t)
		}
		g.write(")")
		return
	}
	g.write("fmt.Scan(")
	for i, t := range n.Targets {
		if i > 0 {
			g.write(", ")
		}
		g.write("&")
		g.expr(t)
	}
	g.write(")")
}

// === expressions ===========================================================

func (g *gen) expr(e ir.Expr) { g.exprPrec(e, 0) }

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
		g.exprPrec(n.Left, prec)
		g.writef(" %s ", n.Op.String())
		g.exprPrec(n.Right, prec+1)
		if needParens {
			g.write(")")
		}
	case *ir.UnaryExpr:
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
		// Go writes conversions as `T(x)`.
		g.writef("%s(", goType(n.Type))
		g.expr(n.Expr)
		g.write(")")
	case *ir.CompositeLit:
		g.writef("%s{", goType(n.Type))
		for i, el := range n.Elts {
			if i > 0 {
				g.write(", ")
			}
			if len(n.Keys) > 0 && n.Keys[i] != "" {
				g.writef("%s: ", n.Keys[i])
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
		if v, ok := l.Value.(float64); ok {
			s := strconv.FormatFloat(v, 'g', -1, 64)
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
		g.write(goQuoteString(s))
	case ir.LitChar:
		r, _ := l.Value.(rune)
		g.write(strconv.QuoteRune(r))
	case ir.LitNil:
		g.write("nil")
	}
}

// === precedence ============================================================
//
// Same table as cgen — Go and C agree on the operators in the subset.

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

const unaryPrec = 100

// === type helpers ==========================================================

func goType(t ir.Type) string {
	if t == nil {
		return ""
	}
	switch v := t.(type) {
	case *ir.BasicType:
		return goBasicType(v)
	case *ir.NamedType:
		return v.Name
	case *ir.StructType:
		var b strings.Builder
		b.WriteString("struct { ")
		for i, f := range v.Fields {
			if i > 0 {
				b.WriteString("; ")
			}
			fmt.Fprintf(&b, "%s %s", f.Name, goType(f.Type))
		}
		b.WriteString(" }")
		return b.String()
	case *ir.ArrayType:
		return fmt.Sprintf("[%d]%s", v.Size, goType(v.Elem))
	}
	return "/*?*/"
}

func goBasicType(b *ir.BasicType) string {
	switch b.Kind {
	case ir.KindVoid:
		return ""
	case ir.KindBool:
		return "bool"
	case ir.KindInt:
		if b.Bits == 0 {
			if b.Unsigned {
				return "uint"
			}
			return "int"
		}
		if b.Unsigned {
			return fmt.Sprintf("uint%d", b.Bits)
		}
		return fmt.Sprintf("int%d", b.Bits)
	case ir.KindFloat:
		if b.Bits == 32 {
			return "float32"
		}
		return "float64"
	case ir.KindChar:
		// Go's byte (=uint8) maps a C `char`; an 8-bit unsigned char from C
		// arrives here. A 32-bit rune from Go's side maps to `rune`.
		if b.Bits == 32 {
			return "rune"
		}
		return "byte"
	case ir.KindString:
		return "string"
	}
	return "int"
}

func isVoid(t ir.Type) bool {
	bt, ok := t.(*ir.BasicType)
	return ok && bt.Kind == ir.KindVoid
}

// === string escaping =======================================================

// goQuoteString renders a Go double-quoted string literal. strconv.Quote does
// the right thing for the subset (escapes the standard set, leaves printable
// ASCII alone, uses \uXXXX for non-ASCII).
func goQuoteString(s string) string {
	return strconv.Quote(s)
}
