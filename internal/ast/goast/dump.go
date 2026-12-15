package goast

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"cgotranslator/internal/token"
)

// Dump prints a human-readable, indented tree of a parsed Go AST. Format is
// debug-oriented (mirrors cast.Dump) and not stable across versions.
func Dump(w io.Writer, f *File) {
	d := &dumper{w: w}
	d.line("File %s package=%q", f.Position, f.Package)
	d.indent++
	for _, imp := range f.Imports {
		alias := ""
		if imp.Name != "" {
			alias = imp.Name + " "
		}
		d.line(`Import %s%q`, alias, imp.Path)
	}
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
			params = append(params, fieldString(p))
		}
		var results []string
		for _, r := range n.Results {
			results = append(results, fieldString(r))
		}
		ret := ""
		if len(results) > 0 {
			ret = " -> " + strings.Join(results, ", ")
		}
		d.line("FuncDecl %s(%s)%s", n.Name, strings.Join(params, ", "), ret)
		if n.Body != nil {
			d.indent++
			d.dumpStmt(n.Body)
			d.indent--
		}
	case *GenDecl:
		d.line("GenDecl %s", n.Tok)
		d.indent++
		for _, s := range n.Specs {
			d.dumpSpec(s)
		}
		d.indent--
	default:
		d.line("<unknown decl %T>", decl)
	}
}

func (d *dumper) dumpSpec(s Spec) {
	switch n := s.(type) {
	case *ValueSpec:
		typ := ""
		if n.Type != nil {
			typ = " : " + typeString(n.Type)
		}
		d.line("ValueSpec [%s]%s", strings.Join(n.Names, ", "), typ)
		if len(n.Values) > 0 {
			d.indent++
			for i, v := range n.Values {
				d.dumpExpr(fmt.Sprintf("val[%d]", i), v)
			}
			d.indent--
		}
	case *TypeSpec:
		d.line("TypeSpec %s = %s", n.Name, typeString(n.Type))
		if st, ok := n.Type.(*StructType); ok {
			d.indent++
			for _, f := range st.Fields {
				d.line("field %s", fieldString(f))
			}
			d.indent--
		}
	default:
		d.line("<unknown spec %T>", s)
	}
}

func fieldString(f *Field) string {
	t := typeString(f.Type)
	if len(f.Names) == 0 {
		return t
	}
	return strings.Join(f.Names, ",") + " " + t
}

func (d *dumper) dumpStmt(s Stmt) {
	switch n := s.(type) {
	case *BlockStmt:
		d.line("Block")
		d.indent++
		for _, x := range n.List {
			d.dumpStmt(x)
		}
		d.indent--
	case *ExprStmt:
		d.line("ExprStmt")
		d.indent++
		d.dumpExpr("x", n.X)
		d.indent--
	case *AssignStmt:
		d.line("Assign %s", n.Tok)
		d.indent++
		for i, x := range n.Lhs {
			d.dumpExpr(fmt.Sprintf("lhs[%d]", i), x)
		}
		for i, x := range n.Rhs {
			d.dumpExpr(fmt.Sprintf("rhs[%d]", i), x)
		}
		d.indent--
	case *IncDecStmt:
		d.line("IncDec %s", n.Tok)
		d.indent++
		d.dumpExpr("x", n.X)
		d.indent--
	case *IfStmt:
		d.line("If")
		d.indent++
		if n.Init != nil {
			d.line("init:")
			d.indent++
			d.dumpStmt(n.Init)
			d.indent--
		}
		d.dumpExpr("cond", n.Cond)
		d.line("then:")
		d.indent++
		d.dumpStmt(n.Body)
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
			d.line("post:")
			d.indent++
			d.dumpStmt(n.Post)
			d.indent--
		}
		d.line("body:")
		d.indent++
		d.dumpStmt(n.Body)
		d.indent--
		d.indent--
	case *ReturnStmt:
		d.line("Return")
		if len(n.Results) > 0 {
			d.indent++
			for i, r := range n.Results {
				d.dumpExpr(fmt.Sprintf("val[%d]", i), r)
			}
			d.indent--
		}
	case *BranchStmt:
		d.line("Branch %s", n.Tok)
	case *DeclStmt:
		d.line("DeclStmt")
		d.indent++
		d.dumpDecl(n.Decl)
		d.indent--
	default:
		d.line("<unknown stmt %T>", s)
	}
}

func (d *dumper) dumpExpr(label string, e Expr) {
	if e == nil {
		d.line("%s: <nil>", label)
		return
	}
	switch n := e.(type) {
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
		d.line("%s: Unary %s", label, n.Op)
		d.indent++
		d.dumpExpr("x", n.X)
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
		d.line("%s: Selector .%s", label, n.Sel)
		d.indent++
		d.dumpExpr("obj", n.X)
		d.indent--
	case *ParenExpr:
		d.line("%s: Paren", label)
		d.indent++
		d.dumpExpr("x", n.X)
		d.indent--
	case *ArrayType:
		d.line("%s: ArrayType %s", label, typeString(n))
	case *StructType:
		d.line("%s: StructType %s", label, typeString(n))
	case *CompositeLit:
		d.line("%s: CompositeLit %s", label, typeString(n.Type))
		d.indent++
		for i, el := range n.Elts {
			d.dumpExpr(fmt.Sprintf("elt[%d]", i), el)
		}
		d.indent--
	case *KeyValueExpr:
		d.line("%s: KeyValue", label)
		d.indent++
		d.dumpExpr("key", n.Key)
		d.dumpExpr("value", n.Value)
		d.indent--
	default:
		d.line("%s: <unknown expr %T>", label, e)
	}
}

func formatLit(l *BasicLit) string {
	switch l.Kind {
	case token.INT:
		return fmt.Sprintf("Lit int(%v)", l.Decoded)
	case token.FLOAT:
		return fmt.Sprintf("Lit float(%v)", l.Decoded)
	case token.STRING, token.RAW_STRING:
		if s, ok := l.Decoded.(string); ok {
			return "Lit string(" + strconv.Quote(s) + ")"
		}
		return fmt.Sprintf("Lit string(%v)", l.Decoded)
	case token.CHAR:
		if r, ok := l.Decoded.(rune); ok {
			return fmt.Sprintf("Lit rune(%q)", string(r))
		}
		return fmt.Sprintf("Lit rune(%v)", l.Decoded)
	}
	return fmt.Sprintf("Lit %s(%v)", l.Kind, l.Decoded)
}

func typeString(e Expr) string {
	switch n := e.(type) {
	case nil:
		return "<inferred>"
	case *Ident:
		return n.Name
	case *ArrayType:
		size := ""
		if lit, ok := n.Len.(*BasicLit); ok && lit.Decoded != nil {
			size = fmt.Sprintf("%v", lit.Decoded)
		}
		return "[" + size + "]" + typeString(n.Elem)
	case *StructType:
		return "struct{...}"
	case *SelectorExpr:
		return typeString(n.X) + "." + n.Sel
	}
	return fmt.Sprintf("<expr %T>", e)
}
