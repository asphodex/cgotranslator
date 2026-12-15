package goparser

import (
	"cgotranslator/internal/ast/goast"
	"cgotranslator/internal/token"
)

func (p *Parser) parseTopLevelDecl() goast.Decl {
	switch p.cur.Type {
	case token.FUNC:
		return p.parseFuncDecl()
	case token.VAR, token.CONST, token.TYPE:
		return p.parseGenDecl(p.cur.Type)
	}
	p.errorf(p.cur.Pos, "expected top-level declaration, got %s", p.cur.Type)
	// Synchronization may stop immediately at a statement or closing brace.
	p.advance()
	p.synchronize()
	return nil
}

// parseFuncDecl parses `func Name(params) result { body }`. We do not support
// receivers (methods) in the subset.
func (p *Parser) parseFuncDecl() *goast.FuncDecl {
	pos := p.cur.Pos
	p.expect(token.FUNC)
	name := p.expect(token.IDENT)
	fn := &goast.FuncDecl{Position: pos, Name: name.Lexeme}

	fn.Params = p.parseParameterList()
	fn.Results = p.parseResultList()

	if p.cur.Type == token.LBRACE {
		fn.Body = p.parseBlock()
	}
	return fn
}

// parseParameterList reads `(p1 T1, p2 T2)`. Both `(int, int)` and
// `(a, b int)` forms are supported. Variadic / blank-name params are not.
func (p *Parser) parseParameterList() []*goast.Field {
	p.expect(token.LPAREN)
	var fields []*goast.Field

	if p.cur.Type == token.RPAREN {
		p.advance()
		return fields
	}

	// Parse a sequence of "names? type" groups separated by commas. We try the
	// "named" form first: collect a comma-separated list of identifiers, and
	// if the next token starts a type, treat them all as names of that type.
	// Otherwise fall back to "type only" for each comma-separated entry.
	groups := p.parseFieldGroups(true /*allowNames*/)
	fields = append(fields, groups...)
	p.expect(token.RPAREN)
	return fields
}

// parseResultList parses an optional return spec.
func (p *Parser) parseResultList() []*goast.Field {
	switch p.cur.Type {
	case token.LBRACE, token.SEMICOLON, token.EOF:
		return nil
	}
	if p.cur.Type == token.LPAREN {
		p.expect(token.LPAREN)
		if p.cur.Type == token.RPAREN {
			p.advance()
			return nil
		}
		groups := p.parseFieldGroups(true)
		p.expect(token.RPAREN)
		return groups
	}
	// Bare type — single unnamed return.
	t := p.parseType()
	return []*goast.Field{{Position: t.Pos(), Type: t}}
}

// parseFieldGroups handles comma-separated `[names...] Type` groups, used
// for both parameter lists and struct field lists.
func (p *Parser) parseFieldGroups(allowNames bool) []*goast.Field {
	var out []*goast.Field
	for {
		startPos := p.cur.Pos
		// Speculatively read identifiers until a comma/non-ident; if the next
		// non-comma token starts a type we treat them as names, otherwise the
		// first identifier was actually the type.
		names := []string{}
		for allowNames && p.cur.Type == token.IDENT && (p.peek.Type == token.COMMA || isTypeStart(p.peek.Type)) {
			// Heuristic: if the peek is COMMA, we don't yet know if it's
			// "names then type" or "types then types". To keep this simple we
			// accept the named form whenever we can.
			names = append(names, p.cur.Lexeme)
			p.advance()
			if p.cur.Type == token.COMMA && p.peek.Type == token.IDENT {
				p.advance()
				continue
			}
			break
		}

		var typ goast.Expr
		if len(names) > 0 {
			typ = p.parseType()
		} else {
			typ = p.parseType()
		}
		out = append(out, &goast.Field{Position: startPos, Names: names, Type: typ})

		if !p.accept(token.COMMA) {
			break
		}
	}
	return out
}

// isTypeStart says whether tt could be the first token of a type expression.
// Used by the parameter-name heuristic.
func isTypeStart(tt token.TokenType) bool {
	switch tt {
	case token.IDENT, token.LBRACK, token.STRUCT, token.STAR, token.LPAREN:
		return true
	}
	return false
}

