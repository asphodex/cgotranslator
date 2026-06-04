# Спецификация общего IR

IR (intermediate representation) — единое внутреннее представление, через
которое идут оба пайплайна. Front-end-ы (`gotoir`, `ctoir`) приводят свои
AST к IR; back-end-ы (`cgen`, `gogen`) принимают IR и печатают целевой код.

Принцип: IR должен **выражать обе подмножества языков, не привязываясь к
синтаксису ни одного**. Любое решение «как это записать» делается на стадии
codegen, не в IR.

Узлы определены в [`internal/ir/nodes.go`](../internal/ir/nodes.go).
Типы — в [`internal/ir/types.go`](../internal/ir/types.go). Таблица символов
(для семантического анализа) — в [`internal/ir/symtab.go`](../internal/ir/symtab.go).

## Корневой узел

### `Program`
```
Package string    // "main" из `package main`, либо "" если источник — C
Decls   []Decl    // все top-level декларации
```

## Декларации

| Узел           | Поля                                                                | Семантика                                                                                              |
| -------------- | ------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `FuncDecl`     | `Name`, `Params []*Param`, `ReturnType Type`, `Body *Block`         | Объявление или определение функции. `Body == nil` — прототип (только из C-входа).                      |
| `Param`        | `Name`, `Type`                                                      | Параметр функции. `Name == ""` допустимо в прототипах.                                                  |
| `VarDecl`      | `Name`, `Type`, `Init Expr`, `IsGlobal`, `IsConst`                  | Объявление переменной. `Type == nil` означает «вывести из инициализатора»; semantic пасс это закрывает. |
| `StructDecl`   | `Name`, `Fields []*Field`                                           | Объявление структурного типа.                                                                          |
| `Field`        | `Name`, `Type`                                                      | Поле структуры.                                                                                        |
| `TypeDecl`     | `Name`, `Underlying Type`                                           | Алиас: `type Name = Underlying` (Go) или `typedef Underlying Name` (C).                                |

## Типы

| Узел         | Поля                                  | Описание                                                                                  |
| ------------ | ------------------------------------- | ----------------------------------------------------------------------------------------- |
| `BasicType`  | `Kind`, `Bits`, `Unsigned`            | Примитив (int/float/char/bool/string/void). `Bits == 0` — «умолчание языка» (Go `int`, C `int`). |
| `ArrayType`  | `Elem Type`, `Size int`               | Массив фиксированного размера.                                                            |
| `StructType` | `Name string`, `Fields []*Field`      | Структурный тип; обычно ссылается на `StructDecl` через имя.                              |
| `NamedType`  | `Name string`, `Underlying Type`      | Именованный алиас. `Underlying` заполняется на семантической стадии.                      |
| `FuncType`   | `Params []Type`, `Result Type`        | Тип функции (используется как тип символа `SymFunc`).                                     |

`BasicKind`: `KindVoid`, `KindBool`, `KindInt`, `KindFloat`, `KindChar`,
`KindString`.

### Таблица соответствия типов

См. отдельный документ [`type_mapping.md`](type_mapping.md).

## Утверждения

| Узел           | Поля                                                              | Заметка                                                                                                                          |
| -------------- | ----------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `Block`        | `Stmts []Stmt`                                                    |                                                                                                                                  |
| `IfStmt`       | `Init Stmt`, `Cond Expr`, `Then *Block`, `Else *Block`            | `Init` — Go-стиль `if x := f(); cond`. C-стороне `cgen` оборачивает в внешний блок, чтобы скоп init'а был ограничен.              |
| `ForStmt`      | `Init Stmt`, `Cond Expr`, `Post Stmt`, `Body *Block`              | Полная форма с тремя частями; любая часть может быть `nil`.                                                                       |
| `WhileStmt`    | `Cond Expr`, `Body *Block`                                        | Отдельный узел — `cgen` печатает `while (...)`, `gogen` — `for cond { … }`.                                                       |
| `DoWhileStmt`  | `Cond Expr`, `Body *Block`                                        | `cgen` печатает `do { … } while (…);`. `gogen` эмулирует через `for { …; if !cond { break } }`.                                  |
| `ReturnStmt`   | `Value Expr`                                                      | `Value == nil` — bare `return`.                                                                                                  |
| `BreakStmt`    |                                                                   |                                                                                                                                  |
| `ContinueStmt` |                                                                   |                                                                                                                                  |
| `AssignStmt`   | `Target`, `Value Expr`, `Op AssignOp`                             | `Op` покрывает `=` и все compound-операторы.                                                                                      |
| `IncDecStmt`   | `Target Expr`, `Inc bool`                                         | `x++` / `x--` поднятые с уровня выражения.                                                                                        |
| `ExprStmt`     | `X Expr`                                                          | Выражение со side-effects (typically a call).                                                                                    |
| `DeclStmt`     | `Decl Decl`                                                       | Локальное объявление (var, typedef).                                                                                              |
| `PrintStmt`    | `Format string`, `Args []Expr`, `Newline bool`                    | Лифт `printf` / `fmt.Println` / `fmt.Printf`. `Format == ""` → `Println`/`Print`; иначе `Printf`. `Newline` — добавлен ли '\n'.   |
| `ScanStmt`     | `Format string`, `Targets []Expr`                                 | Лифт `scanf` / `fmt.Scan` / `fmt.Scanf`. Targets хранят сам lvalue, без `&` — back-end ставит `&` или Go-style `fmt.Scan(&x)` сам. |

