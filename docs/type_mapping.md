# Соответствие типов C ↔ Go ↔ IR

Это рабочая таблица для всех трёх сторон. Любое расхождение между фактом и
этим документом — баг (доку или транслятор).

## Базовые типы

| C тип            | Go тип    | IR-представление                                         | Заметки                                          |
| ---------------- | --------- | -------------------------------------------------------- | ------------------------------------------------ |
| `void`           | (нет)     | `BasicType{Kind:KindVoid}`                               | В Go отсутствие возвращаемого значения.          |
| `_Bool` / `bool` | `bool`    | `BasicType{Kind:KindBool}`                               | C использует `<stdbool.h>`.                       |
| `char`           | `byte`    | `BasicType{Kind:KindChar, Bits:8}`                       |                                                  |
| `signed char`    | `int8`    | `BasicType{Kind:KindInt, Bits:8}`                        |                                                  |
| `unsigned char`  | `byte`    | `BasicType{Kind:KindChar, Bits:8, Unsigned:true}`        |                                                  |
| `short`          | `int16`   | `BasicType{Kind:KindInt, Bits:16}`                       |                                                  |
| `unsigned short` | `uint16`  | `BasicType{Kind:KindInt, Bits:16, Unsigned:true}`        |                                                  |
| `int`            | `int`     | `BasicType{Kind:KindInt}` (`Bits == 0` — «умолчание»)     | На большинстве платформ 32-битное.                |
| `unsigned int`   | `uint`    | `BasicType{Kind:KindInt, Unsigned:true}`                 |                                                  |
| `long`           | `int64`   | `BasicType{Kind:KindInt, Bits:64}`                       | В нашем подмножестве выбран 64-битный вариант.    |
| `long long`      | `int64`   | `BasicType{Kind:KindInt, Bits:64}`                       |                                                  |
| `int8_t`         | `int8`    | `BasicType{Kind:KindInt, Bits:8}`                        |                                                  |
| `int16_t`        | `int16`   | `BasicType{Kind:KindInt, Bits:16}`                       |                                                  |
| `int32_t`        | `int32`   | `BasicType{Kind:KindInt, Bits:32}`                       |                                                  |
| `int64_t`        | `int64`   | `BasicType{Kind:KindInt, Bits:64}`                       |                                                  |
| `uint8_t`        | `uint8`   | `BasicType{Kind:KindInt, Bits:8, Unsigned:true}`         |                                                  |
| `uint16_t`       | `uint16`  | `BasicType{Kind:KindInt, Bits:16, Unsigned:true}`        |                                                  |
| `uint32_t`       | `uint32`  | `BasicType{Kind:KindInt, Bits:32, Unsigned:true}`        |                                                  |
| `uint64_t`       | `uint64`  | `BasicType{Kind:KindInt, Bits:64, Unsigned:true}`        |                                                  |
| `size_t`         | `uint64`  | `BasicType{Kind:KindInt, Bits:64, Unsigned:true}`        | Принят 64-битный без анализа платформы.           |
| `float`          | `float32` | `BasicType{Kind:KindFloat, Bits:32}`                     |                                                  |
| `double`         | `float64` | `BasicType{Kind:KindFloat, Bits:64}`                     |                                                  |
| `const char*`    | `string`  | `BasicType{Kind:KindString}`                             | Только строковые литералы; общие указатели — нет. |

## Составные типы

| Конструкция                  | C                          | Go                          | IR                                                       |
| ---------------------------- | -------------------------- | --------------------------- | -------------------------------------------------------- |
| Массив фикс. размера         | `int a[N]`                 | `[N]int`                    | `ArrayType{Elem:Int(), Size:N}`                          |
| Многомерный                  | `int a[N][M]`              | `[N][M]int`                 | `ArrayType{Elem:ArrayType{Elem:Int(), Size:M}, Size:N}`  |
| Структура                    | `struct Tag { int x; }`    | `type Tag struct{ x int }`  | `StructDecl{Name:"Tag", Fields:[{x, int}]}`             |
| Typedef-имя                  | `typedef int Score;`       | `type Score int`            | `TypeDecl{Name:"Score", Underlying:Int()}`              |
| `typedef struct Tag{…} Tag;` | (как выше)                 | `type Tag struct{…}`        | Один `StructDecl` (если имя совпадает с тэгом)           |

