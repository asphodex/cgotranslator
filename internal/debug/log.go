// Package debug holds the project-wide slog logger used for tracing front-end
// and translator pipelines. It is silent by default; the CLI flips it on via
// SetLevel when -debug is passed.
//
// Usage from a package:
//
//	debug.Parser().Debug("advance", "from", p.cur.Type, "to", p.peek.Type)
//
// The per-phase helpers (Lexer, Parser, Translate, Codegen) just attach a
// "phase" attribute so log lines stay grep-friendly.
package debug

import (
	"io"
	"log/slog"
	"os"
	"sync/atomic"
)

// levelVar holds the currently active slog level. atomic so SetLevel can be
// called from anywhere (typically just once, in main()) without locking.
var levelVar = new(slog.LevelVar)

// loggers is built once SetLevel/Init has installed a handler; reads are
// atomic so we don't have to lock on the hot path.
type loggers struct {
	root    *slog.Logger
	lexer   *slog.Logger
	parser  *slog.Logger
	trans   *slog.Logger
	codegen *slog.Logger
}

var current atomic.Pointer[loggers]

func init() {
	// Default: discard everything until the CLI installs a real handler.
	levelVar.Set(slog.LevelInfo + 4) // above any level we use; effectively off
	install(io.Discard)
}

// SetLevel routes log lines at or above lvl to os.Stderr. Calling this with
// slog.LevelDebug enables the verbose tracing.
func SetLevel(lvl slog.Level) {
	levelVar.Set(lvl)
	install(os.Stderr)
}

// SetWriter is an escape hatch for tests that want to capture log output.
func SetWriter(w io.Writer) { install(w) }

func install(w io.Writer) {
	h := slog.NewTextHandler(w, &slog.HandlerOptions{Level: levelVar})
	root := slog.New(h)
	current.Store(&loggers{
		root:    root,
		lexer:   root.With("phase", "lex"),
		parser:  root.With("phase", "parse"),
		trans:   root.With("phase", "translate"),
		codegen: root.With("phase", "codegen"),
	})
}

// Root returns the unscoped logger. Prefer the per-phase helpers below.
func Root() *slog.Logger { return current.Load().root }

// Lexer returns the logger scoped to phase=lex.
func Lexer() *slog.Logger { return current.Load().lexer }

// Parser returns the logger scoped to phase=parse.
func Parser() *slog.Logger { return current.Load().parser }

// Translate returns the logger scoped to phase=translate.
func Translate() *slog.Logger { return current.Load().trans }

// Codegen returns the logger scoped to phase=codegen.
func Codegen() *slog.Logger { return current.Load().codegen }

// Enabled reports whether a debug-level log line would be emitted. Use this to
// guard expensive formatting that you'd otherwise compute up front.
func Enabled() bool { return levelVar.Level() <= slog.LevelDebug }
