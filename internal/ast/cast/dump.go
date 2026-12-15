package cast

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"cgotranslator/internal/token"
)

// Dump prints a human-readable, indented tree of a parsed C AST. Format is
// debug-oriented; not stable across versions.
func Dump(w io.Writer, f *File) {
	d := &dumper{w: w}
	d.line("File %s", f.Position)
	d.indent++
	for _, decl := range f.Decls {
		d.dumpDecl(decl)
	}
}

type dumper struct {
	w      io.Writer
	indent int
}

func (d *dumper) line(format string, args ...any) {
	fmt.Fprint(d.w, strings.Repeat("  ", d.indent))
	fmt.Fprintf(d.w, format, args...)
	fmt.Fprintln(d.w)
}

func (d *dumper) dumpDecl(decl Decl) {
	switch n := decl.(type) {
	case *FuncDecl:
		var params []string
		for _, p := range n.Params {
			params = append(params, p.Name+":"+typeStr(p.Type))
		}
		if n.Variadic {
			params = append(params, "...")
		}
		mods := modifiers(n.Static, n.Extern, false)
		d.line("FuncDecl%s %s(%s) -> %s", mods, n.Name, strings.Join(params, ", "), typeStr(n.ReturnType))
		if n.Body != nil {
			d.indent++
			d.dumpStmt(n.Body)
			d.indent--
		}
	case *VarDecl:
		mods := modifiers(n.Static, n.Extern, n.IsGlobal)
		d.line("VarDecl%s %s : %s", mods, n.Name, typeStr(n.Type))
		if n.Init != nil {
			d.indent++
			d.dumpExpr("init", n.Init)
			d.indent--
		}
	case *StructDecl:
		d.line("StructDecl %s", n.Name)
		d.indent++
		for _, f := range n.Fields {
			d.line("field %s : %s", f.Name, typeStr(f.Type))
		}
		d.indent--
	case *TypedefDecl:
		d.line("TypedefDecl %s = %s", n.Name, typeStr(n.Underlying))
		if n.EmbeddedStruct != nil {
			d.indent++
			d.dumpDecl(n.EmbeddedStruct)
			d.indent--
		}
	default:
		d.line("<unknown decl %T>", decl)
	}
}