## Литералы

| C                  | Go              | IR                                                |
| ------------------ | --------------- | ------------------------------------------------- |
| `42`               | `42`            | `Literal{LitInt, int64(42), Int()}`               |
| `0x2A`             | `0x2A`          | `Literal{LitInt, int64(42), Int()}`               |
| `0b1010`           | (нет в Go ≤1.12)| `Literal{LitInt, int64(10), Int()}`               |
| `3.14`             | `3.14`          | `Literal{LitFloat, 3.14, Float64()}`              |
| `1.0f`             | `float32(1.0)`  | `Literal{LitFloat, 1.0, Float64()}` + CastExpr    |
| `'a'`              | `'a'`           | `Literal{LitChar, rune('a'), Char()}`             |
| `"hi"`             | `"hi"`          | `Literal{LitString, "hi", String_()}`             |
| `NULL`             | `nil`           | `Literal{LitNil}`                                 |
| `true` / `false`   | `true`/`false`  | `Literal{LitBool, true/false, Bool()}`            |

`true`/`false` в C-парсере уходят как `IDENT`; ctoir распознаёт имена и
переводит их в булевы литералы.

## I/O — особые узлы

| Источник                          | IR                                                         | Целевая печать                          |
| --------------------------------- | ---------------------------------------------------------- | --------------------------------------- |
| `printf("fmt", args...)`          | `PrintStmt{Format:"fmt", Args:..., Newline:false}`         | C: `printf(...)`. Go: `fmt.Printf(...)` |
| `fmt.Printf("fmt", args...)`      | то же                                                      | то же                                   |
| `fmt.Println(args...)`            | `PrintStmt{Format:"", Args:..., Newline:true}`             | Go: `fmt.Println(...)`. C: генерируется формат + `\n` |
| `fmt.Print(args...)`              | `PrintStmt{Format:"", Args:..., Newline:false}`            | Go: `fmt.Print(...)`. C: без `\n`        |
| `puts("s")`                       | `PrintStmt{Format:"%s", Args:["s"], Newline:true}`         | (как выше)                              |
| `scanf("fmt", &x, ...)`           | `ScanStmt{Format:"fmt", Targets:[x, ...]}`                 | C: `scanf("fmt", &x, ...)`. Go: `fmt.Scanf("fmt", &x, ...)` |
| `fmt.Scan(&x, ...)`               | `ScanStmt{Format:"", Targets:[x, ...]}`                    | Go: `fmt.Scan(&x, ...)`. C: формат генерируется |
| `fmt.Scanf("fmt", &x, ...)`       | `ScanStmt{Format:"fmt", Targets:[x, ...]}`                 | то же                                   |

Front-end-ы (`gotoir`/`ctoir`) намеренно стирают `&` у scan-targets — IR
оперирует самим lvalue, а back-end добавляет `&` обратно.

## Приведения

В C многое приводится неявно. Семантический проход (`internal/semantic`)
проверяет совместимость; если разрешено, **в IR это остаётся как есть** — то
есть IR не вставляет автоматические `CastExpr`. Это упрощение по сравнению с
TASK.md; back-end вставляет конверсию на печати, когда целевой язык требует
её явно (например, для Go).

Явные конверсии (`(int)x` в C, `int(x)` в Go) парсятся в `CastExpr` напрямую.

## Что **не** поддерживается

- Указатели (`*T`) — парсер их видит и шумит ошибкой; в IR не доходят.
- `union`, `enum`, битовые поля — out-of-subset.
- Глобальные переменные с нестатическими инициализаторами в Go (Go разрешает,
  но в подмножестве — только const-выражения).
- Multiple return values в Go (только 0 или 1 результат).
- Срезы (`[]T`) в Go — только фиксированные массивы.
- Интерфейсы, методы, замыкания, горутины, каналы, `defer` — все вне подмножества.
- Препроцессор C кроме `#include` — лексер съедает любую `#`-строку, ничего не определяя.
