package lexer

import "cgotranslator/internal/token"

// Lexer is the common interface implemented by both clexer and golexer.
//
// Next consumes and returns the next token. At end of input it returns a
// token whose Type is token.EOF; subsequent calls keep returning EOF.
//
// Peek returns the next token without consuming it.
type Lexer interface {
	Next() (token.Token, error)
	Peek() (token.Token, error)
	Position() token.Position
}
