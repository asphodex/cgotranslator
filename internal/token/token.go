package token

// TokenType is shared between C and Go lexers. Some tokens are language-specific
// (DEFINE for Go's `:=`, DO/WHILE for C, etc.). Each lexer only emits its
// language's subset.
type TokenType int

const (
	ILLEGAL TokenType = iota
	EOF

	// Literals and identifiers
	IDENT      // foo, _bar, x1
	INT        // 42, 0x2a, 0b101
	FLOAT      // 1.5, 1e10, .5
	CHAR       // 'a', '\n'
	STRING     // "hello", `raw`
	RAW_STRING // backtick string (Go-only; kept distinct so printers preserve form)

	// Operators
	PLUS    // +
	MINUS   // -
	STAR    // *
	SLASH   // /
	PERCENT // %

	AMP     // &
	PIPE    // |
	CARET   // ^
	LSHIFT  // <<
	RSHIFT  // >>
	AND_NOT // &^ (Go)

	PLUS_EQ    // +=
	MINUS_EQ   // -=
	STAR_EQ    // *=
	SLASH_EQ   // /=
	PERCENT_EQ // %=
	AMP_EQ     // &=
	PIPE_EQ    // |=
	CARET_EQ   // ^=
	LSHIFT_EQ  // <<=
	RSHIFT_EQ  // >>=
	ANDNOT_EQ  // &^=

	LAND // &&
	LOR  // ||
	INC  // ++
	DEC  // --

	ASSIGN // =
	DEFINE // := (Go)
	NOT    // !
	TILDE  // ~ (C)

	EQ  // ==
	NEQ // !=
	LT  // <
	GT  // >
	LEQ // <=
	GEQ // >=

	LPAREN // (
	LBRACK // [
	LBRACE // {

	RPAREN // )
	RBRACK // ]
	RBRACE // }

	COMMA     // ,
	DOT       // .
	SEMICOLON // ;
	COLON     // :
	ELLIPSIS  // ...
	ARROW     // <- (Go)

	// Keywords (Go)
	BREAK
	CASE
	CONST
	CONTINUE
	DEFAULT
	DEFER
	ELSE
	FALLTHROUGH
	FOR
	FUNC
	GO
	GOTO
	IF
	IMPORT
	INTERFACE
	MAP
	PACKAGE
	RANGE
	RETURN
	SELECT
	STRUCT
	SWITCH
	TYPE
	VAR

	// Keywords (C-only — added now so we don't have to reshuffle later)
	DO
	WHILE
	SIZEOF
	TYPEDEF
	UNION
	ENUM
	EXTERN
	STATIC
	VOID
)

type Token struct {
	Type   TokenType
	Lexeme string
	Value  any // int64 for INT, float64 for FLOAT, rune for CHAR, string for STRING/RAW_STRING
	Pos    Position
}

func (t Token) String() string {
	if t.Lexeme != "" {
		return t.Lexeme
	}
	return tokenName(t.Type)
}

var tokenNames = map[TokenType]string{
	ILLEGAL: "ILLEGAL", EOF: "EOF",
	IDENT: "IDENT", INT: "INT", FLOAT: "FLOAT", CHAR: "CHAR",
	STRING: "STRING", RAW_STRING: "RAW_STRING",
	PLUS: "+", MINUS: "-", STAR: "*", SLASH: "/", PERCENT: "%",
	AMP: "&", PIPE: "|", CARET: "^", LSHIFT: "<<", RSHIFT: ">>", AND_NOT: "&^",
	PLUS_EQ: "+=", MINUS_EQ: "-=", STAR_EQ: "*=", SLASH_EQ: "/=", PERCENT_EQ: "%=",
	AMP_EQ: "&=", PIPE_EQ: "|=", CARET_EQ: "^=", LSHIFT_EQ: "<<=", RSHIFT_EQ: ">>=", ANDNOT_EQ: "&^=",
	LAND: "&&", LOR: "||", INC: "++", DEC: "--",
	ASSIGN: "=", DEFINE: ":=", NOT: "!", TILDE: "~",
	EQ: "==", NEQ: "!=", LT: "<", GT: ">", LEQ: "<=", GEQ: ">=",
	LPAREN: "(", LBRACK: "[", LBRACE: "{",
	RPAREN: ")", RBRACK: "]", RBRACE: "}",
	COMMA: ",", DOT: ".", SEMICOLON: ";", COLON: ":", ELLIPSIS: "...", ARROW: "<-",
	BREAK: "break", CASE: "case", CONST: "const", CONTINUE: "continue",
	DEFAULT: "default", DEFER: "defer", ELSE: "else", FALLTHROUGH: "fallthrough",
	FOR: "for", FUNC: "func", GO: "go", GOTO: "goto", IF: "if",
	IMPORT: "import", INTERFACE: "interface", MAP: "map", PACKAGE: "package",
	RANGE: "range", RETURN: "return", SELECT: "select", STRUCT: "struct",
	SWITCH: "switch", TYPE: "type", VAR: "var",
	DO: "do", WHILE: "while", SIZEOF: "sizeof", TYPEDEF: "typedef",
	UNION: "union", ENUM: "enum", EXTERN: "extern", STATIC: "static", VOID: "void",
}

func tokenName(t TokenType) string {
	if s, ok := tokenNames[t]; ok {
		return s
	}
	return "UNKNOWN"
}

func (t TokenType) String() string { return tokenName(t) }

// IsAssign reports whether the token is one of `=` or a compound assignment.
func (t TokenType) IsAssign() bool {
	switch t {
	case ASSIGN, DEFINE,
		PLUS_EQ, MINUS_EQ, STAR_EQ, SLASH_EQ, PERCENT_EQ,
		AMP_EQ, PIPE_EQ, CARET_EQ, LSHIFT_EQ, RSHIFT_EQ, ANDNOT_EQ:
		return true
	}
	return false
}
