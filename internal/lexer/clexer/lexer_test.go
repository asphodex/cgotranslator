package clexer

import (
	"testing"

	"cgotranslator/internal/token"
)

type tok struct {
	t      token.TokenType
	lexeme string
}

// collect drains the lexer until EOF (or first error) and returns the token
// stream as (type, lexeme) pairs — that's enough to assert the lexer
// classified and bounded each token correctly without leaking position noise.
func collect(t *testing.T, src string) ([]tok, error) {
	t.Helper()
	l := New([]byte(src), "test.c")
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

func TestIdentifiersAndKeywords(t *testing.T) {
	got, err := collect(t, "int main if else while for return struct typedef _under x1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []tok{
		{token.IDENT, "int"}, // `int` is plain IDENT in our subset — parser promotes it
		{token.IDENT, "main"},
		{token.IF, "if"},
		{token.ELSE, "else"},
		{token.WHILE, "while"},
		{token.FOR, "for"},
		{token.RETURN, "return"},
		{token.STRUCT, "struct"},
		{token.TYPEDEF, "typedef"},
		{token.IDENT, "_under"},
		{token.IDENT, "x1"},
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
		{"0b1010", token.INT, int64(10)},
		{"1.5", token.FLOAT, 1.5},
		{"1e2", token.FLOAT, 100.0},
		{"3.14f", token.FLOAT, 3.14},
		{"100UL", token.INT, int64(100)},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			l := New([]byte(c.src), "n.c")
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

func TestStringAndChar(t *testing.T) {
	l := New([]byte(`"hello\n" 'a' '\t' "with \"quote\""`), "s.c")
	expected := []struct {
		typ   token.TokenType
		value any
	}{
		{token.STRING, "hello\n"},
		{token.CHAR, 'a'},
		{token.CHAR, '\t'},
		{token.STRING, `with "quote"`},
	}
	for i, ex := range expected {
		x, err := l.Next()
		if err != nil {
			t.Fatalf("token %d: %v", i, err)
		}
		if x.Type != ex.typ {
			t.Fatalf("token %d: type %s, want %s", i, x.Type, ex.typ)
		}
		if x.Value != ex.value {
			t.Fatalf("token %d: value %v (%T), want %v (%T)", i, x.Value, x.Value, ex.value, ex.value)
		}
	}
}

func TestMultiCharOperators(t *testing.T) {
	got, err := collect(t, "== != <= >= && || << >> += -= *= /= ++ -- -> ...")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []tok{
		{token.EQ, "=="}, {token.NEQ, "!="},
		{token.LEQ, "<="}, {token.GEQ, ">="},
		{token.LAND, "&&"}, {token.LOR, "||"},
		{token.LSHIFT, "<<"}, {token.RSHIFT, ">>"},
		{token.PLUS_EQ, "+="}, {token.MINUS_EQ, "-="},
		{token.STAR_EQ, "*="}, {token.SLASH_EQ, "/="},
		{token.INC, "++"}, {token.DEC, "--"},
		{token.ARROW, "->"}, {token.ELLIPSIS, "..."},
	}
	assertTokens(t, got, want)
}

func TestCommentsAndPreproc(t *testing.T) {
	src := `
// line comment
int /* block
   comment */ x;
#include <stdio.h>
#define FOO 1
x = 1;
`
	got, err := collect(t, src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []tok{
		{token.IDENT, "int"}, {token.IDENT, "x"}, {token.SEMICOLON, ";"},
		{token.IDENT, "x"}, {token.ASSIGN, "="}, {token.INT, "1"}, {token.SEMICOLON, ";"},
	}
	assertTokens(t, got, want)
}

func TestEscapeSequences(t *testing.T) {
	l := New([]byte(`"\n\t\\\""`), "e.c")
	x, err := l.Next()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if x.Type != token.STRING {
		t.Fatalf("expected STRING, got %s", x.Type)
	}
	want := "\n\t\\\""
	if x.Value != want {
		t.Fatalf("got %q, want %q", x.Value, want)
	}
}

func TestErrorOnUnterminatedString(t *testing.T) {
	l := New([]byte(`"oops`), "e.c")
	_, err := l.Next()
	if err == nil {
		t.Fatal("expected an error for unterminated string")
	}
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
