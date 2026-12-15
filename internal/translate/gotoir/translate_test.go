package gotoir

import (
	"testing"

	"cgotranslator/internal/ir"
	"cgotranslator/internal/parser/goparser"
)

func translate(t *testing.T, src string) *ir.Program {
	t.Helper()
	p := goparser.NewFromBytes([]byte(src), "t.go")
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

func TestPrintlnLifts(t *testing.T) {
	prog := translate(t, `package main
import "fmt"
func main() { fmt.Println("hi", 1) }
`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	if _, ok := body.Stmts[0].(*ir.PrintStmt); !ok {
		t.Fatalf("expected PrintStmt, got %T", body.Stmts[0])
	}
	ps := body.Stmts[0].(*ir.PrintStmt)
	if !ps.Newline || ps.Format != "" || len(ps.Args) != 2 {
		t.Fatalf("Println shape: %+v", ps)
	}
}

func TestPrintfPreservesFormat(t *testing.T) {
	prog := translate(t, `package main
import "fmt"
func main() { fmt.Printf("x=%d\n", 42) }
`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	ps := body.Stmts[0].(*ir.PrintStmt)
	if ps.Format != "x=%d\n" || ps.Newline {
		t.Fatalf("Printf shape: %+v", ps)
	}
}

func TestScanStripsAmp(t *testing.T) {
	prog := translate(t, `package main
import "fmt"
func main() { var x int; fmt.Scan(&x) }
`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	// stmt 0 = var decl, stmt 1 = scan
	ss, ok := body.Stmts[1].(*ir.ScanStmt)
	if !ok {
		t.Fatalf("expected ScanStmt, got %T", body.Stmts[1])
	}
	if len(ss.Targets) != 1 {
		t.Fatalf("scan targets: %d", len(ss.Targets))
	}
	if _, ok := ss.Targets[0].(*ir.Ident); !ok {
		t.Fatalf("scan target stripped of &: got %T", ss.Targets[0])
	}
}

func TestShortVarDeclBecomesDeclStmt(t *testing.T) {
	prog := translate(t, `package main
func main() { x := 1; _ = x }
`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	ds, ok := body.Stmts[0].(*ir.DeclStmt)
	if !ok {
		t.Fatalf("expected DeclStmt, got %T", body.Stmts[0])
	}
	if _, ok := ds.Decl.(*ir.VarDecl); !ok {
		t.Fatalf("decl: %T", ds.Decl)
	}
}

func TestForBecomesWhileWhenOnlyCond(t *testing.T) {
	prog := translate(t, `package main
func main() { for true { break } }
`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	if _, ok := body.Stmts[0].(*ir.WhileStmt); !ok {
		t.Fatalf("expected WhileStmt, got %T", body.Stmts[0])
	}
}

func TestTypeConversionBecomesCast(t *testing.T) {
	prog := translate(t, `package main
func main() { x := float64(1) }
`)
	body := prog.Decls[0].(*ir.FuncDecl).Body
	ds := body.Stmts[0].(*ir.DeclStmt)
	vd := ds.Decl.(*ir.VarDecl)
	if _, ok := vd.Init.(*ir.CastExpr); !ok {
		t.Fatalf("init: %T, want CastExpr", vd.Init)
	}
}

func TestStructDecl(t *testing.T) {
	prog := translate(t, `package main
type Point struct { x int; y int }
func main() {}
`)
	var sd *ir.StructDecl
	for _, d := range prog.Decls {
		if s, ok := d.(*ir.StructDecl); ok {
			sd = s
		}
	}
	if sd == nil {
		t.Fatal("no StructDecl found")
	}
	if sd.Name != "Point" || len(sd.Fields) != 2 {
		t.Fatalf("Point: %+v", sd)
	}
}
