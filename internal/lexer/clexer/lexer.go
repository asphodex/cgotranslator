// Package clexer is the lexical scanner for the C subset.
//
// It diverges from golexer in two ways: (1) C has no automatic semicolon
// insertion, so newlines are pure whitespace; (2) preprocessor directives
// (`#...`) are eaten line-by-line. We deliberately do NOT expand or evaluate
// them — `#include <stdio.h>` is silently dropped, on the assumption that
// the subset's standard library headers are always available.
package clexer

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"cgotranslator/internal/debug"
	"cgotranslator/internal/errors"
	"cgotranslator/internal/token"
)

type Lexer struct {
	src     []byte
	pos     int
	line    int
	col     int
	file    string
	peeked  *token.Token
	peekErr error
}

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
		if debug.Enabled() {
			debug.Lexer().Debug("emit (peeked)", "type", t.Type, "lex", t.Lexeme, "pos", t.Pos)
		}
		return t, err
	}
	t, err := l.scan()
	if debug.Enabled() {
		debug.Lexer().Debug("emit", "type", t.Type, "lex", t.Lexeme, "pos", t.Pos, "err", err)
	}
	return t, err
}

func (l *Lexer) scan() (token.Token, error) {
	l.skipWhitespaceAndPreproc()
	if l.pos >= len(l.src) {
		return token.Token{Type: token.EOF, Pos: l.Position()}, nil
	}
	return l.scanRaw()
}

// === skipping ==============================================================

func (l *Lexer) skipWhitespaceAndPreproc() {
	atLineStart := l.col == 1
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			l.advance()
		case c == '\n':
			l.advance()
			atLineStart = true
		case c == '/' && l.peekByte(1) == '/':
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.advance()
			}
		case c == '/' && l.peekByte(1) == '*':
			l.advance()
			l.advance()
			for l.pos < len(l.src) {
				if l.src[l.pos] == '*' && l.peekByte(1) == '/' {
					l.advance()
					l.advance()
					break
				}
				l.advance()
			}
			atLineStart = false
		case c == '#' && atLineStart:
			// Preprocessor line; swallow up to (but not past) the newline. A
			// trailing backslash-newline continues the directive on the next
			// physical line — we honour that.
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				if l.src[l.pos] == '\\' && l.peekByte(1) == '\n' {
					l.advance()
					l.advance()
					continue
				}
				l.advance()
			}
		default:
			return
		}
		// Once we've eaten any non-newline content, we're no longer at line start.
		if l.pos < len(l.src) && l.src[l.pos] != '\n' && l.src[l.pos] != ' ' &&
			l.src[l.pos] != '\t' && l.src[l.pos] != '\r' {
			// keep atLineStart in sync with whether we're really still at the
			// beginning of a fresh line
		}
	}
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
	case c == '.' && isDigit(l.peekByte(1)):
		return l.scanNumber(startPos)
	}

	switch c {
	case '"':
		return l.scanString(startPos)
	case '\'':
		return l.scanChar(startPos)
	}
	return l.scanOperator(startPos)
}

func isLetter(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func isDigit(c byte) bool      { return c >= '0' && c <= '9' }
func isHexDigit(c byte) bool   { return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') }
func isOctalDigit(c byte) bool { return c >= '0' && c <= '7' }
func isIdentRest(c byte) bool  { return isLetter(c) || isDigit(c) }

func (l *Lexer) scanIdentifier(start token.Position) (token.Token, error) {
	begin := l.pos
	for l.pos < len(l.src) && isIdentRest(l.src[l.pos]) {
		l.advance()
	}
	text := string(l.src[begin:l.pos])
	if kw, ok := lookupKeyword(text); ok {
		return token.Token{Type: kw, Lexeme: text, Pos: start}, nil
	}
	return token.Token{Type: token.IDENT, Lexeme: text, Value: text, Pos: start}, nil
}

func (l *Lexer) scanNumber(start token.Position) (token.Token, error) {
	begin := l.pos
	isFloat := false

	// 0x / 0b / 0 (octal) prefixes for ints.
	if l.src[l.pos] == '0' && l.pos+1 < len(l.src) {
		switch l.src[l.pos+1] {
		case 'x', 'X':
			l.advance()
			l.advance()
			for l.pos < len(l.src) && isHexDigit(l.src[l.pos]) {
				l.advance()
			}
			l.consumeIntSuffix()
			return l.finishIntLit(begin, start, 16, l.posAfterSuffix(begin))
		case 'b', 'B':
			l.advance()
			l.advance()
			for l.pos < len(l.src) && (l.src[l.pos] == '0' || l.src[l.pos] == '1') {
				l.advance()
			}
			l.consumeIntSuffix()
			return l.finishIntLit(begin, start, 2, l.posAfterSuffix(begin))
		}
	}

	for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
		l.advance()
	}
	if l.pos < len(l.src) && l.src[l.pos] == '.' && l.peekByte(1) != '.' {
		isFloat = true
		l.advance()
		for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.advance()
		}
	}
	if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		isFloat = true
		l.advance()
		if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
			l.advance()
		}
		for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.advance()
		}
	}

	digitsEnd := l.pos
	if isFloat {
		l.consumeFloatSuffix()
	} else {
		l.consumeIntSuffix()
	}

	text := string(l.src[begin:l.pos])
	digits := string(l.src[begin:digitsEnd])

	if isFloat {
		v, err := strconv.ParseFloat(digits, 64)
		if err != nil {
			return token.Token{Type: token.ILLEGAL, Lexeme: text, Pos: start},
				errors.New(errors.PhaseLex, start, "invalid float literal %q", text)
		}
		return token.Token{Type: token.FLOAT, Lexeme: text, Value: v, Pos: start}, nil
	}
	// Plain decimal int. We accept (but ignore) leading 0 for the subset —
	// octal literals are rare in user code and would surprise readers.
	v, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return token.Token{Type: token.ILLEGAL, Lexeme: text, Pos: start},
			errors.New(errors.PhaseLex, start, "invalid integer literal %q", text)
	}
	return token.Token{Type: token.INT, Lexeme: text, Value: v, Pos: start}, nil
}

