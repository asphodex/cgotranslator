package cparser

import (
	"cgotranslator/internal/ast/cast"
	"cgotranslator/internal/debug"
	"cgotranslator/internal/token"
)

// parseTopLevelDecl returns one or more declarations from a single top-level
// "type specifier ... ;" line. Most lines yield exactly one decl; a typedef
// for an inline struct yields a StructDecl plus a TypedefDecl.
func (p *Parser) parseTopLevelDecl() []cast.Decl {
	if !p.isTypeSpecStart() {
		p.errorf(p.cur.Pos, "expected declaration, got %s", p.cur.Type)
		p.synchronize()
		return nil
	}
	return p.parseDeclaration(true /*topLevel*/)
}

// parseDeclaration handles a single C declaration: optionally `typedef`,
// declaration specifiers, then a declarator. The result is the list of AST
// decls (>1 only when a typedef defines a struct inline).
func (p *Parser) parseDeclaration(topLevel bool) []cast.Decl {
	startPos := p.cur.Pos
	debug.Parser().Debug("parseDeclaration", "topLevel", topLevel, "pos", startPos, "first", p.cur.Type)

	isTypedef := false
	isStatic := false
	isExtern := false

	for {
		switch p.cur.Type {
		case token.TYPEDEF:
			isTypedef = true
			p.advance()
			continue
		case token.STATIC:
			isStatic = true
			p.advance()
			continue
		case token.EXTERN:
			isExtern = true
			p.advance()
			continue
		}
		break
	}

	typ, embeddedStruct := p.parseTypeSpec()

	// `struct Foo { ... };` form with no declarator → standalone StructDecl.
	if embeddedStruct != nil && p.cur.Type == token.SEMICOLON && !isTypedef {
		p.advance()
		return []cast.Decl{embeddedStruct}
	}

	// Parse one or more declarators separated by commas. For the subset we
	// support comma-separated *variable* declarators only; function and
	// typedef declarations expect a single name.
	var out []cast.Decl
	first := true
	for {
		declPos := p.cur.Pos
		ptrLevel := 0
		for p.accept(token.STAR) {
			ptrLevel++
		}
		nameTok := p.expect(token.IDENT)
		name := nameTok.Lexeme

		// Function declarator?
		if p.cur.Type == token.LPAREN && first {
			debug.Parser().Debug("func declarator", "name", name, "pos", declPos)
			params, variadic := p.parseParamList()
			fn := &cast.FuncDecl{
				Position:   startPos,
				Name:       name,
				ReturnType: cloneType(typ, ptrLevel),
				Params:     params,
				Variadic:   variadic,
				Static:     isStatic,
				Extern:     isExtern,
			}
			if p.cur.Type == token.LBRACE {
				fn.Body = p.parseBlock()
			} else {
				p.expect(token.SEMICOLON)
			}
			out = append(out, fn)
			return out
		}

		// Array dimensions: `name[N][M]...`.
		arrDims := p.parseArrayDims()

		varType := cloneType(typ, ptrLevel)
		varType.Array = arrDims

		if isTypedef {
			td := &cast.TypedefDecl{
				Position:       declPos,
				Name:           name,
				Underlying:     varType,
				EmbeddedStruct: embeddedStruct,
			}
			// Register the new type-name so subsequent declarations recognise it.
			p.typedefs[name] = true
			debug.Parser().Debug("typedef registered", "name", name, "pos", declPos)
			// Skip optional initializer (typedefs don't take one; we just guard).
			if p.cur.Type == token.SEMICOLON {
				p.advance()
				return []cast.Decl{td}
			}
			if p.accept(token.COMMA) {
				out = append(out, td)
				first = false
				continue
			}
			p.expect(token.SEMICOLON)
			return append(out, td)
		}

		v := &cast.VarDecl{
			Position: declPos,
			Type:     varType,
			Name:     name,
			IsGlobal: topLevel,
			Static:   isStatic,
			Extern:   isExtern,
		}
		if p.accept(token.ASSIGN) {
			v.Init = p.parseInitializer()
		}
		out = append(out, v)

		if p.accept(token.COMMA) {
			first = false
			continue
		}
		p.expect(token.SEMICOLON)
		return out
	}
}

// parseTypeSpec consumes a declaration specifier list and returns a TypeName.
// If the spec is `struct NAME { ... }`, the embedded definition is returned as
// a separate StructDecl so the caller can hoist it.
func (p *Parser) parseTypeSpec() (*cast.TypeName, *cast.StructDecl) {
	pos := p.cur.Pos
	t := &cast.TypeName{Position: pos}
	var embedded *cast.StructDecl

	for {
		switch p.cur.Type {
		case token.CONST:
			t.Const = true
			p.advance()
		case token.VOID:
			t.Specs = append(t.Specs, "void")
			p.advance()
		case token.STRUCT:
			p.advance()
			tagName := ""
			if p.cur.Type == token.IDENT {
				tagName = p.cur.Lexeme
				p.advance()
			}
			t.Specs = append(t.Specs, "struct", tagName)
			if p.cur.Type == token.LBRACE {
				embedded = p.parseStructBody(tagName, pos)
			}
			// `struct Tag` may appear without a body when used as a forward ref.
			return t, embedded
		case token.IDENT:
			if !p.typedefs[p.cur.Lexeme] {
				return t, embedded
			}
			t.Specs = append(t.Specs, p.cur.Lexeme)
			p.advance()
		default:
			return t, embedded
		}
	}
}

