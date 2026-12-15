package goparser

import (
	"testing"

	"cgotranslator/internal/ast/goast"
	"cgotranslator/internal/token"
)

func parseOK(t *testing.T, src string) *goast.File {
	t.Helper()
	p := NewFromBytes([]byte(src), "t.go")
	f, err := p.ParseFile()
	if err != nil {
		t.Fatalf("parse failed: %v\nsource:\n%s", err, src)
	}
	return f
}

func TestPackageAndImports(t *testing.T) {
	src := `package main

import "fmt"
import (
	"os"
	"strings"
)

func main() {}
`
	f := parseOK(t, src)
	if f.Package != "main" {
		t.Fatalf("package: %q, want main", f.Package)
	}
	if len(f.Imports) != 3 {
		t.Fatalf("imports: %d, want 3", len(f.Imports))
	}
}

func TestFuncDecl(t *testing.T) {
	src := `package main
func add(a, b int) int { return a + b }
`
	f := parseOK(t, src)
	if len(f.Decls) != 1 {
		t.Fatalf("decls: %d", len(f.Decls))
	}
	fn, ok := f.Decls[0].(*goast.FuncDecl)
	if !ok {
		t.Fatalf("decl: %T", f.Decls[0])
	}
	if fn.Name != "add" {
		t.Fatalf("name: %s", fn.Name)
	}
	// The parser may represent `a, b int` as one Field with Names=[a,b] or
	// as two Fields with one name each. Both are accepted by the AST.
	totalNames := 0
	for _, p := range fn.Params {
		if len(p.Names) == 0 {
			totalNames++
		} else {
			totalNames += len(p.Names)
		}
	}
	if totalNames != 2 {
		t.Fatalf("param-name count: %d, want 2", totalNames)
	}
}

func TestShortVarDecl(t *testing.T) {
	src := `package main
func main() { x := 1; _ = x }
`
	f := parseOK(t, src)
	body := f.Decls[0].(*goast.FuncDecl).Body
	as, ok := body.List[0].(*goast.AssignStmt)
	if !ok || as.Tok != token.DEFINE {
		t.Fatalf("first stmt: %T (%v)", body.List[0], as)
	}
}

func TestIfElseChain(t *testing.T) {
	src := `package main
func main() {
	if x := 1; x > 0 {
	} else if x < 0 {
	} else {
	}
}
`
	f := parseOK(t, src)
	body := f.Decls[0].(*goast.FuncDecl).Body
	if_, ok := body.List[0].(*goast.IfStmt)
	if !ok {
		t.Fatalf("first stmt: %T", body.List[0])
	}
	if if_.Init == nil {
		t.Fatal("missing if-init")
	}
	if _, ok := if_.Else.(*goast.IfStmt); !ok {
		t.Fatalf("else: %T, want IfStmt", if_.Else)
	}
}

func TestForAllForms(t *testing.T) {
	src := `package main
func main() {
	for i := 0; i < 5; i++ {
	}
	for i < 5 {
	}
	for {
		break
	}
}
`
	f := parseOK(t, src)
	body := f.Decls[0].(*goast.FuncDecl).Body
	count := 0
	for _, s := range body.List {
		if _, ok := s.(*goast.ForStmt); ok {
			count++
		}
	}
	if count != 3 {
		t.Fatalf("for-stmt count: %d, want 3", count)
	}
}

func TestStructTypeDecl(t *testing.T) {
	src := `package main
type Point struct {
	x, y int
	name string
}
`
	f := parseOK(t, src)
	g, ok := f.Decls[0].(*goast.GenDecl)
	if !ok || g.Tok != token.TYPE {
		t.Fatalf("decl: %T %v", f.Decls[0], g)
	}
	ts := g.Specs[0].(*goast.TypeSpec)
	st, ok := ts.Type.(*goast.StructType)
	if !ok {
		t.Fatalf("type: %T", ts.Type)
	}
	if len(st.Fields) < 1 {
		t.Fatal("no struct fields parsed")
	}
}

func TestPrecedenceClimb(t *testing.T) {
	src := `package main
func main() {
	x := 1 + 2 * 3 == 4 + 6 * 7
	_ = x
}
`
	f := parseOK(t, src)
	body := f.Decls[0].(*goast.FuncDecl).Body
	as := body.List[0].(*goast.AssignStmt)
	bin, ok := as.Rhs[0].(*goast.BinaryExpr)
	if !ok || bin.Op != token.EQ {
		t.Fatalf("rhs: %T %+v", as.Rhs[0], bin)
	}
}

func TestArrayType(t *testing.T) {
	src := `package main
func main() {
	var arr [5]int
	arr[0] = 1
}
`
	f := parseOK(t, src)
	body := f.Decls[0].(*goast.FuncDecl).Body
	ds, ok := body.List[0].(*goast.DeclStmt)
	if !ok {
		t.Fatalf("first stmt: %T", body.List[0])
	}
	g := ds.Decl.(*goast.GenDecl)
	v := g.Specs[0].(*goast.ValueSpec)
	if _, ok := v.Type.(*goast.ArrayType); !ok {
		t.Fatalf("var type: %T, want ArrayType", v.Type)
	}
}

func TestRealisticProgram(t *testing.T) {
	src := `package main

import "fmt"

type Point struct {
	x int
	y int
}

func sum(a int, b int) int {
	return a + b
}

func main() {
	var arr [3]int
	for i := 0; i < 3; i++ {
		arr[i] = i * i
	}
	var p Point
	p.x = 3
	p.y = 4
	fmt.Printf("sum=%d origin=(%d,%d)\n", sum(arr[0], arr[1]), p.x, p.y)
}
`
	if _, err := NewFromBytes([]byte(src), "real.go").ParseFile(); err != nil {
		t.Fatalf("parse failed: %v", err)
	}
}
