package ir

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Dump prints a human-readable, indented tree of an IR Program. It's intended
// for the `--dump-ir` CLI flag and tests; the format is debug-oriented and
// not stable.
func Dump(w io.Writer, p *Program) {
	d := &dumper{w: w}
	d.printf("Program package=%q\n", p.Package)
	d.indent++
	for _, decl := range p.Decls {
		d.dumpDecl(decl)
	}
}

type dumper struct {
	w      io.Writer
	indent int
}

func (d *dumper) line(format string, args ...any) {
	d.printf(strings.Repeat("  ", d.indent)+format+"\n", args...)
}

func (d *dumper) printf(format string, args ...any) {
	fmt.Fprintf(d.w, format, args...)
}

func (d *dumper) dumpDecl(decl Decl) {
	switch n := decl.(type) {
	case *FuncDecl:
		var params []string
		for _, p := range n.Params {
			params = append(params, p.Name+":"+typeStr(p.Type))
		}
		ret := "void"
		if n.ReturnType != nil {
			ret = typeStr(n.ReturnType)
		}
		d.line("FuncDecl %s(%s) -> %s", n.Name, strings.Join(params, ", "), ret)
		if n.Body != nil {
			d.indent++
			d.dumpStmt(n.Body)
			d.indent--
		}
	case *VarDecl:
		d.line("VarDecl %s : %s%s", n.Name, typeStr(n.Type), constSuffix(n))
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
	case *TypeDecl:
		d.line("TypeDecl %s = %s", n.Name, typeStr(n.Underlying))
	default:
		d.line("<unknown decl %T>", decl)
	}
}

func constSuffix(v *VarDecl) string {
	switch {
	case v.IsConst && v.IsGlobal:
		return " (const, global)"
	case v.IsConst:
		return " (const)"
	case v.IsGlobal:
		return " (global)"
	}
	return ""
}

func (d *dumper) dumpStmt(stmt Stmt) {
	switch n := stmt.(type) {
	case *Block:
		d.line("Block")
		d.indent++
		for _, s := range n.Stmts {
			d.dumpStmt(s)
		}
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
		if n.Then != nil {
			d.dumpStmt(n.Then)
		}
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
		d.dumpStmt(n.Body)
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
		d.dumpExpr("cond", n.Cond)
		d.dumpStmt(n.Body)
		d.indent--
	case *ReturnStmt:
		d.line("Return")
		if n.Value != nil {
			d.indent++
			d.dumpExpr("value", n.Value)
			d.indent--
		}
	case *BreakStmt:
		d.line("Break")
	case *ContinueStmt:
		d.line("Continue")
	case *AssignStmt:
		d.line("Assign %s", n.Op)
		d.indent++
		d.dumpExpr("target", n.Target)
		d.dumpExpr("value", n.Value)
		d.indent--
	case *IncDecStmt:
		op := "++"
		if !n.Inc {
			op = "--"
		}
		d.line("IncDec %s", op)
		d.indent++
		d.dumpExpr("target", n.Target)
		d.indent--
	case *ExprStmt:
		d.line("ExprStmt")
		d.indent++
		d.dumpExpr("x", n.X)
		d.indent--
	case *DeclStmt:
		d.line("DeclStmt")
		d.indent++
		d.dumpDecl(n.Decl)
		d.indent--
	case *PrintStmt:
		nl := ""
		if n.Newline {
			nl = " (newline)"
		}
		fmtStr := ""
		if n.Format != "" {
			fmtStr = " format=" + strconv.Quote(n.Format)
		}
		d.line("Print%s%s", fmtStr, nl)
		d.indent++
		for _, a := range n.Args {
			d.dumpExpr("arg", a)
		}
		d.indent--
	case *ScanStmt:
		fmtStr := ""
		if n.Format != "" {
			fmtStr = " format=" + strconv.Quote(n.Format)
		}
		d.line("Scan%s", fmtStr)
		d.indent++
		for _, a := range n.Targets {
			d.dumpExpr("target", a)
		}
		d.indent--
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
	case *BinaryExpr:
		d.line("%s: Binary %s", label, n.Op)
		d.indent++
		d.dumpExpr("L", n.Left)
		d.dumpExpr("R", n.Right)
		d.indent--
	case *UnaryExpr:
		d.line("%s: Unary %s", label, n.Op)
		d.indent++
		d.dumpExpr("x", n.Operand)
		d.indent--
	case *CallExpr:
		d.line("%s: Call", label)
		d.indent++
		d.dumpExpr("fn", n.Func)
		for _, a := range n.Args {
			d.dumpExpr("arg", a)
		}
		d.indent--
	case *IndexExpr:
		d.line("%s: Index", label)
		d.indent++
		d.dumpExpr("array", n.Array)
		d.dumpExpr("index", n.Index)
		d.indent--
	case *MemberExpr:
		d.line("%s: Member .%s", label, n.Field)
		d.indent++
		d.dumpExpr("obj", n.Object)
		d.indent--
	case *Ident:
		d.line("%s: Ident %q", label, n.Name)
	case *Literal:
		d.line("%s: Literal %s", label, formatLit(n))
	case *CastExpr:
		d.line("%s: Cast -> %s", label, typeStr(n.Type))
		d.indent++
		d.dumpExpr("x", n.Expr)
		d.indent--
	case *CompositeLit:
		d.line("%s: CompositeLit %s", label, typeStr(n.Type))
		d.indent++
		for i, el := range n.Elts {
			key := ""
			if i < len(n.Keys) && n.Keys[i] != "" {
				key = n.Keys[i] + ":"
			}
			d.dumpExpr("elt"+key, el)
		}
		d.indent--
	default:
		d.line("%s: <unknown expr %T>", label, expr)
	}
}

func formatLit(l *Literal) string {
	switch l.Kind {
	case LitInt:
		return fmt.Sprintf("int(%v)", l.Value)
	case LitFloat:
		return fmt.Sprintf("float(%v)", l.Value)
	case LitBool:
		return fmt.Sprintf("bool(%v)", l.Value)
	case LitString:
		return fmt.Sprintf("string(%q)", l.Value)
	case LitChar:
		if r, ok := l.Value.(rune); ok {
			return fmt.Sprintf("char(%q)", string(r))
		}
		return fmt.Sprintf("char(%v)", l.Value)
	case LitNil:
		return "nil"
	}
	return "<lit?>"
}

func typeStr(t Type) string {
	if t == nil {
		return "<nil>"
	}
	return t.String()
}
