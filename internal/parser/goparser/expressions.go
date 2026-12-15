package goparser

import (
	"cgotranslator/internal/ast/goast"
	"cgotranslator/internal/token"
)

// parseExpr parses an expression with full operator precedence.
func (p *Parser) parseExpr() goast.Expr {
	return p.parseBinaryExpr(1)
}

// precedence returns the binding power of a binary operator, or 0 if the
// token isn't a binary operator. Mirrors the Go specification's 5 levels.
func precedence(t token.TokenType) int {
	switch t {
	case token.LOR:
		return 1
	case token.LAND:
		return 2
	case token.EQ, token.NEQ, token.LT, token.LEQ, token.GT, token.GEQ:
		return 3
	case token.PLUS, token.MINUS, token.PIPE, token.CARET:
		return 4
	case token.STAR, token.SLASH, token.PERCENT,
		token.LSHIFT, token.RSHIFT, token.AMP, token.AND_NOT:
		return 5
	}
	return 0
}

func (p *Parser) parseBinaryExpr(minPrec int) goast.Expr {
	x := p.parseUnaryExpr()
	for {
		op := p.cur.Type
		prec := precedence(op)
		if prec < minPrec {
			return x
		}
		opPos := p.cur.Pos
		p.advance()
		// Go's binary operators are left-associative.
		y := p.parseBinaryExpr(prec + 1)
		x = &goast.BinaryExpr{Position: opPos, Op: op, X: x, Y: y}
	}
}

func (p *Parser) parseUnaryExpr() goast.Expr {
	switch p.cur.Type {
	case token.PLUS, token.MINUS, token.NOT, token.CARET, token.AMP, token.STAR:
		op := p.cur.Type
		pos := p.cur.Pos
		p.advance()
		x := p.parseUnaryExpr()
		return &goast.UnaryExpr{Position: pos, Op: op, X: x}
	}
	return p.parsePrimaryExpr()
}

// parsePrimaryExpr is "atom + postfix-loop". Postfix operators are calls,
// index expressions, selectors, and (when allowed) composite-literal bodies.
func (p *Parser) parsePrimaryExpr() goast.Expr {
	x := p.parseOperand()
	for {
		switch p.cur.Type {
		case token.DOT:
			p.advance()
			sel := p.expect(token.IDENT)
			x = &goast.SelectorExpr{Position: x.Pos(), X: x, Sel: sel.Lexeme}
		case token.LBRACK:
			pos := p.cur.Pos
			p.advance()
			idx := p.parseExpr()
			p.expect(token.RBRACK)
			x = &goast.IndexExpr{Position: pos, X: x, Index: idx}
		case token.LPAREN:
			pos := p.cur.Pos
			p.advance()
			var args []goast.Expr
			if p.cur.Type != token.RPAREN {
				args = append(args, p.parseExpr())
				for p.accept(token.COMMA) {
					if p.cur.Type == token.RPAREN {
						break
					}
					args = append(args, p.parseExpr())
				}
			}
			p.expect(token.RPAREN)
			x = &goast.CallExpr{Position: pos, Fun: x, Args: args}
		case token.LBRACE:
			// Composite literal `T{...}`. Only valid when x is a type-like
			// expression and we aren't inside a control-statement header.
			if p.noComposite || !canStartCompositeLit(x) {
				return x
			}
			x = p.parseCompositeLit(x)
		default:
			return x
		}
	}
}

func canStartCompositeLit(x goast.Expr) bool {
	switch x.(type) {
	case *goast.Ident, *goast.SelectorExpr, *goast.ArrayType, *goast.StructType:
		return true
	}
	return false
}

// parseOperand handles atoms: identifiers, literals, parenthesised
// expressions, and type literals usable as the head of a composite literal.
func (p *Parser) parseOperand() goast.Expr {
	switch p.cur.Type {
	case token.IDENT:
		ident := &goast.Ident{Position: p.cur.Pos, Name: p.cur.Lexeme}
		p.advance()
		return ident
	case token.INT, token.FLOAT, token.STRING, token.RAW_STRING, token.CHAR:
		lit := &goast.BasicLit{
			Position: p.cur.Pos,
			Kind:     p.cur.Type,
			Value:    p.cur.Lexeme,
			Decoded:  p.cur.Value,
		}
		p.advance()
		return lit
	case token.LPAREN:
		pos := p.cur.Pos
		p.advance()
		// Parens disable the outer noComposite restriction: `if (T{}).x { }`
		// is rare but legal. Save/restore.
		prev := p.noComposite
		p.noComposite = false
		e := p.parseExpr()
		p.noComposite = prev
		p.expect(token.RPAREN)
		return &goast.ParenExpr{Position: pos, X: e}
	case token.LBRACK:
		// `[N]T{...}` array literal or just the array type (`var a [3]int`).
		return p.parseArrayType()
	case token.STRUCT:
		return p.parseStructType()
	case token.FUNC:
		// Anonymous functions are out of subset; produce an error placeholder.
		p.errorf(p.cur.Pos, "function literals are not supported in the subset")
		p.advance()
		return &goast.Ident{Position: p.cur.Pos, Name: "<bad>"}
	}
	p.errorf(p.cur.Pos, "unexpected token %s in expression", p.cur.Type)
	bad := p.cur
	p.advance()
	return &goast.Ident{Position: bad.Pos, Name: "<bad>"}
}

// parseCompositeLit reads `{ elt, elt, ... }` after a type expression.
// Inside the braces composite literals are again allowed regardless of the
// outer control-statement flag.
func (p *Parser) parseCompositeLit(typ goast.Expr) *goast.CompositeLit {
	pos := p.cur.Pos
	p.expect(token.LBRACE)
	prev := p.noComposite
	p.noComposite = false

	cl := &goast.CompositeLit{Position: pos, Type: typ}
	for p.cur.Type != token.RBRACE && p.cur.Type != token.EOF {
		cl.Elts = append(cl.Elts, p.parseElement())
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.noComposite = prev
	p.expect(token.RBRACE)
	return cl
}

func (p *Parser) parseElement() goast.Expr {
	pos := p.cur.Pos
	// Either `Key: Value` or just `Value`.
	first := p.parseExpr()
	if p.accept(token.COLON) {
		val := p.parseExpr()
		return &goast.KeyValueExpr{Position: pos, Key: first, Value: val}
	}
	return first
}
