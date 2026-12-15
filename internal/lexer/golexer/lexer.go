package golexer

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"cgotranslator/internal/errors"
	"cgotranslator/internal/token"
)

// Lexer turns Go source bytes into tokens, performing Go's automatic
// semicolon insertion (ASI) along the way.
//
// We deliberately keep this hand-rolled and ASCII-leaning: Unicode
// identifiers are accepted but the rest of the scanner treats input as bytes,
// which is enough for the learning subset.
type Lexer struct {
	src      []byte
	pos      int
	line     int
	col      int
	file     string
	lastTok  token.TokenType // last emitted (for ASI decisions); ILLEGAL = "none yet"
	queue    []token.Token   // tokens queued ahead of the cursor (used by ASI insertion)
	peeked   *token.Token
	peekErr  error
	finished bool
}

// New returns a fresh Go lexer over the given source.
// `name` is used as the file name in token positions; pass "" if unknown.
func New(src []byte, name string) *Lexer {
	return &Lexer{src: src, line: 1, col: 1, file: name}
}

func (l *Lexer) Position() token.Position {
	return token.Position{File: l.file, Line: l.line, Column: l.col, Offset: l.pos}
}

func (l *Lexer) Peek() (token.Token, error) {
	if l.peeked != nil {
		return *l.peeked, l.peekErr
	}
	tok, err := l.Next()
	l.peeked = &tok
	l.peekErr = err
	return tok, err
}

func (l *Lexer) Next() (token.Token, error) {
	if l.peeked != nil {
		t, err := *l.peeked, l.peekErr
		l.peeked, l.peekErr = nil, nil
		return t, err
	}
	if len(l.queue) > 0 {
		t := l.queue[0]
		l.queue = l.queue[1:]
		l.lastTok = t.Type
		return t, nil
	}
	return l.scan()
}

// scan is the main dispatch.
func (l *Lexer) scan() (token.Token, error) {
	crossedNL := l.skipWhitespaceAndComments()

	// EOF handling — Go inserts a SEMI at EOF if the last meaningful token is
	// an ASI candidate, so the parser can treat top-level decls uniformly.
	if l.pos >= len(l.src) {
		if !l.finished && shouldInsertSemi(l.lastTok) {
			l.finished = true
			tok := token.Token{Type: token.SEMICOLON, Lexeme: "\n", Pos: l.Position()}
			l.lastTok = token.SEMICOLON
			return tok, nil
		}
		l.finished = true
		return token.Token{Type: token.EOF, Pos: l.Position()}, nil
	}

	tok, err := l.scanRaw()
	if err != nil {
		return tok, err
	}

	if crossedNL && shouldInsertSemi(l.lastTok) {
		// The real token has to wait one beat: queue it, emit the synthetic
		// semicolon now.
		l.queue = append(l.queue, tok)
		semi := token.Token{Type: token.SEMICOLON, Lexeme: "\n", Pos: tok.Pos}
		l.lastTok = token.SEMICOLON
		return semi, nil
	}
	l.lastTok = tok.Type
	return tok, nil
}

// shouldInsertSemi reports whether the previous token would make ASI fire on
// the next newline / EOF.
func shouldInsertSemi(t token.TokenType) bool {
	switch t {
	case token.IDENT,
		token.INT, token.FLOAT, token.CHAR, token.STRING, token.RAW_STRING,
		token.BREAK, token.CONTINUE, token.FALLTHROUGH, token.RETURN,
		token.INC, token.DEC,
		token.RPAREN, token.RBRACK, token.RBRACE:
		return true
	}
	return false
}

// === skipping ==============================================================

func (l *Lexer) skipWhitespaceAndComments() bool {
	crossedNL := false
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			l.advance()
		case c == '\n':
			crossedNL = true
			l.advance()
		case c == '/' && l.peekByte(1) == '/':
			// Line comment runs to end of line; the trailing '\n' itself stays
			// in the stream so the outer loop sees it and flags crossedNL.
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.advance()
			}
		case c == '/' && l.peekByte(1) == '*':
			// Block comments containing a newline behave like a newline for
			// ASI purposes, per the Go spec.
			l.advance() // /
			l.advance() // *
			for l.pos < len(l.src) {
				if l.src[l.pos] == '\n' {
					crossedNL = true
				}
				if l.src[l.pos] == '*' && l.peekByte(1) == '/' {
					l.advance()
					l.advance()
					break
				}
				l.advance()
			}
		default:
			return crossedNL
		}
	}
	return crossedNL
}

func (l *Lexer) advance() {
	if l.pos >= len(l.src) {
		return
	}
	if l.src[l.pos] == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	l.pos++
}

