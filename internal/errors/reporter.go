package errors

import (
	"bytes"
	"fmt"
	"io"
	"strings"
)

// Reporter renders an errors.List as rustc/clang-style diagnostics with the
// source line excerpted and a caret pointing at the column. Sources are
// looked up by file name, so callers register each translation unit before
// printing.
//
// Usage:
//
//	r := errors.NewReporter()
//	r.AddSource(name, src)
//	r.Report(w, err)
type Reporter struct {
	sources map[string][]byte
}

func NewReporter() *Reporter {
	return &Reporter{sources: map[string][]byte{}}
}

// AddSource registers a file's contents for lookup. Calling it twice with the
// same name replaces the previous registration.
func (r *Reporter) AddSource(name string, src []byte) {
	r.sources[name] = src
}

// Report writes a human-friendly diagnostic for err. If err is an *Error or
// *List the reporter expands each entry with its source excerpt; any other
// error type falls back to a single-line plain print.
func (r *Reporter) Report(w io.Writer, err error) {
	switch e := err.(type) {
	case nil:
		return
	case *Error:
		r.reportOne(w, e)
	case *List:
		if e == nil || len(e.Errs) == 0 {
			return
		}
		if len(e.Errs) > 1 {
			fmt.Fprintf(w, "%d errors:\n\n", len(e.Errs))
		}
		for i, single := range e.Errs {
			if i > 0 {
				fmt.Fprintln(w)
			}
			r.reportOne(w, single)
		}
	default:
		fmt.Fprintln(w, err.Error())
	}
}

func (r *Reporter) reportOne(w io.Writer, e *Error) {
	header := fmt.Sprintf("%s error: %s", e.Phase, e.Message)
	fmt.Fprintln(w, header)

	if !e.Pos.IsValid() {
		// No position — just the message + optional hint.
		if e.Hint != "" {
			fmt.Fprintf(w, "   = hint: %s\n", e.Hint)
		}
		return
	}

	fmt.Fprintf(w, "  --> %s\n", e.Pos)

	src, ok := r.sources[e.Pos.File]
	if !ok {
		// Without source we can still print the location pointer alone.
		if e.Hint != "" {
			fmt.Fprintf(w, "   = hint: %s\n", e.Hint)
		}
		return
	}
	line := extractLine(src, e.Pos.Line)
	lineHeader := fmt.Sprintf("%d", e.Pos.Line)
	pad := strings.Repeat(" ", len(lineHeader))
	fmt.Fprintf(w, "%s |\n", pad)
	fmt.Fprintf(w, "%s | %s\n", lineHeader, line)

	// Caret column. token.Position is 1-based; if it's 0/negative just point at
	// column 1.
	col := e.Pos.Column
	if col < 1 {
		col = 1
	}
	caretPad := strings.Repeat(" ", col-1)
	fmt.Fprintf(w, "%s | %s^\n", pad, caretPad)

	if e.Hint != "" {
		fmt.Fprintf(w, "%s = hint: %s\n", pad, e.Hint)
	}
}

// extractLine returns the (1-based) Nth line of src without its terminating
// newline. Out-of-range requests return "" so the reporter still produces a
// well-formed message.
func extractLine(src []byte, n int) string {
	if n < 1 {
		return ""
	}
	lines := bytes.Split(src, []byte{'\n'})
	if n > len(lines) {
		return ""
	}
	return strings.TrimRight(string(lines[n-1]), "\r")
}
