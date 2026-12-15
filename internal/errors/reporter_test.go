package errors

import (
	"bytes"
	"strings"
	"testing"

	"cgotranslator/internal/token"
)

func TestReporterSimpleError(t *testing.T) {
	src := []byte("int main(void) {\n    int x = undef;\n    return 0;\n}\n")
	r := NewReporter()
	r.AddSource("t.c", src)

	err := &Error{
		Phase:   PhaseSem,
		Pos:     token.Position{File: "t.c", Line: 2, Column: 13},
		Message: "undeclared identifier \"undef\"",
	}
	var buf bytes.Buffer
	r.Report(&buf, err)
	out := buf.String()

	for _, want := range []string{
		`sem error: undeclared identifier "undef"`,
		"--> t.c:2:13",
		"2 |     int x = undef;",
		"  |             ^",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in output:\n%s", want, out)
		}
	}
}

func TestReporterMultipleErrors(t *testing.T) {
	src := []byte("line1\nline2\nline3\n")
	r := NewReporter()
	r.AddSource("m.c", src)

	list := &List{Errs: []*Error{
		{Phase: PhaseParse, Pos: token.Position{File: "m.c", Line: 1, Column: 3}, Message: "first"},
		{Phase: PhaseSem, Pos: token.Position{File: "m.c", Line: 3, Column: 5}, Message: "second"},
	}}

	var buf bytes.Buffer
	r.Report(&buf, list)
	out := buf.String()

	if !strings.Contains(out, "2 errors:") {
		t.Errorf("missing header: %s", out)
	}
	if !strings.Contains(out, "parse error: first") {
		t.Errorf("missing first error: %s", out)
	}
	if !strings.Contains(out, "sem error: second") {
		t.Errorf("missing second error: %s", out)
	}
	if !strings.Contains(out, "1 | line1") || !strings.Contains(out, "3 | line3") {
		t.Errorf("missing source excerpts: %s", out)
	}
}

func TestReporterNoSourceFallback(t *testing.T) {
	// No AddSource — the reporter should still print the message + location,
	// just without the line excerpt.
	r := NewReporter()
	err := &Error{
		Phase:   PhaseLex,
		Pos:     token.Position{File: "missing.c", Line: 5, Column: 2},
		Message: "bad token",
	}
	var buf bytes.Buffer
	r.Report(&buf, err)
	out := buf.String()

	if !strings.Contains(out, "lex error: bad token") {
		t.Errorf("missing header: %s", out)
	}
	if !strings.Contains(out, "--> missing.c:5:2") {
		t.Errorf("missing pointer line: %s", out)
	}
	if strings.Contains(out, "^") {
		t.Errorf("shouldn't print caret without source: %s", out)
	}
}

func TestReporterInvalidPosition(t *testing.T) {
	// A semantic-pass error without a position should still render cleanly.
	r := NewReporter()
	err := &Error{Phase: PhaseSem, Message: "no position"}
	var buf bytes.Buffer
	r.Report(&buf, err)
	out := buf.String()
	if !strings.Contains(out, "sem error: no position") {
		t.Errorf("missing message: %s", out)
	}
	if strings.Contains(out, "-->") {
		t.Errorf("shouldn't print location for invalid pos: %s", out)
	}
}

func TestReporterHint(t *testing.T) {
	r := NewReporter()
	src := []byte("x\n")
	r.AddSource("h.c", src)
	err := &Error{
		Phase:   PhaseSem,
		Pos:     token.Position{File: "h.c", Line: 1, Column: 1},
		Message: "undeclared identifier \"foo\"",
		Hint:    "did you mean \"food\"?",
	}
	var buf bytes.Buffer
	r.Report(&buf, err)
	out := buf.String()
	if !strings.Contains(out, "hint: did you mean") {
		t.Errorf("missing hint: %s", out)
	}
}

func TestReporterNilErr(t *testing.T) {
	r := NewReporter()
	var buf bytes.Buffer
	r.Report(&buf, nil)
	if buf.Len() != 0 {
		t.Errorf("expected empty output for nil err, got %q", buf.String())
	}
}

func TestExtractLineOutOfRange(t *testing.T) {
	src := []byte("a\nb\nc\n")
	if got := extractLine(src, 0); got != "" {
		t.Errorf("line 0 should be empty, got %q", got)
	}
	if got := extractLine(src, 100); got != "" {
		t.Errorf("out-of-range should be empty, got %q", got)
	}
	if got := extractLine(src, 2); got != "b" {
		t.Errorf("line 2: got %q, want \"b\"", got)
	}
}

func TestExtractLineCRLF(t *testing.T) {
	src := []byte("hello\r\nworld\r\n")
	if got := extractLine(src, 1); got != "hello" {
		t.Errorf("CRLF strip: got %q, want \"hello\"", got)
	}
}
