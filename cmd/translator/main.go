package main

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"

	"cgotranslator/internal/ast/cast"
	"cgotranslator/internal/ast/goast"
	"cgotranslator/internal/codegen/cgen"
	"cgotranslator/internal/codegen/gogen"
	"cgotranslator/internal/debug"
	terrors "cgotranslator/internal/errors"
	"cgotranslator/internal/ir"
	"cgotranslator/internal/parser/cparser"
	"cgotranslator/internal/parser/goparser"
	"cgotranslator/internal/semantic"
	"cgotranslator/internal/translate/ctoir"
	"cgotranslator/internal/translate/gotoir"
)

// Stage-1 driver: all four directions (go→c, c→go, go→go, c→c) work through
// the common IR. -dump-ir / -dump-ast / -debug help when something misfires.
func main() {
	var (
		from     = flag.String("from", "", "source language: c | go")
		to       = flag.String("to", "", "target language: c | go (omit to just dump)")
		out      = flag.String("o", "", "output file (default stdout)")
		dumpIR   = flag.Bool("dump-ir", false, "print IR tree instead of generating code")
		dumpAST  = flag.Bool("dump-ast", false, "print source-language AST tree (Go or C) and exit")
		debugLog = flag.Bool("debug", false, "stream debug logs (lex/parse/translate) to stderr")
		noSem    = flag.Bool("no-sem", false, "skip the semantic pass (useful when debugging the translator)")
	)
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: translator -from {c|go} [-to {c|go}] [-o out] [-dump-ast|-dump-ir] [-debug] file")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *debugLog {
		debug.SetLevel(slog.LevelDebug)
	}

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	input := flag.Arg(0)

	if *from == "" {
		switch {
		case hasSuffix(input, ".go"):
			*from = "go"
		case hasSuffix(input, ".c"), hasSuffix(input, ".h"):
			*from = "c"
		default:
			fmt.Fprintln(os.Stderr, "error: cannot infer source language; pass -from")
			os.Exit(2)
		}
	}

	src, err := os.ReadFile(input)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	reporter := terrors.NewReporter()
	reporter.AddSource(input, src)
	report := func(err error) {
		if err != nil {
			reporter.Report(os.Stderr, err)
		}
	}

	w := io.Writer(os.Stdout)
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		defer f.Close()
		w = f
	}

	// -dump-ast stops before translating to IR, so we can inspect a parsed
	// front-end tree in isolation. Useful when bringing up a new front-end.
	if *dumpAST {
		switch *from {
		case "go":
			file, err := parseGo(src, input)
			if err != nil {
				report(err)
				os.Exit(1)
			}
			goast.Dump(w, file)
		case "c":
			file, err := parseC(src, input)
			if err != nil {
				report(err)
				os.Exit(1)
			}
			cast.Dump(w, file)
		default:
			fmt.Fprintln(os.Stderr, "error: -from must be 'c' or 'go'")
			os.Exit(2)
		}
		return
	}

	var prog *ir.Program
	switch *from {
	case "go":
		prog, err = pipelineGoToIR(src, input)
	case "c":
		prog, err = pipelineCToIR(src, input)
	default:
		fmt.Fprintln(os.Stderr, "error: -from must be 'c' or 'go'")
		os.Exit(2)
	}
	if err != nil {
		report(err)
		os.Exit(1)
	}

	if !*noSem {
		if err := semantic.Analyze(prog); err != nil {
			report(err)
			os.Exit(1)
		}
	}

	if *dumpIR || *to == "" {
		ir.Dump(w, prog)
		return
	}

	switch *to {
	case "c":
		if err := cgen.Generate(w, prog); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	case "go":
		if err := gogen.Generate(w, prog); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "error: -to must be 'c' or 'go'")
		os.Exit(2)
	}
}

func parseC(src []byte, name string) (*cast.File, error) {
	p := cparser.NewFromBytes(src, name)
	return p.ParseFile()
}

func parseGo(src []byte, name string) (*goast.File, error) {
	p := goparser.NewFromBytes(src, name)
	return p.ParseFile()
}

func pipelineGoToIR(src []byte, name string) (*ir.Program, error) {
	file, err := parseGo(src, name)
	if err != nil {
		return nil, err
	}
	return gotoir.Translate(file)
}

func pipelineCToIR(src []byte, name string) (*ir.Program, error) {
	file, err := parseC(src, name)
	if err != nil {
		return nil, err
	}
	return ctoir.Translate(file)
}

func hasSuffix(s, suf string) bool {
	return len(s) >= len(suf) && s[len(s)-len(suf):] == suf
}
