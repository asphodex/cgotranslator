package cparser

import (
	"cgotranslator/internal/ast/cast"
	"cgotranslator/internal/debug"
	"cgotranslator/internal/token"
)

// parseExpression is the public entry point. It handles assignment as the
// lowest-precedence (right-associative) operator and falls through to the
// binary-precedence climb for everything else.
func (p *Parser) parseExpression() cast.Expr {
	return p.parseAssign()
}

func (p *Parser) parseAssign() cast.Expr {
	lhs := p.parseBinary(1)
	if p.cur.Type.IsAssign() && p.cur.Type != token.DEFINE {
		op := p.cur.Type
		opPos := p.cur.Pos
		p.advance()
		rhs := p.parseAssign() // right-associative
		return &cast.AssignExpr{Position: opPos, Op: op, Lhs: lhs, Rhs: rhs}
	}
	return lhs
}

// precedence returns the binding power of a binary operator, or 0 if the
// token isn't one.
func precedence(t token.TokenType) int {
	switch t {
	case token.LOR:
		return 1
	case token.LAND:
		return 2
	case token.PIPE:
		return 3
	case token.CARET:
		return 4
	case token.AMP:
		return 5
	case token.EQ, token.NEQ:
		return 6
	case token.LT, token.LEQ, token.GT, token.GEQ:
		return 7
	case token.LSHIFT, token.RSHIFT:
		return 8
	case token.PLUS, token.MINUS:
		return 9
	case token.STAR, token.SLASH, token.PERCENT:
		return 10
	}
	return 0
}

func (p *Parser) parseBinary(minPrec int) cast.Expr {
	x := p.parseUnary()
	for {
		op := p.cur.Type
		prec := precedence(op)
		if prec < minPrec {
			return x
		}
		opPos := p.cur.Pos
		debug.Parser().Debug("binary", "op", op, "prec", prec, "minPrec", minPrec, "pos", opPos)
		p.advance()
		y := p.parseBinary(prec + 1)
		x = &cast.BinaryExpr{Position: opPos, Op: op, X: x, Y: y}
	}
}

func (p *Parser) parseUnary() cast.Expr {
	switch p.cur.Type {
	case token.PLUS, token.MINUS, token.NOT, token.TILDE, token.AMP, token.STAR, token.INC, token.DEC:
		op := p.cur.Type
		pos := p.cur.Pos
		p.advance()
		x := p.parseUnary()
		return &cast.UnaryExpr{Position: pos, Op: op, X: x, Postfix: false}
	case token.SIZEOF:
		// sizeof not part of the subset, but parse the syntax so we don't
		// stall. The translator will reject it.
		pos := p.cur.Pos
		p.advance()
		x := p.parseUnary()
		return &cast.UnaryExpr{Position: pos, Op: token.SIZEOF, X: x}
	case token.LPAREN:
		// Could be either a parenthesised expr or a cast. Decide by peeking
		// past `(` — if a type-spec starts there, it's a cast.
		if p.peekIsTypeStart() {
			return p.parseCast()
		}
	}
	return p.parsePostfix(p.parsePrimary())
}

// peekIsTypeStart reports whether the token after `(` begins a type. The
// parser has already produced p.peek for that token.
func (p *Parser) peekIsTypeStart() bool {
	switch p.peek.Type {
	case token.VOID, token.STRUCT, token.CONST:
		return true
	case token.IDENT:
		return p.typedefs[p.peek.Lexeme]
	}
	return false
}

func (p *Parser) parseCast() cast.Expr {
	pos := p.cur.Pos
	p.expect(token.LPAREN)
	typ, _ := p.parseTypeSpec()
	for p.accept(token.STAR) {
		typ.PtrLevel++
	}
	p.expect(token.RPAREN)
	inner := p.parseUnary()
	return &cast.CastExpr{Position: pos, Type: typ, X: inner}
}

func (p *Parser) parsePrimary() cast.Expr {
	switch p.cur.Type {
	case token.IDENT:
		id := &cast.Ident{Position: p.cur.Pos, Name: p.cur.Lexeme}
		p.advance()
		return id
	case token.INT, token.FLOAT, token.CHAR:
		lit := &cast.BasicLit{Position: p.cur.Pos, Kind: p.cur.Type,
			Value: p.cur.Lexeme, Decoded: p.cur.Value}
		p.advance()
		return lit
	case token.STRING:
		// Adjacent string literals concatenate in C.
		pos := p.cur.Pos
		s, _ := p.cur.Value.(string)
		raw := p.cur.Lexeme
		p.advance()
		for p.cur.Type == token.STRING {
			if v, ok := p.cur.Value.(string); ok {
				s += v
			}
			raw += p.cur.Lexeme
			p.advance()
		}
		return &cast.BasicLit{Position: pos, Kind: token.STRING, Value: raw, Decoded: s}
	case token.LPAREN:
		pos := p.cur.Pos
		p.advance()
		inner := p.parseExpression()
		p.expect(token.RPAREN)
		return &cast.ParenExpr{Position: pos, X: inner}
	}
	p.errorf(p.cur.Pos, "unexpected token %s in expression", p.cur.Type)
	bad := p.cur
	p.advance()
	return &cast.Ident{Position: bad.Pos, Name: "<bad>"}
}

// parsePostfix attaches calls, indexing, member access, and `x++` / `x--` to
// a primary expression.
func (p *Parser) parsePostfix(x cast.Expr) cast.Expr {
	for {
		switch p.cur.Type {
		case token.LPAREN:
			pos := p.cur.Pos
			p.advance()
			var args []cast.Expr
			if p.cur.Type != token.RPAREN {
				args = append(args, p.parseAssign())
				for p.accept(token.COMMA) {
					args = append(args, p.parseAssign())
				}
			}
			p.expect(token.RPAREN)
			x = &cast.CallExpr{Position: pos, Fun: x, Args: args}
		case token.LBRACK:
			pos := p.cur.Pos
			p.advance()
			idx := p.parseExpression()
			p.expect(token.RBRACK)
			x = &cast.IndexExpr{Position: pos, X: x, Index: idx}
		case token.DOT:
			pos := p.cur.Pos
			p.advance()
			sel := p.expect(token.IDENT)
			x = &cast.SelectorExpr{Position: pos, X: x, Sel: sel.Lexeme, Arrow: false}
		case token.ARROW:
			pos := p.cur.Pos
			p.advance()
			sel := p.expect(token.IDENT)
			x = &cast.SelectorExpr{Position: pos, X: x, Sel: sel.Lexeme, Arrow: true}
		case token.INC, token.DEC:
			pos := p.cur.Pos
			op := p.cur.Type
			p.advance()
			x = &cast.UnaryExpr{Position: pos, Op: op, X: x, Postfix: true}
		default:
			return x
		}
	}
}
