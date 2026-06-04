package ir

import "fmt"

type Type interface {
	typeNode()
	String() string
}

type BasicKind int

const (
	KindInvalid BasicKind = iota
	KindVoid
	KindBool
	KindInt
	KindFloat
	KindChar // byte/rune in Go, char in C
	KindString
)

// BasicType represents primitive numeric / boolean / string types.
//
// Bits == 0 means "default for the language" (e.g. Go `int`, C `int`).
// Unsigned only meaningful for integer kinds (currently C-side; Go subset
// stays signed in stage 1).
type BasicType struct {
	Kind     BasicKind
	Bits     int
	Unsigned bool
}

func (*BasicType) typeNode() {}
func (b *BasicType) String() string {
	switch b.Kind {
	case KindVoid:
		return "void"
	case KindBool:
		return "bool"
	case KindInt:
		if b.Bits == 0 {
			if b.Unsigned {
				return "uint"
			}
			return "int"
		}
		if b.Unsigned {
			return fmt.Sprintf("uint%d", b.Bits)
		}
		return fmt.Sprintf("int%d", b.Bits)
	case KindFloat:
		if b.Bits == 0 {
			return "float"
		}
		return fmt.Sprintf("float%d", b.Bits)
	case KindChar:
		return "char"
	case KindString:
		return "string"
	}
	return "<invalid>"
}

type ArrayType struct {
	Elem Type
	Size int
}

func (*ArrayType) typeNode() {}
func (a *ArrayType) String() string {
	return fmt.Sprintf("[%d]%s", a.Size, a.Elem.String())
}

type StructType struct {
	Name   string
	Fields []*Field
}

func (*StructType) typeNode() {}
func (s *StructType) String() string {
	if s.Name != "" {
		return "struct " + s.Name
	}
	return "struct{...}"
}

type FuncType struct {
	Params []Type
	Result Type
}

func (*FuncType) typeNode() {}
func (f *FuncType) String() string {
	out := "func("
	for i, p := range f.Params {
		if i > 0 {
			out += ", "
		}
		out += p.String()
	}
	out += ")"
	if f.Result != nil {
		out += " " + f.Result.String()
	}
	return out
}

// NamedType is a user-defined type alias from `type Foo struct{...}` or
// `typedef`. Underlying may be any Type.
type NamedType struct {
	Name       string
	Underlying Type
}

func (*NamedType) typeNode()        {}
func (n *NamedType) String() string { return n.Name }

// Common constructors
func Int() *BasicType     { return &BasicType{Kind: KindInt} }
func Int32() *BasicType   { return &BasicType{Kind: KindInt, Bits: 32} }
func Int64() *BasicType   { return &BasicType{Kind: KindInt, Bits: 64} }
func Float32() *BasicType { return &BasicType{Kind: KindFloat, Bits: 32} }
func Float64() *BasicType { return &BasicType{Kind: KindFloat, Bits: 64} }
func Bool() *BasicType    { return &BasicType{Kind: KindBool} }
func String_() *BasicType { return &BasicType{Kind: KindString} }
func Char() *BasicType    { return &BasicType{Kind: KindChar} }
func Void() *BasicType    { return &BasicType{Kind: KindVoid} }