func modifiers(static, extern, global bool) string {
	var parts []string
	if static {
		parts = append(parts, "static")
	}
	if extern {
		parts = append(parts, "extern")
	}
	if global {
		parts = append(parts, "global")
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func (d *dumper) dumpStmt(stmt Stmt) {
	switch n := stmt.(type) {
	case *BlockStmt:
		d.line("Block")
		d.indent++
		for _, s := range n.List {
			d.dumpStmt(s)
		}
		d.indent--
	case *DeclStmt:
		d.line("DeclStmt")
		d.indent++
		d.dumpDecl(n.Decl)
		d.indent--
	case *ExprStmt:
		d.line("ExprStmt")
		d.indent++
		d.dumpExpr("x", n.X)
		d.indent--
	case *IfStmt:
		d.line("If")
		d.indent++
		d.dumpExpr("cond", n.Cond)
		d.line("then:")
		d.indent++
		d.dumpStmt(n.Then)
		d.indent--
		if n.Else != nil {
			d.line("else:")
			d.indent++
			d.dumpStmt(n.Else)
			d.indent--
		}
		d.indent--
	case *ForStmt:
		d.line("For")
		d.indent++
		if n.Init != nil {
			d.line("init:")
			d.indent++
			d.dumpStmt(n.Init)
			d.indent--
		}
		if n.Cond != nil {
			d.dumpExpr("cond", n.Cond)
		}
		if n.Post != nil {
			d.dumpExpr("post", n.Post)
		}
		d.line("body:")
		d.indent++
		d.dumpStmt(n.Body)
		d.indent--
		d.indent--
	case *WhileStmt:
		d.line("While")
		d.indent++
		d.dumpExpr("cond", n.Cond)
		d.dumpStmt(n.Body)
		d.indent--
	case *DoWhileStmt:
		d.line("DoWhile")
		d.indent++
		d.dumpStmt(n.Body)
		d.dumpExpr("cond", n.Cond)
		d.indent--
	case *ReturnStmt:
		d.line("Return")
		if n.Value != nil {
			d.indent++
			d.dumpExpr("value", n.Value)
			d.indent--
		}
	case *BranchStmt:
		d.line("Branch %s", n.Tok)
	default:
		d.line("<unknown stmt %T>", stmt)
	}
}

func (d *dumper) dumpExpr(label string, expr Expr) {
	if expr == nil {
		d.line("%s: <nil>", label)
		return
	}
	switch n := expr.(type) {
	case *Ident:
		d.line("%s: Ident %q", label, n.Name)
	case *BasicLit:
		d.line("%s: %s", label, formatLit(n))
	case *BinaryExpr:
		d.line("%s: Binary %s", label, n.Op)
		d.indent++
		d.dumpExpr("L", n.X)
		d.dumpExpr("R", n.Y)
		d.indent--
	case *UnaryExpr:
		kind := "Unary"
		if n.Postfix {
			kind = "Postfix"
		}
		d.line("%s: %s %s", label, kind, n.Op)
		d.indent++
		d.dumpExpr("x", n.X)
		d.indent--
	case *AssignExpr:
		d.line("%s: Assign %s", label, n.Op)
		d.indent++
		d.dumpExpr("lhs", n.Lhs)
		d.dumpExpr("rhs", n.Rhs)
		d.indent--
	case *CallExpr:
		d.line("%s: Call", label)
		d.indent++
		d.dumpExpr("fun", n.Fun)
		for _, a := range n.Args {
			d.dumpExpr("arg", a)
		}
		d.indent--
	case *IndexExpr:
		d.line("%s: Index", label)
		d.indent++
		d.dumpExpr("array", n.X)
		d.dumpExpr("index", n.Index)
		d.indent--
	case *SelectorExpr:
		sep := "."
		if n.Arrow {
			sep = "->"
		}
		d.line("%s: Selector %s%s", label, sep, n.Sel)
		d.indent++
		d.dumpExpr("obj", n.X)
		d.indent--
	case *ParenExpr:
		d.line("%s: Paren", label)
		d.indent++
		d.dumpExpr("x", n.X)
		d.indent--
	case *CastExpr:
		d.line("%s: Cast -> %s", label, typeStr(n.Type))
		d.indent++
		d.dumpExpr("x", n.X)
		d.indent--
	default:
		d.line("%s: <unknown expr %T>", label, expr)
	}
}

func formatLit(l *BasicLit) string {
	switch l.Kind {
	case token.INT:
		return fmt.Sprintf("Lit int(%v)", l.Decoded)
	case token.FLOAT:
		return fmt.Sprintf("Lit float(%v)", l.Decoded)
	case token.STRING:
		if s, ok := l.Decoded.(string); ok {
			return "Lit string(" + strconv.Quote(s) + ")"
		}
		return fmt.Sprintf("Lit string(%v)", l.Decoded)
	case token.CHAR:
		if r, ok := l.Decoded.(rune); ok {
			return fmt.Sprintf("Lit char(%q)", string(r))
		}
		return fmt.Sprintf("Lit char(%v)", l.Decoded)
	}
	return fmt.Sprintf("Lit %s(%v)", l.Kind, l.Decoded)
}

func typeStr(t *TypeName) string {
	if t == nil {
		return "<nil>"
	}
	var b strings.Builder
	if t.Const {
		b.WriteString("const ")
	}
	if len(t.Specs) == 0 {
		b.WriteString("<unspecified>")
	} else {
		b.WriteString(strings.Join(t.Specs, " "))
	}
	for i := 0; i < t.PtrLevel; i++ {
		b.WriteByte('*')
	}
	for _, n := range t.Array {
		b.WriteString("[")
		if n > 0 {
			b.WriteString(strconv.Itoa(n))
		}
		b.WriteString("]")
	}
	return b.String()
}
