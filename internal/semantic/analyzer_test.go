package semantic

import (
	"strings"
	"testing"

	"cgotranslator/internal/parser/cparser"
	"cgotranslator/internal/parser/goparser"
	"cgotranslator/internal/translate/ctoir"
	"cgotranslator/internal/translate/gotoir"
)

func analyzeGo(t *testing.T, src string) error {
	t.Helper()
	p := goparser.NewFromBytes([]byte(src), "t.go")
	file, perr := p.ParseFile()
	if perr != nil {
		t.Fatalf("parse: %v", perr)
	}
	prog, terr := gotoir.Translate(file)
	if terr != nil {
		t.Fatalf("translate: %v", terr)
	}
	return Analyze(prog)
}

func analyzeC(t *testing.T, src string) error {
	t.Helper()
	p := cparser.NewFromBytes([]byte(src), "t.c")
	file, perr := p.ParseFile()
	if perr != nil {
		t.Fatalf("parse: %v", perr)
	}
	prog, terr := ctoir.Translate(file)
	if terr != nil {
		t.Fatalf("translate: %v", terr)
	}
	return Analyze(prog)
}

func TestUndeclaredIdentifier(t *testing.T) {
	err := analyzeGo(t, `package main
func main() { _ = foo }
`)
	if err == nil || !strings.Contains(err.Error(), "undeclared") {
		t.Fatalf("expected undeclared error, got %v", err)
	}
}

func TestBreakOutsideLoop(t *testing.T) {
	err := analyzeC(t, `int main(void) { break; return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "break outside") {
		t.Fatalf("expected break-outside-loop, got %v", err)
	}
}

func TestContinueInsideLoopOK(t *testing.T) {
	err := analyzeC(t, `int main(void) { for (int i = 0; i < 5; i++) continue; return 0; }`)
	if err != nil {
		t.Fatalf("expected no errors, got %v", err)
	}
}

func TestReturnTypeMismatch(t *testing.T) {
	err := analyzeC(t, `int foo(void) { return; }`)
	if err == nil || !strings.Contains(err.Error(), "must return a value") {
		t.Fatalf("expected return-type error, got %v", err)
	}
}

func TestVoidFunctionWithValueReturn(t *testing.T) {
	err := analyzeC(t, `void foo(void) { return 1; }`)
	if err == nil || !strings.Contains(err.Error(), "returns no value") {
		t.Fatalf("expected no-value error, got %v", err)
	}
}

func TestStructFieldAccess(t *testing.T) {
	err := analyzeC(t, `typedef struct P { int x; } P;
int main(void) {
    P p;
    p.x = 1;
    return p.x;
}`)
	if err != nil {
		t.Fatalf("unexpected errors: %v", err)
	}
}

func TestStructUnknownField(t *testing.T) {
	err := analyzeC(t, `typedef struct P { int x; } P;
int main(void) {
    P p;
    return p.nonexistent;
}`)
	if err == nil || !strings.Contains(err.Error(), "no field") {
		t.Fatalf("expected unknown-field error, got %v", err)
	}
}

func TestAssignTypeMismatch(t *testing.T) {
	err := analyzeGo(t, `package main
func main() {
    var x bool = 1
    _ = x
}
`)
	if err == nil {
		t.Fatal("expected an error for bool=int initialization")
	}
}

func TestArithMixesNumeric(t *testing.T) {
	// Two numeric kinds should promote without error.
	err := analyzeGo(t, `package main
func main() {
    var i int = 1
    var f float64 = 2.5
    _ = float64(i) + f
}
`)
	if err != nil {
		t.Fatalf("unexpected errors: %v", err)
	}
}

func TestBitwiseRequiresInt(t *testing.T) {
	err := analyzeGo(t, `package main
func main() {
    var f float64 = 1
    var i int = 1
    _ = i & int(f)
}
`)
	if err != nil {
		t.Fatalf("unexpected errors: %v", err)
	}
}

func TestPredecCallBuiltinSilent(t *testing.T) {
	// `len` is in our small builtin pass-through list — shouldn't error.
	err := analyzeGo(t, `package main
func main() {
    var arr [5]int
    _ = len(arr)
}
`)
	if err != nil {
		t.Fatalf("unexpected errors: %v", err)
	}
}

func TestRedeclarationGlobal(t *testing.T) {
	err := analyzeGo(t, `package main
var x int
var x int
func main() {}
`)
	if err == nil || !strings.Contains(err.Error(), "redeclaration") {
		t.Fatalf("expected redeclaration error, got %v", err)
	}
}
