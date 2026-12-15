package clexer

import "cgotranslator/internal/token"

// keywords lists every C reserved word the subset recognises. Type names
// (int / float / double / char / bool / short / long / signed / unsigned) are
// deliberately NOT keywords here — they ride as plain IDENT tokens and get
// classified by the parser when it expects a type. That mirrors how the Go
// front-end handles its predeclared identifiers and keeps the lexer simple.
var keywords = map[string]token.TokenType{
	"if":       token.IF,
	"else":     token.ELSE,
	"while":    token.WHILE,
	"do":       token.DO,
	"for":      token.FOR,
	"break":    token.BREAK,
	"continue": token.CONTINUE,
	"return":   token.RETURN,
	"struct":   token.STRUCT,
	"typedef":  token.TYPEDEF,
	"void":     token.VOID,
	"const":    token.CONST,
	"static":   token.STATIC,
	"extern":   token.EXTERN,
	"sizeof":   token.SIZEOF,
	"union":    token.UNION,
	"enum":     token.ENUM,
}

func lookupKeyword(text string) (token.TokenType, bool) {
	t, ok := keywords[text]
	return t, ok
}
