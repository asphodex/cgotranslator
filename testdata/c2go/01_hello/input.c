#include <stdio.h>

typedef struct Point {
    int x;
    int y;
} Point;

int factorial(int n) {
    if (n <= 1) return 1;
    return n * factorial(n - 1);
}

int main(void) {
    Point p;
    p.x = 3;
    p.y = 4;
    int arr[5];
    for (int i = 0; i < 5; i++) {
        arr[i] = i * i;
    }
    printf("hello %d\n", factorial(5));
    return 0;
}
