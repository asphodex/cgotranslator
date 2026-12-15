package ctoir

import (
	"testing"

	"cgotranslator/internal/ir"
	"cgotranslator/internal/parser/cparser"
)

func translate(t *testing.T, src string) *ir.Program {
	t.Helper()
	p := cparser.NewFromBytes([]byte(src), "t.c")
	file, err := p.ParseFile()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	prog, err := Translate(file)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	return prog
}

func TestPrintfLifts(t *testing.T) {
	prog := translate(t, `int main(void) { printf("%d\n", 42); return 0; }`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	ps, ok := body.Stmts[0].(*ir.PrintStmt)
	if !ok {
		t.Fatalf("expected PrintStmt, got %T", body.Stmts[0])
	}
	if ps.Format != "%d\n" || len(ps.Args) != 1 {
		t.Fatalf("Printf shape: %+v", ps)
	}
}

func TestScanfStripsAmp(t *testing.T) {
	prog := translate(t, `int main(void) { int x; scanf("%d", &x); return 0; }`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	ss, ok := body.Stmts[1].(*ir.ScanStmt)
	if !ok {
		t.Fatalf("expected ScanStmt, got %T", body.Stmts[1])
	}
	if _, ok := ss.Targets[0].(*ir.Ident); !ok {
		t.Fatalf("scan target type: %T (expected Ident, & stripped)", ss.Targets[0])
	}
}

func TestAssignExprLifts(t *testing.T) {
	prog := translate(t, `int main(void) { int x; x = 5; return 0; }`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	if _, ok := body.Stmts[1].(*ir.AssignStmt); !ok {
		t.Fatalf("expected AssignStmt, got %T", body.Stmts[1])
	}
}

func TestPostIncrementLifts(t *testing.T) {
	prog := translate(t, `int main(void) { int x; x++; return 0; }`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	id, ok := body.Stmts[1].(*ir.IncDecStmt)
	if !ok {
		t.Fatalf("expected IncDecStmt, got %T", body.Stmts[1])
	}
	if !id.Inc {
		t.Fatalf("expected ++, got --")
	}
}

func TestTypedefStructCollapses(t *testing.T) {
	prog := translate(t, `typedef struct Point { int x; int y; } Point;`)
	// Should collapse to a single StructDecl (name matches the tag).
	if len(prog.Decls) != 1 {
		t.Fatalf("decls: %d, want 1; got %+v", len(prog.Decls), prog.Decls)
	}
	if _, ok := prog.Decls[0].(*ir.StructDecl); !ok {
		t.Fatalf("decl 0: %T, want StructDecl", prog.Decls[0])
	}
}

func TestTypedefAlias(t *testing.T) {
	prog := translate(t, `typedef int Score;`)
	if len(prog.Decls) != 1 {
		t.Fatalf("decls: %d, want 1", len(prog.Decls))
	}
	td, ok := prog.Decls[0].(*ir.TypeDecl)
	if !ok {
		t.Fatalf("decl 0: %T, want TypeDecl", prog.Decls[0])
	}
	if td.Name != "Score" {
		t.Fatalf("typedef name: %s", td.Name)
	}
}

func TestForStaysFor(t *testing.T) {
	prog := translate(t, `int main(void) { for (int i = 0; i < 5; i++) { i; } return 0; }`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	if _, ok := body.Stmts[0].(*ir.ForStmt); !ok {
		t.Fatalf("expected ForStmt, got %T", body.Stmts[0])
	}
}

func TestWhileMaps(t *testing.T) {
	prog := translate(t, `int main(void) { while (1) break; return 0; }`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	if _, ok := body.Stmts[0].(*ir.WhileStmt); !ok {
		t.Fatalf("expected WhileStmt, got %T", body.Stmts[0])
	}
}

func TestUnsignedInt(t *testing.T) {
	prog := translate(t, `unsigned int g = 0;`)
	vd := prog.Decls[0].(*ir.VarDecl)
	bt, ok := vd.Type.(*ir.BasicType)
	if !ok || bt.Kind != ir.KindInt || !bt.Unsigned {
		t.Fatalf("type: %+v", vd.Type)
	}
}

func TestFloatVsDouble(t *testing.T) {
	prog := translate(t, `float a; double b;`)
	af := prog.Decls[0].(*ir.VarDecl).Type.(*ir.BasicType)
	if af.Kind != ir.KindFloat || af.Bits != 32 {
		t.Fatalf("float: %+v", af)
	}
	db := prog.Decls[1].(*ir.VarDecl).Type.(*ir.BasicType)
	if db.Kind != ir.KindFloat || db.Bits != 64 {
		t.Fatalf("double: %+v", db)
	}
}
