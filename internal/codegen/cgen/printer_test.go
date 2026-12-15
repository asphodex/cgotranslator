package cgen

import (
	"bytes"
	"strings"
	"testing"

	"cgotranslator/internal/ir"
)

// emit is a tiny helper: run Generate on a Program and return the resulting
// source. Test bodies then assert against substring patterns — the goal is
// catching shape regressions, not byte-level golden comparisons.
func emit(t *testing.T, p *ir.Program) string {
	t.Helper()
	var b bytes.Buffer
	if err := Generate(&b, p); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return b.String()
}

func TestEmitEmptyMain(t *testing.T) {
	prog := &ir.Program{
		Decls: []ir.Decl{
			&ir.FuncDecl{Name: "main", Body: &ir.Block{}},
		},
	}
	got := emit(t, prog)
	for _, want := range []string{"int main(void) {", "return 0;"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in output:\n%s", want, got)
		}
	}
}

func TestEmitStructDecl(t *testing.T) {
	prog := &ir.Program{
		Decls: []ir.Decl{
			&ir.StructDecl{Name: "Point", Fields: []*ir.Field{
				{Name: "x", Type: ir.Int()},
				{Name: "y", Type: ir.Int()},
			}},
			&ir.FuncDecl{Name: "main", Body: &ir.Block{}},
		},
	}
	got := emit(t, prog)
	wants := []string{
		"typedef struct Point {",
		"    int x;",
		"    int y;",
		"} Point;",
	}
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in output:\n%s", w, got)
		}
	}
}

func TestEmitIfElse(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.IfStmt{
			Cond: &ir.BinaryExpr{Op: ir.BinLt, Left: &ir.Ident{Name: "x"}, Right: &ir.Literal{Kind: ir.LitInt, Value: int64(0), Type: ir.Int()}},
			Then: &ir.Block{Stmts: []ir.Stmt{&ir.ReturnStmt{Value: &ir.Literal{Kind: ir.LitInt, Value: int64(-1), Type: ir.Int()}}}},
			Else: &ir.Block{Stmts: []ir.Stmt{&ir.ReturnStmt{Value: &ir.Literal{Kind: ir.LitInt, Value: int64(1), Type: ir.Int()}}}},
		},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "sign", ReturnType: ir.Int(), Params: []*ir.Param{{Name: "x", Type: ir.Int()}}, Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, "if (x < 0) {") {
		t.Errorf("if-condition: %s", got)
	}
	if !strings.Contains(got, "} else {") {
		t.Errorf("else branch: %s", got)
	}
}

func TestEmitForLoop(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.ForStmt{
			Init: &ir.DeclStmt{Decl: &ir.VarDecl{Name: "i", Type: ir.Int(), Init: &ir.Literal{Kind: ir.LitInt, Value: int64(0), Type: ir.Int()}}},
			Cond: &ir.BinaryExpr{Op: ir.BinLt, Left: &ir.Ident{Name: "i"}, Right: &ir.Literal{Kind: ir.LitInt, Value: int64(5), Type: ir.Int()}},
			Post: &ir.IncDecStmt{Target: &ir.Ident{Name: "i"}, Inc: true},
			Body: &ir.Block{},
		},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, "for (int i = 0; i < 5; i++)") {
		t.Errorf("for header: %s", got)
	}
}

func TestEmitPrintfFromFormat(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.PrintStmt{
			Format: "x=%d\n",
			Args:   []ir.Expr{&ir.Literal{Kind: ir.LitInt, Value: int64(42), Type: ir.Int()}},
		},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, `printf("x=%d\n", 42);`) {
		t.Errorf("printf line:\n%s", got)
	}
	if !strings.Contains(got, "#include <stdio.h>") {
		t.Errorf("missing stdio.h include")
	}
}

func TestEmitPrintlnGeneratesFormat(t *testing.T) {
	// Println without a format string should auto-generate one based on arg
	// types and append a trailing newline.
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.PrintStmt{
			Args: []ir.Expr{
				&ir.Literal{Kind: ir.LitInt, Value: int64(1), Type: ir.Int()},
				&ir.Literal{Kind: ir.LitFloat, Value: 1.5, Type: ir.Float64()},
			},
			Newline: true,
		},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", Body: body}}}
	got := emit(t, prog)
	// Expected format includes both specifiers separated by a space + newline.
	if !strings.Contains(got, `printf("%d %lf\n"`) {
		t.Errorf("printf format for Println: %s", got)
	}
}

func TestEmitScanStmt(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.ScanStmt{Format: "%d", Targets: []ir.Expr{&ir.Ident{Name: "x"}}},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, `scanf("%d", &x);`) {
		t.Errorf("scanf line: %s", got)
	}
}

func TestEmitCompositeLitInit(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.DeclStmt{Decl: &ir.VarDecl{
			Name: "p",
			Type: &ir.NamedType{Name: "Point"},
			Init: &ir.CompositeLit{
				Type: &ir.NamedType{Name: "Point"},
				Elts: []ir.Expr{
					&ir.Literal{Kind: ir.LitInt, Value: int64(1), Type: ir.Int()},
					&ir.Literal{Kind: ir.LitInt, Value: int64(2), Type: ir.Int()},
				},
			},
		}},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", Body: body}}}
	got := emit(t, prog)
	// In init position the cgen drops the (T) cast wrapper.
	if !strings.Contains(got, "Point p = {1, 2};") {
		t.Errorf("composite-lit init: %s", got)
	}
}

func TestEmitPrecedenceDropsParens(t *testing.T) {
	// a + b * c should print without parens around (b*c) since * binds tighter.
	expr := &ir.BinaryExpr{
		Op:    ir.BinAdd,
		Left:  &ir.Ident{Name: "a"},
		Right: &ir.BinaryExpr{Op: ir.BinMul, Left: &ir.Ident{Name: "b"}, Right: &ir.Ident{Name: "c"}},
	}
	body := &ir.Block{Stmts: []ir.Stmt{&ir.ReturnStmt{Value: expr}}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "f", ReturnType: ir.Int(), Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, "a + b * c") {
		t.Errorf("expected unparenthesised a+b*c; got:\n%s", got)
	}
}

func TestEmitPrecedenceKeepsParensWhenNeeded(t *testing.T) {
	// (a + b) * c — outer is *, child + has lower prec; we must keep parens.
	expr := &ir.BinaryExpr{
		Op:    ir.BinMul,
		Left:  &ir.BinaryExpr{Op: ir.BinAdd, Left: &ir.Ident{Name: "a"}, Right: &ir.Ident{Name: "b"}},
		Right: &ir.Ident{Name: "c"},
	}
	body := &ir.Block{Stmts: []ir.Stmt{&ir.ReturnStmt{Value: expr}}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "f", ReturnType: ir.Int(), Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, "(a + b) * c") {
		t.Errorf("expected (a+b)*c; got:\n%s", got)
	}
}