func (l *Lexer) consumeIntSuffix() {
	// C int suffixes: u, U, l, L, ll, LL, ul, UL, etc. Accept any combination.
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == 'u' || c == 'U' || c == 'l' || c == 'L' {
			l.advance()
			continue
		}
		break
	}
}

func (l *Lexer) consumeFloatSuffix() {
	if l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == 'f' || c == 'F' || c == 'l' || c == 'L' {
			l.advance()
		}
	}
}

func (l *Lexer) posAfterSuffix(begin int) int { return l.pos - begin }

func (l *Lexer) finishIntLit(begin int, start token.Position, base, _ int) (token.Token, error) {
	text := string(l.src[begin:l.pos])
	// Strip the 0x/0b prefix and any trailing u/U/l/L suffix before parsing.
	clean := text
	if len(clean) >= 2 && clean[0] == '0' && (clean[1] == 'x' || clean[1] == 'X' || clean[1] == 'b' || clean[1] == 'B') {
		clean = clean[2:]
	}
	clean = strings.TrimRight(clean, "uUlL")
	if clean == "" {
		return token.Token{Type: token.ILLEGAL, Lexeme: text, Pos: start},
			errors.New(errors.PhaseLex, start, "empty integer literal")
	}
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

func (l *Lexer) scanChar(start token.Position) (token.Token, error) {
	l.advance() // opening '
	if l.pos >= len(l.src) {
		return token.Token{Type: token.ILLEGAL, Pos: start},
			errors.New(errors.PhaseLex, start, "unterminated char literal")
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
			errors.New(errors.PhaseLex, start, "unterminated char literal")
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
	case '?':
		return '?', nil
	case '0':
		// May be octal sequence \0NN, but we accept the simple case.
		return 0, nil
	case 'x':
		return l.scanHexEscape(start, 2)
	}
	if c == quote {
		return rune(c), nil
	}
	return 0, errors.New(errors.PhaseLex, start, "unknown escape sequence \\%c", c)
}

func (l *Lexer) scanHexEscape(start token.Position, n int) (rune, error) {
	var v rune
	count := 0
	for count < n && l.pos < len(l.src) && isHexDigit(l.src[l.pos]) {
		v = v*16 + rune(hexVal(l.src[l.pos]))
		l.advance()
		count++
	}
	if count == 0 {
		return 0, errors.New(errors.PhaseLex, start, "invalid hex escape")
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
		case '>':
			return mk(token.ARROW, "->", 2), nil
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
	case '~':
		return mk(token.TILDE, "~", 1), nil
	case '<':
		switch l.peekByte(1) {
		case '=':
			return mk(token.LEQ, "<=", 2), nil
		case '<':
			if l.peekByte(2) == '=' {
				return mk(token.LSHIFT_EQ, "<<=", 3), nil
			}
			return mk(token.LSHIFT, "<<", 2), nil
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
		return mk(token.DOT, ".", 1), nil
	}

	bad := l.src[l.pos]
	l.advance()
	return token.Token{Type: token.ILLEGAL, Lexeme: string(bad), Pos: start},
		errors.New(errors.PhaseLex, start, "unexpected character %q", string(bad))
}
