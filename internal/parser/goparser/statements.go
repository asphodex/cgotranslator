package goparser

import (
	"cgotranslator/internal/ast/goast"
	"cgotranslator/internal/token"
)

func (p *Parser) parseBlock() *goast.BlockStmt {
	pos := p.cur.Pos
	p.expect(token.LBRACE)
	b := &goast.BlockStmt{Position: pos}
	for p.cur.Type != token.RBRACE && p.cur.Type != token.EOF {
		if p.cur.Type == token.SEMICOLON {
			p.advance()
			continue
		}
		s := p.parseStmt()
		if s != nil {
			b.List = append(b.List, s)
		}
		p.expectSemi()
	}
	p.expect(token.RBRACE)
	return b
}

func (p *Parser) parseStmt() goast.Stmt {
	switch p.cur.Type {
	case token.VAR, token.CONST, token.TYPE:
		d := p.parseGenDecl(p.cur.Type)
		return &goast.DeclStmt{Decl: d}
	case token.LBRACE:
		return p.parseBlock()
	case token.IF:
		return p.parseIfStmt()
	case token.FOR:
		return p.parseForStmt()
	case token.RETURN:
		return p.parseReturnStmt()
	case token.BREAK, token.CONTINUE:
		s := &goast.BranchStmt{Position: p.cur.Pos, Tok: p.cur.Type}
		p.advance()
		return s
	}
	return p.parseSimpleStmt()
}

// parseSimpleStmt covers expression statements, assignments (=, :=, op=) and
// inc/dec. Returns nil only on a fatal parse error.
func (p *Parser) parseSimpleStmt() goast.Stmt {
	pos := p.cur.Pos
	first := p.parseExpr()
	exprs := []goast.Expr{first}
	for p.accept(token.COMMA) {
		exprs = append(exprs, p.parseExpr())
	}

	if p.cur.Type.IsAssign() {
		op := p.cur.Type
		p.advance()
		rhs := []goast.Expr{p.parseExpr()}
		for p.accept(token.COMMA) {
			rhs = append(rhs, p.parseExpr())
		}
		return &goast.AssignStmt{Position: pos, Lhs: exprs, Tok: op, Rhs: rhs}
	}

	if p.cur.Type == token.INC || p.cur.Type == token.DEC {
		if len(exprs) != 1 {
			p.errorf(pos, "++/-- requires a single operand")
		}
		s := &goast.IncDecStmt{Position: pos, X: exprs[0], Tok: p.cur.Type}
		p.advance()
		return s
	}

	if len(exprs) != 1 {
		p.errorf(pos, "expression statement cannot have multiple expressions")
	}
	return &goast.ExprStmt{X: exprs[0]}
}

func (p *Parser) parseIfStmt() *goast.IfStmt {
	pos := p.cur.Pos
	p.expect(token.IF)

	prev := p.noComposite
	p.noComposite = true

	var init goast.Stmt
	var cond goast.Expr

	first := p.parseSimpleStmt()
	if p.accept(token.SEMICOLON) {
		init = first
		cond = p.parseExpr()
	} else {
		es, ok := first.(*goast.ExprStmt)
		if !ok {
			p.errorf(pos, "if condition must be an expression")
		} else {
			cond = es.X
		}
	}

	p.noComposite = prev
	body := p.parseBlock()

	var els goast.Stmt
	if p.accept(token.ELSE) {
		switch p.cur.Type {
		case token.IF:
			els = p.parseIfStmt()
		case token.LBRACE:
			els = p.parseBlock()
		default:
			p.errorf(p.cur.Pos, "expected 'if' or '{' after 'else'")
		}
	}

	return &goast.IfStmt{Position: pos, Init: init, Cond: cond, Body: body, Else: els}
}

func (p *Parser) parseForStmt() *goast.ForStmt {
	pos := p.cur.Pos
	p.expect(token.FOR)

	prev := p.noComposite
	p.noComposite = true

	f := &goast.ForStmt{Position: pos}

	switch p.cur.Type {
	case token.LBRACE:
		// `for { ... }` — infinite loop
	case token.SEMICOLON:
		// `for ; cond ; post { }` — empty init
		p.advance()
		if p.cur.Type != token.SEMICOLON {
			f.Cond = p.parseExpr()
		}
		p.expect(token.SEMICOLON)
		if p.cur.Type != token.LBRACE {
			f.Post = p.parseSimpleStmt()
		}
	default:
		first := p.parseSimpleStmt()
		if p.accept(token.SEMICOLON) {
			f.Init = first
			if p.cur.Type != token.SEMICOLON {
				f.Cond = p.parseExpr()
			}
			p.expect(token.SEMICOLON)
			if p.cur.Type != token.LBRACE {
				f.Post = p.parseSimpleStmt()
			}
		} else {
			es, ok := first.(*goast.ExprStmt)
			if !ok {
				p.errorf(pos, "for condition must be an expression")
			} else {
				f.Cond = es.X
			}
		}
	}

	p.noComposite = prev
	f.Body = p.parseBlock()
	return f
}

func (p *Parser) parseReturnStmt() *goast.ReturnStmt {
	pos := p.cur.Pos
	p.expect(token.RETURN)
	r := &goast.ReturnStmt{Position: pos}
	// `return` may be bare; otherwise read one or more expressions.
	if p.cur.Type != token.SEMICOLON && p.cur.Type != token.RBRACE &&
		p.cur.Type != token.EOF {
		r.Results = append(r.Results, p.parseExpr())
		for p.accept(token.COMMA) {
			r.Results = append(r.Results, p.parseExpr())
		}
	}
	return r
}
