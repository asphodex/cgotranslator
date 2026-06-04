// Package cparser parses the C subset into a cast.File. The parser is a
// hand-rolled recursive descent with a Pratt operator-precedence climb for
// expressions, mirroring goparser's shape. It maintains a small set of
// typedef names so it can recognise `Foo` at statement position as a type
// rather than an identifier.
package cparser

import (
	"ctranslator/internal/ast/cast"
	"ctranslator/internal/debug"
	"ctranslator/internal/errors"
	"ctranslator/internal/lexer"
	"ctranslator/internal/lexer/clexer"
	"ctranslator/internal/token"
)

type Parser struct {
	lex     lexer.Lexer
	cur     token.Token
	peek    token.Token
	curErr  error
	peekErr error
	errs    errors.List

	// typedefs holds names that should be treated as type specifiers when
	// they appear at the start of a declaration. Populated by `typedef`
	// definitions seen earlier in the file plus a small set of built-ins.
	typedefs map[string]bool
}

func NewFromBytes(src []byte, name string) *Parser {
	return New(clexer.New(src, name))
}

func New(l lexer.Lexer) *Parser {
	p := &Parser{lex: l, typedefs: defaultTypedefs()}
	p.advance()
	p.advance()
	return p
}

// defaultTypedefs are identifiers that always start a type, not an expression.
// Strictly speaking `int` and friends are keywords in C, but our lexer leaves
// them as IDENT to keep the keyword table small.
func defaultTypedefs() map[string]bool {
	return map[string]bool{
		"int":      true,
		"char":     true,
		"short":    true,
		"long":     true,
		"signed":   true,
		"unsigned": true,
		"float":    true,
		"double":   true,
		"bool":     true,
		"_Bool":    true,
		"size_t":   true,
		"ssize_t":  true,
		"int8_t":   true,
		"int16_t":  true,
		"int32_t":  true,
		"int64_t":  true,
		"uint8_t":  true,
		"uint16_t": true,
		"uint32_t": true,
		"uint64_t": true,
	}
}

func (p *Parser) advance() {
	p.cur, p.curErr = p.peek, p.peekErr
	if p.curErr != nil {
		p.errs.Add(asLexError(p.curErr))
	}
	p.peek, p.peekErr = p.lex.Next()
	if debug.Enabled() {
		debug.Parser().Debug("advance",
			"cur", p.cur.Type, "lex", p.cur.Lexeme, "pos", p.cur.Pos,
			"peek", p.peek.Type, "peekLex", p.peek.Lexeme)
	}
}

func asLexError(err error) *errors.Error {
	if e, ok := err.(*errors.Error); ok {
		return e
	}
	return &errors.Error{Phase: errors.PhaseLex, Message: err.Error()}
}

func (p *Parser) expect(tt token.TokenType) token.Token {
	if p.cur.Type != tt {
		p.errorf(p.cur.Pos, "expected %s, got %s", tt, p.cur.Type)
		debug.Parser().Debug("expect-fail", "want", tt, "got", p.cur.Type, "pos", p.cur.Pos)
		return p.cur
	}
	t := p.cur
	p.advance()
	return t
}

func (p *Parser) accept(tt token.TokenType) bool {
	if p.cur.Type == tt {
		p.advance()
		return true
	}
	return false
}

func (p *Parser) errorf(pos token.Position, format string, args ...any) {
	p.errs.Add(errors.New(errors.PhaseParse, pos, format, args...))
}

func (p *Parser) Errors() error { return p.errs.Err() }

// synchronize advances past obviously bad tokens until the next semicolon or
// closing brace, so a single parse miss doesn't cascade into a flood.
func (p *Parser) synchronize() {
	for p.cur.Type != token.EOF {
		if p.accept(token.SEMICOLON) {
			return
		}
		if p.cur.Type == token.RBRACE {
			return
		}
		p.advance()
	}
}

// === entry =================================================================

func (p *Parser) ParseFile() (*cast.File, error) {
	debug.Parser().Debug("ParseFile start", "file", p.cur.Pos.File)
	file := &cast.File{Position: p.cur.Pos}
	for p.cur.Type != token.EOF {
		if p.accept(token.SEMICOLON) {
			// stray top-level semicolons (some headers do this)
			continue
		}
		d := p.parseTopLevelDecl()
		if d != nil {
			file.Decls = append(file.Decls, d...)
		}
	}
	debug.Parser().Debug("ParseFile done", "decls", len(file.Decls), "errors", len(p.errs.Errs))
	return file, p.errs.Err()
}

// isTypeSpecStart reports whether the current token can begin a declaration
// specifier list (storage class, type qualifier, or type specifier).
func (p *Parser) isTypeSpecStart() bool {
	switch p.cur.Type {
	case token.VOID, token.STRUCT, token.CONST, token.STATIC, token.EXTERN, token.TYPEDEF, token.UNION, token.ENUM:
		return true
	case token.IDENT:
		return p.typedefs[p.cur.Lexeme]
	}
	return false
}
