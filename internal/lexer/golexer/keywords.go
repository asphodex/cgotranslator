package golexer

import "cgotranslator/internal/token"

var keywords = map[string]token.TokenType{
	"break":       token.BREAK,
	"case":        token.CASE,
	"chan":        token.ILLEGAL, // not in subset; lexer rejects
	"const":       token.CONST,
	"continue":    token.CONTINUE,
	"default":     token.DEFAULT,
	"defer":       token.DEFER,
	"else":        token.ELSE,
	"fallthrough": token.FALLTHROUGH,
	"for":         token.FOR,
	"func":        token.FUNC,
	"go":          token.GO,
	"goto":        token.GOTO,
	"if":          token.IF,
	"import":      token.IMPORT,
	"interface":   token.INTERFACE,
	"map":         token.MAP,
	"package":     token.PACKAGE,
	"range":       token.RANGE,
	"return":      token.RETURN,
	"select":      token.SELECT,
	"struct":      token.STRUCT,
	"switch":      token.SWITCH,
	"type":        token.TYPE,
	"var":         token.VAR,
}

// lookupKeyword returns the token type for the given identifier text.
// If text is not a keyword the second return value is false and the caller
// should emit IDENT.
func lookupKeyword(text string) (token.TokenType, bool) {
	t, ok := keywords[text]
	return t, ok
}
