export const examples = [
  [
    'c',
    'Сумма двух чисел',
    `#include <stdio.h>

int add(int a, int b) {
    return a + b;
}

int main(void) {
    int result = add(3, 5);
    printf("Sum = %d\\n", result);
    return 0;
}`,
  ],
  [
    'c',
    'Цикл и ввод данных',
    `#include <stdio.h>

int main(void) {
    int n;
    scanf("%d", &n);
    int sum = 0;
    while (n > 0) {
        sum += n;
        n--;
    }
    printf("Sum = %d\\n", sum);
    return 0;
}`,
  ],
  [
    'c',
    'Площадь круга',
    `#include <stdio.h>

double area(double r) {
    return 3.14159 * r * r;
}

int main(void) {
    printf("Area = %f\\n", area(2.5));
    return 0;
}`,
  ],
  [
    'go',
    'Приветствие',
    `package main

import "fmt"

func main() {
    fmt.Println("Hello, world!")
}`,
  ],
  [
    'go',
    'Факториал',
    `package main

import "fmt"

func factorial(n int) int {
    if n <= 1 {
        return 1
    }
    return n * factorial(n - 1)
}

func main() {
    fmt.Printf("5! = %d\\n", factorial(5))
}`,
  ],
  [
    'go',
    'Структура и массив',
    `package main

import "fmt"

type Point struct {
    x, y int
}

func main() {
    var p Point
    p.x = 3
    p.y = 4
    var a [2]int
    a[0] = p.x
    a[1] = p.y
    fmt.Printf("%d\\n", a[0] + a[1])
}`,
  ],
  [
    'go',
    'Ошибка семантики',
    `package main

func square(n int) int {
    return n * x
}`,
  ],
];
