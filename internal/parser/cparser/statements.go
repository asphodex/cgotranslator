package cparser

import (
	"cgotranslator/internal/ast/cast"
	"cgotranslator/internal/debug"
	"cgotranslator/internal/token"
)

func (p *Parser) parseBlock() *cast.BlockStmt {
	pos := p.cur.Pos
	p.expect(token.LBRACE)
	b := &cast.BlockStmt{Position: pos}
	for p.cur.Type != token.RBRACE && p.cur.Type != token.EOF {
		if p.accept(token.SEMICOLON) {
			continue
		}
		s := p.parseStmt()
		if s != nil {
			b.List = append(b.List, s)
		}
	}
	p.expect(token.RBRACE)
	return b
}

func (p *Parser) parseStmt() cast.Stmt {
	debug.Parser().Debug("parseStmt", "tok", p.cur.Type, "lex", p.cur.Lexeme, "pos", p.cur.Pos)
	switch p.cur.Type {
	case token.LBRACE:
		return p.parseBlock()
	case token.IF:
		return p.parseIf()
	case token.FOR:
		return p.parseFor()
	case token.WHILE:
		return p.parseWhile()
	case token.DO:
		return p.parseDoWhile()
	case token.RETURN:
		return p.parseReturn()
	case token.BREAK, token.CONTINUE:
		s := &cast.BranchStmt{Position: p.cur.Pos, Tok: p.cur.Type}
		p.advance()
		p.expect(token.SEMICOLON)
		return s
	}
	if p.isTypeSpecStart() {
		decls := p.parseDeclaration(false)
		if len(decls) == 1 {
			return &cast.DeclStmt{Decl: decls[0]}
		}
		// Multiple decls from one statement (e.g. `int a, b;`) — wrap in a
		// block of DeclStmts so each shows up on its own line on the way out.
		blk := &cast.BlockStmt{Position: decls[0].Pos()}
		for _, d := range decls {
			blk.List = append(blk.List, &cast.DeclStmt{Decl: d})
		}
		return blk
	}
	// Expression statement.
	x := p.parseExpression()
	p.expect(token.SEMICOLON)
	return &cast.ExprStmt{X: x}
}

func (p *Parser) parseIf() *cast.IfStmt {
	pos := p.cur.Pos
	p.expect(token.IF)
	p.expect(token.LPAREN)
	cond := p.parseExpression()
	p.expect(token.RPAREN)
	then := p.parseStmt()
	var els cast.Stmt
	if p.accept(token.ELSE) {
		els = p.parseStmt()
	}
	return &cast.IfStmt{Position: pos, Cond: cond, Then: then, Else: els}
}

func (p *Parser) parseFor() *cast.ForStmt {
	pos := p.cur.Pos
	p.expect(token.FOR)
	p.expect(token.LPAREN)
	f := &cast.ForStmt{Position: pos}

	// Init: either a declaration, an expression statement, or empty.
	if p.accept(token.SEMICOLON) {
		// empty init
	} else if p.isTypeSpecStart() {
		decls := p.parseDeclaration(false)
		if len(decls) == 1 {
			f.Init = &cast.DeclStmt{Decl: decls[0]}
		} else {
			blk := &cast.BlockStmt{Position: pos}
			for _, d := range decls {
				blk.List = append(blk.List, &cast.DeclStmt{Decl: d})
			}
			f.Init = blk
		}
	} else {
		x := p.parseExpression()
		f.Init = &cast.ExprStmt{X: x}
		p.expect(token.SEMICOLON)
	}

	// Cond
	if !p.accept(token.SEMICOLON) {
		f.Cond = p.parseExpression()
		p.expect(token.SEMICOLON)
	}

	// Post
	if p.cur.Type != token.RPAREN {
		f.Post = p.parseExpression()
	}
	p.expect(token.RPAREN)
	f.Body = p.parseStmt()
	return f
}

func (p *Parser) parseWhile() *cast.WhileStmt {
	pos := p.cur.Pos
	p.expect(token.WHILE)
	p.expect(token.LPAREN)
	cond := p.parseExpression()
	p.expect(token.RPAREN)
	body := p.parseStmt()
	return &cast.WhileStmt{Position: pos, Cond: cond, Body: body}
}

func (p *Parser) parseDoWhile() *cast.DoWhileStmt {
	pos := p.cur.Pos
	p.expect(token.DO)
	body := p.parseStmt()
	p.expect(token.WHILE)
	p.expect(token.LPAREN)
	cond := p.parseExpression()
	p.expect(token.RPAREN)
	p.expect(token.SEMICOLON)
	return &cast.DoWhileStmt{Position: pos, Body: body, Cond: cond}
}

func (p *Parser) parseReturn() *cast.ReturnStmt {
	pos := p.cur.Pos
	p.expect(token.RETURN)
	r := &cast.ReturnStmt{Position: pos}
	if !p.accept(token.SEMICOLON) {
		r.Value = p.parseExpression()
		p.expect(token.SEMICOLON)
	}
	return r
}