### `AssignOp`

```
AssignSimple   = ;       AssignAdd  +=     AssignSub  -=     AssignMul  *=
AssignDiv      /=        AssignMod  %=     AssignBitAnd  &=  AssignBitOr  |=
AssignBitXor   ^=        AssignShl  <<=    AssignShr  >>=
```

## Выражения

Каждый `Expr` имеет метод `ExprType() Type`. До семантического прохода многие
типы равны `nil`; semantic пасс заполняет их и связывает `Ident.Sym` с
символами из таблицы.

| Узел           | Поля                                              | Описание                                                                                                                  |
| -------------- | ------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| `Ident`        | `Name`, `Type`, `Sym *Symbol`                     | Использование имени. `Sym` ставит semantic-пасс.                                                                          |
| `Literal`      | `Kind`, `Value any`, `Type`                       | `Kind`: `LitInt` / `LitFloat` / `LitBool` / `LitString` / `LitChar` / `LitNil`.                                            |
| `BinaryExpr`   | `Op BinOp`, `Left`, `Right Expr`, `Type`          | `Op` см. ниже.                                                                                                            |
| `UnaryExpr`    | `Op UnOp`, `Operand Expr`, `Type`                 | `+`, `-`, `!`, `^` (битовое НЕ).                                                                                          |
| `CallExpr`     | `Func Expr`, `Args []Expr`, `Type`                | Также используется для type-conversion `T(x)` — semantic-пасс распознаёт по символу.                                       |
| `IndexExpr`    | `Array`, `Index Expr`, `Type`                     | `a[i]`.                                                                                                                   |
| `MemberExpr`   | `Object Expr`, `Field string`, `Type`             | `obj.field` (и `p->field` из C, без отдельного флага — поинтеры вне подмножества).                                          |
| `CastExpr`     | `Expr Expr`, `Type Type`                          | Явная конверсия типов. Появляется как из источника, так и из semantic-вставок для неявных приведений.                       |
| `CompositeLit` | `Type Type`, `Keys []string`, `Elts []Expr`       | Литерал структуры или массива. `Keys[i]` — имя поля при keyed-форме; пустой `Keys[i]` (или nil-слайс) — positional.        |

### `BinOp`
```
BinAdd  +    BinSub  -    BinMul  *    BinDiv  /    BinMod  %
BinEq   ==   BinNeq  !=   BinLt   <    BinLeq  <=   BinGt   >    BinGeq  >=
BinAnd  &&   BinOr   ||
BinBitAnd &  BinBitOr |   BinBitXor ^  BinShl  <<   BinShr  >>
```

### `UnOp`
```
UnPlus  +    UnMinus -    UnNot   !    UnBitNot ~
```

## Таблица символов

В `internal/ir/symtab.go`:
```go
type Scope struct { parent *Scope; symbols map[string]*Symbol }
type Symbol struct { Name string; Kind SymbolKind; Type Type; Decl any }
type SymbolKind = SymVar | SymConst | SymFunc | SymType | SymParam
```

Используется только семантическим проходом (`internal/semantic`). Front-end-ы
оставляют все `Ident.Sym == nil`.

## Утилиты

- `ir.Dump(w, prog)` — печатает дерево в человекочитаемом виде. Используется
  CLI-флагом `-dump-ir`.

## Гарантии после семантического прохода

После `semantic.Analyze(prog)` успешного завершения:

1. Каждый `Ident`, ссылающийся на объявленную переменную/параметр/функцию/тип,
   имеет `Sym != nil` и `Type != nil`. Встроенные имена (`_`, `len`, …)
   остаются с `Sym == nil` — это нормально.
2. Каждое `BinaryExpr`, `UnaryExpr`, `CallExpr`, `IndexExpr`, `MemberExpr`,
   `CastExpr`, `CompositeLit` имеет осмысленный `Type`.
3. `NamedType.Underlying` заполнен для всех видимых типов.
4. Все ошибки (необъявленные имена, несоответствие типов, break/continue вне
   цикла, return-значение vs возврат функции) собраны в `errors.List`.
