package errors

import (
	"fmt"
	"strings"

	"cgotranslator/internal/token"
)

type Phase string

const (
	PhaseLex   Phase = "lex"
	PhaseParse Phase = "parse"
	PhaseSem   Phase = "sem"
	PhaseTrans Phase = "translate"
	PhaseGen   Phase = "codegen"
)

type Error struct {
	Phase   Phase
	Pos     token.Position
	Message string
	Hint    string
}

func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s error", e.Phase)
	if e.Pos.IsValid() {
		fmt.Fprintf(&b, " at %s", e.Pos)
	}
	fmt.Fprintf(&b, ": %s", e.Message)
	if e.Hint != "" {
		fmt.Fprintf(&b, " (hint: %s)", e.Hint)
	}
	return b.String()
}

func New(phase Phase, pos token.Position, format string, args ...any) *Error {
	return &Error{Phase: phase, Pos: pos, Message: fmt.Sprintf(format, args...)}
}

// List collects multiple errors so the front-end can keep going past the first
// one. Implements the error interface.
type List struct {
	Errs []*Error
}

func (l *List) Add(e *Error) { l.Errs = append(l.Errs, e) }

func (l *List) Err() error {
	if l == nil || len(l.Errs) == 0 {
		return nil
	}
	return l
}

func (l *List) Error() string {
	switch len(l.Errs) {
	case 0:
		return "no errors"
	case 1:
		return l.Errs[0].Error()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d errors:", len(l.Errs))
	for _, e := range l.Errs {
		b.WriteString("\n  ")
		b.WriteString(e.Error())
	}
	return b.String()
}