func (l *Lexer) peekByte(offset int) byte {
	idx := l.pos + offset
	if idx < 0 || idx >= len(l.src) {
		return 0
	}
	return l.src[idx]
}

// === main scanning =========================================================

func (l *Lexer) scanRaw() (token.Token, error) {
	startPos := l.Position()
	c := l.src[l.pos]

	switch {
	case isLetter(c):
		return l.scanIdentifier(startPos)
	case isDigit(c):
		return l.scanNumber(startPos)
	}

	switch c {
	case '"':
		return l.scanString(startPos)
	case '`':
		return l.scanRawString(startPos)
	case '\'':
		return l.scanRune(startPos)
	}

	return l.scanOperator(startPos)
}

func isLetter(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}
func isDigit(c byte) bool       { return c >= '0' && c <= '9' }
func isHexDigit(c byte) bool    { return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') }
func isOctalDigit(c byte) bool  { return c >= '0' && c <= '7' }
func isBinaryDigit(c byte) bool { return c == '0' || c == '1' }
func isIdentRest(c byte) bool   { return isLetter(c) || isDigit(c) }

func (l *Lexer) scanIdentifier(start token.Position) (token.Token, error) {
	begin := l.pos
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c < 0x80 {
			if !isIdentRest(c) {
				break
			}
			l.advance()
		} else {
			r, size := utf8.DecodeRune(l.src[l.pos:])
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
				break
			}
			for i := 0; i < size; i++ {
				l.advance()
			}
		}
	}
	text := string(l.src[begin:l.pos])
	if kw, ok := lookupKeyword(text); ok {
		if kw == token.ILLEGAL {
			return token.Token{Type: token.ILLEGAL, Lexeme: text, Pos: start},
				errors.New(errors.PhaseLex, start, "keyword %q not in supported subset", text)
		}
		return token.Token{Type: kw, Lexeme: text, Pos: start}, nil
	}
	return token.Token{Type: token.IDENT, Lexeme: text, Value: text, Pos: start}, nil
}

func (l *Lexer) scanNumber(start token.Position) (token.Token, error) {
	begin := l.pos
	isFloat := false

	// Prefix-based int forms.
	if l.src[l.pos] == '0' && l.pos+1 < len(l.src) {
		switch l.src[l.pos+1] {
		case 'x', 'X':
			l.advance()
			l.advance()
			for l.pos < len(l.src) && (isHexDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.advance()
			}
			return l.finishIntLit(begin, start, 16)
		case 'o', 'O':
			l.advance()
			l.advance()
			for l.pos < len(l.src) && (isOctalDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.advance()
			}
			return l.finishIntLit(begin, start, 8)
		case 'b', 'B':
			l.advance()
			l.advance()
			for l.pos < len(l.src) && (isBinaryDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.advance()
			}
			return l.finishIntLit(begin, start, 2)
		}
	}

	for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
		l.advance()
	}
	if l.pos < len(l.src) && l.src[l.pos] == '.' {
		// Avoid eating a `..` (illegal here) or `...`.
		if l.peekByte(1) != '.' {
			isFloat = true
			l.advance()
			for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.advance()
			}
		}
	}
	if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		isFloat = true
		l.advance()
		if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
			l.advance()
		}
		for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.advance()
		}
	}
	text := string(l.src[begin:l.pos])
	clean := strings.ReplaceAll(text, "_", "")
	if isFloat {
		v, err := strconv.ParseFloat(clean, 64)
		if err != nil {
			return token.Token{Type: token.ILLEGAL, Lexeme: text, Pos: start},
				errors.New(errors.PhaseLex, start, "invalid float literal %q", text)
		}
		return token.Token{Type: token.FLOAT, Lexeme: text, Value: v, Pos: start}, nil
	}
	v, err := strconv.ParseInt(clean, 10, 64)
	if err != nil {
		return token.Token{Type: token.ILLEGAL, Lexeme: text, Pos: start},
			errors.New(errors.PhaseLex, start, "invalid integer literal %q", text)
	}
	return token.Token{Type: token.INT, Lexeme: text, Value: v, Pos: start}, nil
}

func (l *Lexer) finishIntLit(begin int, start token.Position, base int) (token.Token, error) {
	text := string(l.src[begin:l.pos])
	clean := strings.ReplaceAll(text[2:], "_", "")
	v, err := strconv.ParseInt(clean, base, 64)
	if err != nil {
		return token.Token{Type: token.ILLEGAL, Lexeme: text, Pos: start},
			errors.New(errors.PhaseLex, start, "invalid integer literal %q", text)
	}
	return token.Token{Type: token.INT, Lexeme: text, Value: v, Pos: start}, nil
}

