package gogen

import (
	"bytes"
	"strings"
	"testing"

	"cgotranslator/internal/ir"
)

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
	if !strings.Contains(got, "package main") {
		t.Errorf("missing package clause: %s", got)
	}
	if !strings.Contains(got, "func main() {") {
		t.Errorf("missing main signature: %s", got)
	}
	// Should NOT have `int` or `return 0` — gogen strips them for main.
	if strings.Contains(got, "return 0") {
		t.Errorf("gogen kept return 0 in main: %s", got)
	}
}

func TestEmitStripsTrailingReturnZeroForMain(t *testing.T) {
	// Even when the IR has int main + return 0 (as C front-end produces),
	// gogen should write `func main() { ... }` with no return.
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.PrintStmt{Format: "hi\n"},
		&ir.ReturnStmt{Value: &ir.Literal{Kind: ir.LitInt, Value: int64(0), Type: ir.Int()}},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", ReturnType: ir.Int(), Body: body}}}
	got := emit(t, prog)
	if strings.Contains(got, "func main() int") {
		t.Errorf("main kept return type: %s", got)
	}
	if strings.Contains(got, "return 0") {
		t.Errorf("main kept return 0: %s", got)
	}
}

func TestEmitImportFmt(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.PrintStmt{Args: []ir.Expr{&ir.Literal{Kind: ir.LitString, Value: "hi", Type: ir.String_()}}, Newline: true},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, `import "fmt"`) {
		t.Errorf("missing import \"fmt\": %s", got)
	}
	if !strings.Contains(got, "fmt.Println(") {
		t.Errorf("missing fmt.Println: %s", got)
	}
}

func TestEmitPrintfWithFormat(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.PrintStmt{
			Format: "x=%d\n",
			Args:   []ir.Expr{&ir.Literal{Kind: ir.LitInt, Value: int64(42), Type: ir.Int()}},
		},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, `fmt.Printf("x=%d\n", 42)`) {
		t.Errorf("fmt.Printf line: %s", got)
	}
}

func TestEmitScanWithAmp(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.ScanStmt{Targets: []ir.Expr{&ir.Ident{Name: "x"}}},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, "fmt.Scan(&x)") {
		t.Errorf("fmt.Scan line: %s", got)
	}
}

func TestEmitForAllForms(t *testing.T) {
	bodyClassic := &ir.ForStmt{
		Init: &ir.DeclStmt{Decl: &ir.VarDecl{Name: "i", Init: &ir.Literal{Kind: ir.LitInt, Value: int64(0), Type: ir.Int()}}},
		Cond: &ir.BinaryExpr{Op: ir.BinLt, Left: &ir.Ident{Name: "i"}, Right: &ir.Literal{Kind: ir.LitInt, Value: int64(5), Type: ir.Int()}},
		Post: &ir.IncDecStmt{Target: &ir.Ident{Name: "i"}, Inc: true},
		Body: &ir.Block{},
	}
	bodyWhile := &ir.WhileStmt{Cond: &ir.Literal{Kind: ir.LitBool, Value: true, Type: ir.Bool()}, Body: &ir.Block{Stmts: []ir.Stmt{&ir.BreakStmt{}}}}
	bodyInf := &ir.ForStmt{Body: &ir.Block{Stmts: []ir.Stmt{&ir.BreakStmt{}}}}

	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "f", Body: &ir.Block{Stmts: []ir.Stmt{bodyClassic, bodyWhile, bodyInf}}}}}
	got := emit(t, prog)
	for _, want := range []string{
		"for i := 0; i < 5; i++ {",
		"for true {",
		"for {",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in output:\n%s", want, got)
		}
	}
}

func TestEmitDoWhileLowering(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.DoWhileStmt{
			Body: &ir.Block{Stmts: []ir.Stmt{&ir.IncDecStmt{Target: &ir.Ident{Name: "i"}, Inc: true}}},
			Cond: &ir.BinaryExpr{Op: ir.BinLt, Left: &ir.Ident{Name: "i"}, Right: &ir.Literal{Kind: ir.LitInt, Value: int64(5), Type: ir.Int()}},
		},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "main", Body: body}}}
	got := emit(t, prog)
	// Lowering: `for { body; if !cond { break } }`
	if !strings.Contains(got, "for {") || !strings.Contains(got, "if !(i < 5) {") {
		t.Errorf("do-while lowering: %s", got)
	}
}

func TestEmitStructDecl(t *testing.T) {
	prog := &ir.Program{
		Decls: []ir.Decl{
			&ir.StructDecl{Name: "Point", Fields: []*ir.Field{
				{Name: "x", Type: ir.Int()},
				{Name: "y", Type: ir.Int()},
			}},
		},
	}
	got := emit(t, prog)
	for _, want := range []string{
		"type Point struct {",
		"\tx int",
		"\ty int",
		"}",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in output:\n%s", want, got)
		}
	}
}

func TestEmitCastExpr(t *testing.T) {
	body := &ir.Block{Stmts: []ir.Stmt{
		&ir.DeclStmt{Decl: &ir.VarDecl{
			Name: "y",
			Init: &ir.CastExpr{Type: ir.Float64(), Expr: &ir.Ident{Name: "x"}},
		}},
	}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "f", Body: body}}}
	got := emit(t, prog)
	if !strings.Contains(got, "y := float64(x)") {
		t.Errorf("cast: %s", got)
	}
}

func TestEmitPrecedence(t *testing.T) {
	expr := &ir.BinaryExpr{
		Op:    ir.BinAdd,
		Left:  &ir.Ident{Name: "a"},
		Right: &ir.BinaryExpr{Op: ir.BinMul, Left: &ir.Ident{Name: "b"}, Right: &ir.Ident{Name: "c"}},
	}
	body := &ir.Block{Stmts: []ir.Stmt{&ir.ReturnStmt{Value: expr}}}
	prog := &ir.Program{Decls: []ir.Decl{&ir.FuncDecl{Name: "f", ReturnType: ir.Int(), Body: body}}}
	got := emit(t, prog)
	// gofmt convention: when an expression mixes precedence levels, the
	// higher-precedence operator is printed without surrounding spaces.
	// So `a + b * c` becomes `a + b*c`. Crucially, no parentheses around
	// `b*c` since `*` binds tighter than `+`.
	if !strings.Contains(got, "a + b*c") {
		t.Errorf("missing unparenthesised expression: %s", got)
	}
}
