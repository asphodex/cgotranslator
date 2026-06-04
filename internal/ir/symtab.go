package ir

type SymbolKind int

const (
	SymVar SymbolKind = iota
	SymConst
	SymFunc
	SymType
	SymParam
)

type Symbol struct {
	Name string
	Kind SymbolKind
	Type Type
	Decl any // back-reference to the IR declaration (FuncDecl, VarDecl, ...)
}

type Scope struct {
	parent  *Scope
	symbols map[string]*Symbol
}

func NewScope(parent *Scope) *Scope {
	return &Scope{parent: parent, symbols: map[string]*Symbol{}}
}

func (s *Scope) Parent() *Scope { return s.parent }

// Define inserts sym into the current scope. Returns false when a name already
// exists at this level — callers turn that into a "redeclaration" error.
func (s *Scope) Define(sym *Symbol) bool {
	if _, dup := s.symbols[sym.Name]; dup {
		return false
	}
	s.symbols[sym.Name] = sym
	return true
}

// Lookup walks parent scopes until it finds the name or runs out of scopes.
func (s *Scope) Lookup(name string) *Symbol {
	for cur := s; cur != nil; cur = cur.parent {
		if sym, ok := cur.symbols[name]; ok {
			return sym
		}
	}
	return nil
}

// LookupLocal only checks the current scope (no parent walk).
func (s *Scope) LookupLocal(name string) *Symbol {
	return s.symbols[name]
}