func (l *Lexer) scanString(start token.Position) (token.Token, error) {
	l.advance() // opening "
	var b strings.Builder
	for l.pos < len(l.src) && l.src[l.pos] != '"' {
		if l.src[l.pos] == '\n' {
			return token.Token{Type: token.ILLEGAL, Pos: start},
				errors.New(errors.PhaseLex, start, "newline inside string literal")
		}
		if l.src[l.pos] == '\\' {
			l.advance()
			r, err := l.scanEscape(start, '"')
			if err != nil {
				return token.Token{Type: token.ILLEGAL, Pos: start}, err
			}
			b.WriteRune(r)
			continue
		}
		b.WriteByte(l.src[l.pos])
		l.advance()
	}
	if l.pos >= len(l.src) {
		return token.Token{Type: token.ILLEGAL, Pos: start},
			errors.New(errors.PhaseLex, start, "unterminated string literal")
	}
	l.advance() // closing "
	return token.Token{Type: token.STRING, Lexeme: b.String(), Value: b.String(), Pos: start}, nil
}

func (l *Lexer) scanRawString(start token.Position) (token.Token, error) {
	l.advance() // opening `
	begin := l.pos
	for l.pos < len(l.src) && l.src[l.pos] != '`' {
		l.advance()
	}
	if l.pos >= len(l.src) {
		return token.Token{Type: token.ILLEGAL, Pos: start},
			errors.New(errors.PhaseLex, start, "unterminated raw string literal")
	}
	text := string(l.src[begin:l.pos])
	l.advance() // closing `
	return token.Token{Type: token.RAW_STRING, Lexeme: text, Value: text, Pos: start}, nil
}

func (l *Lexer) scanRune(start token.Position) (token.Token, error) {
	l.advance() // opening '
	if l.pos >= len(l.src) {
		return token.Token{Type: token.ILLEGAL, Pos: start},
			errors.New(errors.PhaseLex, start, "unterminated rune literal")
	}
	var r rune
	if l.src[l.pos] == '\\' {
		l.advance()
		var err error
		r, err = l.scanEscape(start, '\'')
		if err != nil {
			return token.Token{Type: token.ILLEGAL, Pos: start}, err
		}
	} else {
		dec, size := utf8.DecodeRune(l.src[l.pos:])
		r = dec
		for i := 0; i < size; i++ {
			l.advance()
		}
	}
	if l.pos >= len(l.src) || l.src[l.pos] != '\'' {
		return token.Token{Type: token.ILLEGAL, Pos: start},
			errors.New(errors.PhaseLex, start, "unterminated rune literal")
	}
	l.advance()
	return token.Token{Type: token.CHAR, Lexeme: string(r), Value: r, Pos: start}, nil
}

func (l *Lexer) scanEscape(start token.Position, quote byte) (rune, error) {
	if l.pos >= len(l.src) {
		return 0, errors.New(errors.PhaseLex, start, "unterminated escape sequence")
	}
	c := l.src[l.pos]
	l.advance()
	switch c {
	case 'a':
		return '\a', nil
	case 'b':
		return '\b', nil
	case 'f':
		return '\f', nil
	case 'n':
		return '\n', nil
	case 'r':
		return '\r', nil
	case 't':
		return '\t', nil
	case 'v':
		return '\v', nil
	case '\\':
		return '\\', nil
	case '\'':
		return '\'', nil
	case '"':
		return '"', nil
	case '0':
		return 0, nil
	case 'x':
		return l.scanHexEscape(start, 2)
	case 'u':
		return l.scanHexEscape(start, 4)
	case 'U':
		return l.scanHexEscape(start, 8)
	}
	if c == quote {
		return rune(c), nil
	}
	return 0, errors.New(errors.PhaseLex, start, "unknown escape sequence \\%c", c)
}

func (l *Lexer) scanHexEscape(start token.Position, n int) (rune, error) {
	var v rune
	for i := 0; i < n; i++ {
		if l.pos >= len(l.src) || !isHexDigit(l.src[l.pos]) {
			return 0, errors.New(errors.PhaseLex, start, "invalid hex escape")
		}
		v = v*16 + rune(hexVal(l.src[l.pos]))
		l.advance()
	}
	return v, nil
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return 0
}

// === operators / punctuation ==============================================