// parseGenDecl handles `var/const/type` with optional parenthesised group.
func (p *Parser) parseGenDecl(kw token.TokenType) *goast.GenDecl {
	pos := p.cur.Pos
	p.expect(kw)
	g := &goast.GenDecl{Position: pos, Tok: kw}
	if p.accept(token.LPAREN) {
		for p.cur.Type != token.RPAREN && p.cur.Type != token.EOF {
			if p.cur.Type == token.SEMICOLON {
				p.advance()
				continue
			}
			g.Specs = append(g.Specs, p.parseSpec(kw))
			p.expectSemi()
		}
		p.expect(token.RPAREN)
		return g
	}
	g.Specs = append(g.Specs, p.parseSpec(kw))
	return g
}

func (p *Parser) parseSpec(kw token.TokenType) goast.Spec {
	if kw == token.TYPE {
		return p.parseTypeSpec()
	}
	return p.parseValueSpec()
}

// parseValueSpec covers `var/const  name1, name2 [Type] [= e1, e2]`.
func (p *Parser) parseValueSpec() *goast.ValueSpec {
	pos := p.cur.Pos
	v := &goast.ValueSpec{Position: pos}
	v.Names = append(v.Names, p.expect(token.IDENT).Lexeme)
	for p.accept(token.COMMA) {
		v.Names = append(v.Names, p.expect(token.IDENT).Lexeme)
	}
	// Optional type.
	if p.cur.Type != token.ASSIGN && p.cur.Type != token.SEMICOLON &&
		p.cur.Type != token.RPAREN && p.cur.Type != token.EOF {
		v.Type = p.parseType()
	}
	if p.accept(token.ASSIGN) {
		v.Values = append(v.Values, p.parseExpr())
		for p.accept(token.COMMA) {
			v.Values = append(v.Values, p.parseExpr())
		}
	}
	return v
}

func (p *Parser) parseTypeSpec() *goast.TypeSpec {
	pos := p.cur.Pos
	name := p.expect(token.IDENT)
	// The optional `=` (alias declaration) is not in the subset; ignore for now.
	t := p.parseType()
	return &goast.TypeSpec{Position: pos, Name: name.Lexeme, Type: t}
}

// === type expressions ======================================================

func (p *Parser) parseType() goast.Expr {
	switch p.cur.Type {
	case token.IDENT:
		// Named type, possibly qualified (pkg.Type).
		ident := &goast.Ident{Position: p.cur.Pos, Name: p.cur.Lexeme}
		p.advance()
		if p.accept(token.DOT) {
			sel := p.expect(token.IDENT)
			return &goast.SelectorExpr{Position: ident.Position, X: ident, Sel: sel.Lexeme}
		}
		return ident
	case token.LBRACK:
		return p.parseArrayType()
	case token.STRUCT:
		return p.parseStructType()
	}
	p.errorf(p.cur.Pos, "expected type, got %s", p.cur.Type)
	bad := p.cur
	p.advance()
	return &goast.Ident{Position: bad.Pos, Name: "<bad>"}
}

func (p *Parser) parseArrayType() *goast.ArrayType {
	pos := p.cur.Pos
	p.expect(token.LBRACK)
	var length goast.Expr
	if p.cur.Type != token.RBRACK {
		length = p.parseExpr()
	}
	p.expect(token.RBRACK)
	elem := p.parseType()
	return &goast.ArrayType{Position: pos, Len: length, Elem: elem}
}

func (p *Parser) parseStructType() *goast.StructType {
	pos := p.cur.Pos
	p.expect(token.STRUCT)
	p.expect(token.LBRACE)
	var fields []*goast.Field
	for p.cur.Type != token.RBRACE && p.cur.Type != token.EOF {
		if p.cur.Type == token.SEMICOLON {
			p.advance()
			continue
		}
		// "names Type" — use the named-only form (anonymous fields not in subset).
		fpos := p.cur.Pos
		names := []string{p.expect(token.IDENT).Lexeme}
		for p.accept(token.COMMA) {
			names = append(names, p.expect(token.IDENT).Lexeme)
		}
		ft := p.parseType()
		fields = append(fields, &goast.Field{Position: fpos, Names: names, Type: ft})
		p.expectSemi()
	}
	p.expect(token.RBRACE)
	return &goast.StructType{Position: pos, Fields: fields}
}
