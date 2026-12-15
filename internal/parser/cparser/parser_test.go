package cparser

import (
	"strings"
	"testing"

	"cgotranslator/internal/ast/cast"
	"cgotranslator/internal/token"
)

func parseOK(t *testing.T, src string) *cast.File {
	t.Helper()
	p := NewFromBytes([]byte(src), "t.c")
	f, err := p.ParseFile()
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	return f
}

func TestEmptyFunc(t *testing.T) {
	f := parseOK(t, `void f(void) {}`)
	if len(f.Decls) != 1 {
		t.Fatalf("got %d decls, want 1", len(f.Decls))
	}
	fn, ok := f.Decls[0].(*cast.FuncDecl)
	if !ok {
		t.Fatalf("decl: %T, want *FuncDecl", f.Decls[0])
	}
	if fn.Name != "f" || fn.Body == nil || len(fn.Body.List) != 0 {
		t.Fatalf("unexpected FuncDecl: %+v", fn)
	}
}

func TestTypedefStruct(t *testing.T) {
	f := parseOK(t, `typedef struct Point { int x; int y; } Point;`)
	if len(f.Decls) != 1 {
		t.Fatalf("got %d decls, want 1", len(f.Decls))
	}
	td, ok := f.Decls[0].(*cast.TypedefDecl)
	if !ok {
		t.Fatalf("decl: %T, want *TypedefDecl", f.Decls[0])
	}
	if td.Name != "Point" || td.EmbeddedStruct == nil {
		t.Fatalf("typedef: %+v", td)
	}
	if len(td.EmbeddedStruct.Fields) != 2 {
		t.Fatalf("struct fields: %d, want 2", len(td.EmbeddedStruct.Fields))
	}
}

func TestIfWithElse(t *testing.T) {
	f := parseOK(t, `int main(void) { if (1) return 1; else return 0; }`)
	body := f.Decls[0].(*cast.FuncDecl).Body
	stmt, ok := body.List[0].(*cast.IfStmt)
	if !ok {
		t.Fatalf("first stmt: %T", body.List[0])
	}
	if stmt.Else == nil {
		t.Fatal("missing else")
	}
}

func TestForLoop(t *testing.T) {
	f := parseOK(t, `int main(void) { for (int i = 0; i < 5; i++) { i; } }`)
	body := f.Decls[0].(*cast.FuncDecl).Body
	for_, ok := body.List[0].(*cast.ForStmt)
	if !ok {
		t.Fatalf("first stmt: %T", body.List[0])
	}
	if for_.Init == nil || for_.Cond == nil || for_.Post == nil {
		t.Fatalf("for parts: %+v", for_)
	}
}

func TestPrecedenceClimb(t *testing.T) {
	// 1 + 2 * 3 == 4 + 6 * 7 — should bind as ((1+(2*3)) == (4+(6*7)))
	f := parseOK(t, `int main(void) { return 1 + 2 * 3 == 4 + 6 * 7; }`)
	body := f.Decls[0].(*cast.FuncDecl).Body
	ret, ok := body.List[0].(*cast.ReturnStmt)
	if !ok {
		t.Fatalf("first stmt: %T", body.List[0])
	}
	bin, ok := ret.Value.(*cast.BinaryExpr)
	if !ok {
		t.Fatalf("return value: %T, want BinaryExpr", ret.Value)
	}
	if bin.Op != token.EQ {
		t.Fatalf("root op: %s, want ==", bin.Op)
	}
	// Both sides should be `+` expressions.
	lhs, lok := bin.X.(*cast.BinaryExpr)
	rhs, rok := bin.Y.(*cast.BinaryExpr)
	if !lok || !rok || lhs.Op != token.PLUS || rhs.Op != token.PLUS {
		t.Fatalf("sub-trees: %T %T", bin.X, bin.Y)
	}
}

func TestErrorRecovery(t *testing.T) {
	// Two declarations, the first broken. The parser should resync and find the second.
	src := `int @ bad;
int good(void) { return 0; }`
	p := NewFromBytes([]byte(src), "t.c")
	f, err := p.ParseFile()
	if err == nil {
		t.Fatal("expected errors but got none")
	}
	// At least one well-formed decl should still come through.
	found := false
	for _, d := range f.Decls {
		if fn, ok := d.(*cast.FuncDecl); ok && fn.Name == "good" {
			found = true
		}
	}
	if !found {
		t.Fatalf("recovery: %d decls, no 'good'\nerrs: %v", len(f.Decls), err)
	}
}

func TestPostfixAndCall(t *testing.T) {
	f := parseOK(t, `int main(void) { foo(1, 2)[3].field++; }`)
	body := f.Decls[0].(*cast.FuncDecl).Body
	es, ok := body.List[0].(*cast.ExprStmt)
	if !ok {
		t.Fatalf("first stmt: %T", body.List[0])
	}
	un, ok := es.X.(*cast.UnaryExpr)
	if !ok || un.Op != token.INC || !un.Postfix {
		t.Fatalf("outer expr: %T %+v", es.X, un)
	}
	sel, ok := un.X.(*cast.SelectorExpr)
	if !ok || sel.Sel != "field" {
		t.Fatalf("selector: %T", un.X)
	}
	idx, ok := sel.X.(*cast.IndexExpr)
	if !ok {
		t.Fatalf("index: %T", sel.X)
	}
	if _, ok := idx.X.(*cast.CallExpr); !ok {
		t.Fatalf("call: %T", idx.X)
	}
}

func TestArrayDecl(t *testing.T) {
	f := parseOK(t, `int main(void) { int arr[5]; }`)
	body := f.Decls[0].(*cast.FuncDecl).Body
	ds := body.List[0].(*cast.DeclStmt)
	vd := ds.Decl.(*cast.VarDecl)
	if len(vd.Type.Array) != 1 || vd.Type.Array[0] != 5 {
		t.Fatalf("array dims: %v", vd.Type.Array)
	}
}

// Smoke: a small but full-shape program. We don't compare the tree exactly,
// just verify the parser returns a clean file.
func TestRealisticProgram(t *testing.T) {
	src := `#include <stdio.h>

typedef struct Point { int x; int y; } Point;

int sum(int a, int b) {
    return a + b;
}

int main(void) {
    Point p;
    p.x = 1;
    p.y = 2;
    int arr[3];
    for (int i = 0; i < 3; i++) arr[i] = sum(i, p.x);
    while (p.x < 10) { p.x++; }
    printf("done\n");
    return 0;
}`
	p := NewFromBytes([]byte(src), "real.c")
	_, err := p.ParseFile()
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
}

// Tiny helper: dump-tree contains the substring (lets us spot-check parser
// output via the dump). Kept here for tests that want a high-signal assertion
// without spelling out the full tree.
func dumpContains(t *testing.T, src, want string) {
	t.Helper()
	f := parseOK(t, src)
	var b strings.Builder
	cast.Dump(&b, f)
	if !strings.Contains(b.String(), want) {
		t.Fatalf("dump missing %q\nfull dump:\n%s", want, b.String())
	}
}

func TestDumpWhile(t *testing.T) {
	dumpContains(t, `int main(void) { while (1) break; }`, "While")
}
