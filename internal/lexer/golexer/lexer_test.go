package golexer

import (
	"testing"

	"cgotranslator/internal/token"
)

type tok struct {
	t      token.TokenType
	lexeme string
}

func collect(t *testing.T, src string) ([]tok, error) {
	t.Helper()
	l := New([]byte(src), "test.go")
	var out []tok
	for {
		x, err := l.Next()
		if err != nil {
			return out, err
		}
		if x.Type == token.EOF {
			break
		}
		out = append(out, tok{x.Type, x.Lexeme})
	}
	return out, nil
}

func TestKeywordsAndIdentifiers(t *testing.T) {
	got, err := collect(t, "package main func var const if else for return struct break continue MyVar α_β")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []tok{
		{token.PACKAGE, "package"},
		{token.IDENT, "main"},
		{token.FUNC, "func"},
		{token.VAR, "var"},
		{token.CONST, "const"},
		{token.IF, "if"},
		{token.ELSE, "else"},
		{token.FOR, "for"},
		{token.RETURN, "return"},
		{token.STRUCT, "struct"},
		{token.BREAK, "break"},
		{token.CONTINUE, "continue"},
		{token.IDENT, "MyVar"},
		{token.IDENT, "α_β"},
	}
	// Drop the trailing ASI semicolon if present — the test focuses on token classification.
	if len(got) > 0 && got[len(got)-1].t == token.SEMICOLON {
		got = got[:len(got)-1]
	}
	assertTokens(t, got, want)
}

func TestASIInsertsSemicolon(t *testing.T) {
	src := "x := 1\ny := 2\n"
	got, err := collect(t, src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Expect a SEMI after "1" (newline after value) and after "2" (EOF).
	want := []tok{
		{token.IDENT, "x"}, {token.DEFINE, ":="}, {token.INT, "1"},
		{token.SEMICOLON, "\n"},
		{token.IDENT, "y"}, {token.DEFINE, ":="}, {token.INT, "2"},
		{token.SEMICOLON, "\n"},
	}
	assertTokens(t, got, want)
}

func TestASIDoesntInsertAfterOperator(t *testing.T) {
	// `x +\n  y` should NOT insert a semi between `+` and `y`; the expression
	// continues across the newline.
	src := "x +\n y\n"
	got, err := collect(t, src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []tok{
		{token.IDENT, "x"}, {token.PLUS, "+"}, {token.IDENT, "y"},
		{token.SEMICOLON, "\n"},
	}
	assertTokens(t, got, want)
}

func TestNumbers(t *testing.T) {
	cases := []struct {
		src     string
		typ     token.TokenType
		decoded any
	}{
		{"42", token.INT, int64(42)},
		{"0x2A", token.INT, int64(42)},
		{"1.5", token.FLOAT, 1.5},
		{"1e2", token.FLOAT, 100.0},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			l := New([]byte(c.src), "n.go")
			x, err := l.Next()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if x.Type != c.typ {
				t.Fatalf("type: got %s, want %s", x.Type, c.typ)
			}
			if x.Value != c.decoded {
				t.Fatalf("value: got %v (%T), want %v (%T)", x.Value, x.Value, c.decoded, c.decoded)
			}
		})
	}
}

func TestRawString(t *testing.T) {
	l := New([]byte("`raw\n\\nstring`"), "r.go")
	x, err := l.Next()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if x.Type != token.RAW_STRING && x.Type != token.STRING {
		t.Fatalf("expected (RAW_)STRING, got %s", x.Type)
	}
	// Raw strings don't expand escapes.
	if s, ok := x.Value.(string); !ok || s != "raw\n\\nstring" {
		t.Fatalf("raw value: %v", x.Value)
	}
}

func TestMultiCharOperators(t *testing.T) {
	got, err := collect(t, "== != <= >= && || << >> += -= := ++ -- &^=")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Strip the ASI semi at the end if any.
	if len(got) > 0 && got[len(got)-1].t == token.SEMICOLON {
		got = got[:len(got)-1]
	}
	want := []tok{
		{token.EQ, "=="}, {token.NEQ, "!="},
		{token.LEQ, "<="}, {token.GEQ, ">="},
		{token.LAND, "&&"}, {token.LOR, "||"},
		{token.LSHIFT, "<<"}, {token.RSHIFT, ">>"},
		{token.PLUS_EQ, "+="}, {token.MINUS_EQ, "-="},
		{token.DEFINE, ":="},
		{token.INC, "++"}, {token.DEC, "--"},
		{token.ANDNOT_EQ, "&^="},
	}
	assertTokens(t, got, want)
}

func TestComments(t *testing.T) {
	src := `
// line
x // trailing
/* block
   comment */ y
`
	got, err := collect(t, src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// We expect x, ASI semi, y, ASI semi.
	want := []tok{
		{token.IDENT, "x"}, {token.SEMICOLON, "\n"},
		{token.IDENT, "y"}, {token.SEMICOLON, "\n"},
	}
	assertTokens(t, got, want)
}

func assertTokens(t *testing.T, got, want []tok) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("token count: got %d, want %d\n  got=%v\n  want=%v", len(got), len(want), got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("token %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}