func (l *Lexer) scanOperator(start token.Position) (token.Token, error) {
	c := l.src[l.pos]
	mk := func(t token.TokenType, lexeme string, n int) token.Token {
		for i := 0; i < n; i++ {
			l.advance()
		}
		return token.Token{Type: t, Lexeme: lexeme, Pos: start}
	}

	switch c {
	case '+':
		switch l.peekByte(1) {
		case '+':
			return mk(token.INC, "++", 2), nil
		case '=':
			return mk(token.PLUS_EQ, "+=", 2), nil
		}
		return mk(token.PLUS, "+", 1), nil
	case '-':
		switch l.peekByte(1) {
		case '-':
			return mk(token.DEC, "--", 2), nil
		case '=':
			return mk(token.MINUS_EQ, "-=", 2), nil
		}
		return mk(token.MINUS, "-", 1), nil
	case '*':
		if l.peekByte(1) == '=' {
			return mk(token.STAR_EQ, "*=", 2), nil
		}
		return mk(token.STAR, "*", 1), nil
	case '/':
		if l.peekByte(1) == '=' {
			return mk(token.SLASH_EQ, "/=", 2), nil
		}
		return mk(token.SLASH, "/", 1), nil
	case '%':
		if l.peekByte(1) == '=' {
			return mk(token.PERCENT_EQ, "%=", 2), nil
		}
		return mk(token.PERCENT, "%", 1), nil
	case '&':
		switch l.peekByte(1) {
		case '&':
			return mk(token.LAND, "&&", 2), nil
		case '=':
			return mk(token.AMP_EQ, "&=", 2), nil
		case '^':
			if l.peekByte(2) == '=' {
				return mk(token.ANDNOT_EQ, "&^=", 3), nil
			}
			return mk(token.AND_NOT, "&^", 2), nil
		}
		return mk(token.AMP, "&", 1), nil
	case '|':
		switch l.peekByte(1) {
		case '|':
			return mk(token.LOR, "||", 2), nil
		case '=':
			return mk(token.PIPE_EQ, "|=", 2), nil
		}
		return mk(token.PIPE, "|", 1), nil
	case '^':
		if l.peekByte(1) == '=' {
			return mk(token.CARET_EQ, "^=", 2), nil
		}
		return mk(token.CARET, "^", 1), nil
	case '<':
		switch l.peekByte(1) {
		case '=':
			return mk(token.LEQ, "<=", 2), nil
		case '<':
			if l.peekByte(2) == '=' {
				return mk(token.LSHIFT_EQ, "<<=", 3), nil
			}
			return mk(token.LSHIFT, "<<", 2), nil
		case '-':
			return mk(token.ARROW, "<-", 2), nil
		}
		return mk(token.LT, "<", 1), nil
	case '>':
		switch l.peekByte(1) {
		case '=':
			return mk(token.GEQ, ">=", 2), nil
		case '>':
			if l.peekByte(2) == '=' {
				return mk(token.RSHIFT_EQ, ">>=", 3), nil
			}
			return mk(token.RSHIFT, ">>", 2), nil
		}
		return mk(token.GT, ">", 1), nil
	case '=':
		if l.peekByte(1) == '=' {
			return mk(token.EQ, "==", 2), nil
		}
		return mk(token.ASSIGN, "=", 1), nil
	case '!':
		if l.peekByte(1) == '=' {
			return mk(token.NEQ, "!=", 2), nil
		}
		return mk(token.NOT, "!", 1), nil
	case ':':
		if l.peekByte(1) == '=' {
			return mk(token.DEFINE, ":=", 2), nil
		}
		return mk(token.COLON, ":", 1), nil
	case '(':
		return mk(token.LPAREN, "(", 1), nil
	case ')':
		return mk(token.RPAREN, ")", 1), nil
	case '[':
		return mk(token.LBRACK, "[", 1), nil
	case ']':
		return mk(token.RBRACK, "]", 1), nil
	case '{':
		return mk(token.LBRACE, "{", 1), nil
	case '}':
		return mk(token.RBRACE, "}", 1), nil
	case ',':
		return mk(token.COMMA, ",", 1), nil
	case ';':
		return mk(token.SEMICOLON, ";", 1), nil
	case '.':
		if l.peekByte(1) == '.' && l.peekByte(2) == '.' {
			return mk(token.ELLIPSIS, "...", 3), nil
		}
		// A leading-dot float like `.5` is handled in scanNumber, which is
		// dispatched only when the first byte is a digit. So a bare '.' here
		// is the field selector / package-qualified dot.
		return mk(token.DOT, ".", 1), nil
	}

	bad := l.src[l.pos]
	l.advance()
	return token.Token{Type: token.ILLEGAL, Lexeme: string(bad), Pos: start},
		errors.New(errors.PhaseLex, start, "unexpected character %q", string(bad))
}