func (p *Parser) parseStructBody(tag string, pos token.Position) *cast.StructDecl {
	debug.Parser().Debug("parseStructBody", "tag", tag, "pos", pos)
	p.expect(token.LBRACE)
	s := &cast.StructDecl{Position: pos, Name: tag}
	for p.cur.Type != token.RBRACE && p.cur.Type != token.EOF {
		fpos := p.cur.Pos
		ftyp, _ := p.parseTypeSpec()
		// One field per declarator; multi-declarators are allowed but rare here.
		for {
			ptrLevel := 0
			for p.accept(token.STAR) {
				ptrLevel++
			}
			fname := p.expect(token.IDENT).Lexeme
			dims := p.parseArrayDims()
			ft := cloneType(ftyp, ptrLevel)
			ft.Array = dims
			s.Fields = append(s.Fields, &cast.Field{Position: fpos, Type: ft, Name: fname})
			if !p.accept(token.COMMA) {
				break
			}
		}
		p.expect(token.SEMICOLON)
		if p.cur.Pos == fpos { // No valid specifier or declarator consumed.
			p.advance()
		}
	}
	p.expect(token.RBRACE)
	return s
}

func (p *Parser) parseArrayDims() []int {
	var dims []int
	for p.cur.Type == token.LBRACK {
		p.advance()
		size := 0
		if p.cur.Type != token.RBRACK {
			// Only integer-literal dimensions are in the subset.
			if p.cur.Type == token.INT {
				if v, ok := p.cur.Value.(int64); ok {
					size = int(v)
				}
				p.advance()
			} else {
				p.errorf(p.cur.Pos, "array dimension must be an integer literal")
				p.advance()
			}
		}
		p.expect(token.RBRACK)
		dims = append(dims, size)
	}
	return dims
}

// parseParamList reads `( ... )`. Each entry is "type-specifier declarator".
// The form `(void)` collapses to an empty parameter list.
func (p *Parser) parseParamList() ([]*cast.Param, bool) {
	p.expect(token.LPAREN)
	var params []*cast.Param
	variadic := false

	if p.cur.Type == token.VOID && p.peek.Type == token.RPAREN {
		// `(void)` — empty params
		p.advance()
		p.advance()
		return params, variadic
	}
	if p.accept(token.RPAREN) {
		return params, variadic
	}

	for {
		if p.cur.Type == token.ELLIPSIS {
			p.advance()
			variadic = true
			break
		}
		pos := p.cur.Pos
		typ, _ := p.parseTypeSpec()
		ptrLevel := 0
		for p.accept(token.STAR) {
			ptrLevel++
		}
		name := ""
		if p.cur.Type == token.IDENT {
			name = p.cur.Lexeme
			p.advance()
		}
		dims := p.parseArrayDims()
		t := cloneType(typ, ptrLevel)
		t.Array = dims
		params = append(params, &cast.Param{Position: pos, Type: t, Name: name})
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.expect(token.RPAREN)
	return params, variadic
}

// parseInitializer reads the right-hand side of `=` in a variable
// declaration. We only support scalar initializers; brace-enclosed array /
// struct initializers are flagged but skipped to keep recovery sensible.
func (p *Parser) parseInitializer() cast.Expr {
	if p.cur.Type == token.LBRACE {
		pos := p.cur.Pos
		p.errorf(pos, "brace initializers are not supported in subset")
		// Skip a balanced `{...}` so the rest of the file can still be parsed.
		depth := 1
		p.advance()
		for depth > 0 && p.cur.Type != token.EOF {
			switch p.cur.Type {
			case token.LBRACE:
				depth++
			case token.RBRACE:
				depth--
			}
			p.advance()
		}
		return &cast.Ident{Position: pos, Name: "<bad-init>"}
	}
	return p.parseAssign()
}

func cloneType(src *cast.TypeName, addPtr int) *cast.TypeName {
	if src == nil {
		return &cast.TypeName{PtrLevel: addPtr}
	}
	specs := make([]string, len(src.Specs))
	copy(specs, src.Specs)
	return &cast.TypeName{
		Position: src.Position,
		Specs:    specs,
		Const:    src.Const,
		PtrLevel: src.PtrLevel + addPtr,
	}
}
