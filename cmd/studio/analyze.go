package main

import (
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"time"

	"cgotranslator/internal/ast/cast"
	"cgotranslator/internal/ast/goast"
	"cgotranslator/internal/codegen/cgen"
	"cgotranslator/internal/codegen/gogen"
	"cgotranslator/internal/debug"
	issues "cgotranslator/internal/errors"
	"cgotranslator/internal/ir"
	"cgotranslator/internal/lexer"
	"cgotranslator/internal/lexer/clexer"
	"cgotranslator/internal/lexer/golexer"
	"cgotranslator/internal/parser/cparser"
	"cgotranslator/internal/parser/goparser"
	"cgotranslator/internal/semantic"
	"cgotranslator/internal/token"
	"cgotranslator/internal/translate/ctoir"
	"cgotranslator/internal/translate/gotoir"
)

type request struct {
	Source, Name, From, To string
	NoSem                  bool
}
type result struct {
	Tokens                     []lexeme
	AST, IR                    []node
	ASTDump, IRDump, Log, Code string
	Errors                     []*issues.Error
	Millis                     float64
}
type lexeme struct {
	Kind, Text   string
	Line, Column int
}
type recorder struct {
	lexer.Lexer
	tokens []lexeme
}

func (l *recorder) Next() (token.Token, error) {
	t, err := l.Lexer.Next()
	if t.Type != token.EOF {
		l.tokens = append(l.tokens, lexeme{t.Type.String(), t.Lexeme, t.Pos.Line, t.Pos.Column})
	}
	return t, err
}

// Keep verbose traces and indented dumps bounded on deeply nested input.
type cappedText struct{ b strings.Builder }

func (w *cappedText) Write(p []byte) (int, error) {
	const limit = 2 << 20
	if left := limit - w.b.Len(); left >= 0 {
		if len(p) > left {
			w.b.Write(p[:left])
			w.b.WriteString("\n… Вывод ограничен 2 МиБ\n")
		} else {
			w.b.Write(p)
		}
	}
	return len(p), nil
}

func analyze(in request) (out result) {
	start := time.Now()
	var logs, astDump, irDump cappedText
	debug.SetLevel(slog.LevelDebug)
	debug.SetWriter(&logs)
	defer debug.SetWriter(io.Discard)
	l := &recorder{}
	src := []byte(in.Source)
	var prog *ir.Program
	var err error
	debug.Root().Debug("Начало трансляции", "from", in.From, "to", in.To, "semantic", !in.NoSem)
	if in.From == "c" {
		l.Lexer = clexer.New(src, in.Name)
		var file *cast.File
		file, err = cparser.New(l).ParseFile()
		if err == nil {
			out.AST = tree(file)
			cast.Dump(&astDump, file)
			prog, err = ctoir.Translate(file)
		}
	} else {
		l.Lexer = golexer.New(src, in.Name)
		var file *goast.File
		file, err = goparser.New(l).ParseFile()
		debug.Parser().Debug("Разбор Go", "tokens", len(l.tokens), "error", err)
		if err == nil {
			out.AST = tree(file)
			goast.Dump(&astDump, file)
			prog, err = gotoir.Translate(file)
			debug.Translate().Debug("Построение IR", "astNodes", len(out.AST), "error", err)
		}
	}
	out.Tokens = l.tokens
	out.ASTDump = astDump.b.String()
	if err == nil {
		if !in.NoSem {
			err = semantic.Analyze(prog)
		}
		out.IR = tree(prog)
		ir.Dump(&irDump, prog)
		out.IRDump = irDump.b.String()
	}
	if err == nil {
		var code strings.Builder
		generate := gogen.Generate
		if in.To == "c" {
			generate = cgen.Generate
		}
		err = generate(&code, prog)
		debug.Codegen().Debug("Генерация кода", "bytes", code.Len(), "error", err)
		if err == nil {
			out.Code = code.String()
		}
	}
	switch e := err.(type) {
	case nil:
	case *issues.List:
		out.Errors = e.Errs
	case *issues.Error:
		out.Errors = []*issues.Error{e}
	default:
		out.Errors = []*issues.Error{issues.New(issues.PhaseGen, token.Position{}, "%s", err)}
	}
	out.Log = logs.b.String()
	out.Millis = float64(time.Since(start).Microseconds()) / 1000
	return
}

type positioned interface{ Pos() token.Position }
type node struct {
	Parent, Line, Column int
	Kind, Role           string
	Props                map[string]string `json:",omitempty"`
}

// The three trees share Pos() but have different field sets. Follow only
// syntactic children, never IR symbol links back to a declaration. Flat
// preorder also gives the viewer a stable order for stepping through nodes.
func tree(root positioned) []node {
	var nodes []node
	var visit func(positioned, int, string)
	visit = func(p positioned, parent int, role string) {
		v := reflect.ValueOf(p).Elem()
		pos := p.Pos()
		props := map[string]string{}
		index := len(nodes)
		nodes = append(nodes, node{parent, pos.Line, pos.Column, v.Type().Name(), role, props})
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			key := v.Type().Field(i).Name
			if key == "Position" || key == "Sym" || key == "Decoded" {
				continue
			}
			if (f.Kind() == reflect.Interface || f.Kind() == reflect.Pointer) && f.IsNil() {
				continue
			}
			if child, ok := f.Interface().(positioned); ok {
				visit(child, index, key)
			} else if f.Kind() == reflect.Slice {
				if f.Len() == 0 {
					continue
				}
				if _, ok := f.Index(0).Interface().(positioned); ok {
					for j := 0; j < f.Len(); j++ {
						visit(f.Index(j).Interface().(positioned), index, fmt.Sprintf("%s[%d]", key, j))
					}
				} else {
					props[key] = fmt.Sprint(f.Interface())
				}
			} else if f.Kind() != reflect.Bool || f.Bool() || key == "Inc" {
				props[key] = fmt.Sprint(f.Interface())
			}
		}
	}
	visit(root, -1, "")
	return nodes
}
