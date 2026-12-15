package goparser

import (
	"cgotranslator/internal/ast/goast"
	"cgotranslator/internal/errors"
	"cgotranslator/internal/lexer"
	"cgotranslator/internal/lexer/golexer"
	"cgotranslator/internal/token"
)

// Parser is a recursive-descent parser for the Go subset, with Pratt-style
// precedence climbing for binary expressions. It keeps a one-token lookahead
// (cur, peek) so we can disambiguate productions that differ on a single
// token (e.g. `[N]T` vs. `[N]T{...}`).
//
// Errors are accumulated in `errs` and parsing tries to recover at the next
// statement / declaration boundary instead of aborting on the first miss.
type Parser struct {
	lex     lexer.Lexer
	cur     token.Token
	peek    token.Token
	errs    errors.List
	curErr  error
	peekErr error

	// noComposite disables the trailing `{...}` of a composite literal. We
	// flip it on while parsing the header expression of `if`/`for`/`switch`,
	// because the brace would otherwise eat the body.
	noComposite bool
}

// NewFromBytes is the convenience constructor used by callers that already
// have the source in memory.
func NewFromBytes(src []byte, name string) *Parser {
	return New(golexer.New(src, name))
}

func New(l lexer.Lexer) *Parser {
	p := &Parser{lex: l}
	p.advance() // populate peek
	p.advance() // populate cur
	return p
}

func (p *Parser) advance() {
	p.cur, p.curErr = p.peek, p.peekErr
	if p.curErr != nil {
		p.errs.Add(asLexError(p.curErr))
	}
	p.peek, p.peekErr = p.lex.Next()
}

func asLexError(err error) *errors.Error {
	if e, ok := err.(*errors.Error); ok {
		return e
	}
	return &errors.Error{Phase: errors.PhaseLex, Message: err.Error()}
}

// expect consumes a token of the expected type or records an error and
// returns the (still unconsumed) current token.
func (p *Parser) expect(tt token.TokenType) token.Token {
	if p.cur.Type != tt {
		p.errorf(p.cur.Pos, "expected %s, got %s", tt, p.cur.Type)
		return p.cur
	}
	t := p.cur
	p.advance()
	return t
}

// accept consumes the token if it matches, returning whether it did.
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

// Errors returns the accumulated error list (nil if empty).
func (p *Parser) Errors() error { return p.errs.Err() }

// === entry point ===========================================================

// ParseFile is the only public driver. It returns the AST even if errors are
// present so callers can still inspect partial results.
func (p *Parser) ParseFile() (*goast.File, error) {
	file := &goast.File{Position: p.cur.Pos}

	// Allow stray leading semicolons (an artefact of ASI on a blank file).
	for p.cur.Type == token.SEMICOLON {
		p.advance()
	}

	if p.cur.Type != token.PACKAGE {
		p.errorf(p.cur.Pos, "expected 'package' at start of file")
	} else {
		p.advance()
		name := p.expect(token.IDENT)
		file.Package = name.Lexeme
		p.expectSemi()
	}

	// Imports (zero or more `import` decls, each optionally a parenthesised group).
	for p.cur.Type == token.IMPORT {
		p.parseImportDecl(file)
	}

	// Top-level declarations.
	for p.cur.Type != token.EOF {
		if p.cur.Type == token.SEMICOLON {
			p.advance()
			continue
		}
		decl := p.parseTopLevelDecl()
		if decl != nil {
			file.Decls = append(file.Decls, decl)
		}
		// Each top-level decl is followed by a semicolon (ASI inserts it).
		p.expectSemi()
	}

	return file, p.errs.Err()
}

// expectSemi accepts either an explicit `;` or the synthetic SEMI inserted by
// ASI. A closing `)` or `}` immediately after a decl also terminates it.
func (p *Parser) expectSemi() {
	switch p.cur.Type {
	case token.SEMICOLON:
		p.advance()
	case token.RPAREN, token.RBRACE, token.EOF:
		// implicit terminator, do nothing
	default:
		p.errorf(p.cur.Pos, "expected ';', got %s", p.cur.Type)
		p.synchronize()
	}
}

// synchronize discards tokens until a likely statement boundary so one bad
// line doesn't cascade into a forest of follow-on errors.
func (p *Parser) synchronize() {
	for p.cur.Type != token.EOF {
		if p.cur.Type == token.SEMICOLON {
			p.advance()
			return
		}
		switch p.cur.Type {
		case token.RBRACE, token.FUNC, token.VAR, token.CONST, token.TYPE,
			token.IF, token.FOR, token.RETURN, token.BREAK, token.CONTINUE:
			return
		}
		p.advance()
	}
}

// parseImportDecl handles both `import "x"` and `import ( ... )` forms.
func (p *Parser) parseImportDecl(file *goast.File) {
	p.expect(token.IMPORT)
	if p.accept(token.LPAREN) {
		for p.cur.Type != token.RPAREN && p.cur.Type != token.EOF {
			if p.cur.Type == token.SEMICOLON {
				p.advance()
				continue
			}
			before := p.cur
			file.Imports = append(file.Imports, p.parseImportSpec())
			p.expectSemi()
			if p.cur.Pos == before.Pos && p.cur.Type == before.Type {
				p.advance()
			}
		}
		p.expect(token.RPAREN)
	} else {
		file.Imports = append(file.Imports, p.parseImportSpec())
	}
	p.expectSemi()
}

func (p *Parser) parseImportSpec() *goast.ImportSpec {
	spec := &goast.ImportSpec{Position: p.cur.Pos}
	// optional alias
	if p.cur.Type == token.IDENT {
		spec.Name = p.cur.Lexeme
		p.advance()
	} else if p.cur.Type == token.DOT {
		spec.Name = "."
		p.advance()
	}
	if p.cur.Type != token.STRING && p.cur.Type != token.RAW_STRING {
		p.errorf(p.cur.Pos, "expected import path string")
		return spec
	}
	if v, ok := p.cur.Value.(string); ok {
		spec.Path = v
	} else {
		spec.Path = p.cur.Lexeme
	}
	p.advance()
	return spec
}
