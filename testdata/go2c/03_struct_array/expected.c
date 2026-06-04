#include <stdio.h>

typedef struct Point {
    int x;
    int y;
} Point;

int sumArr(int a[5]) {
    int total = 0;
    for (int i = 0; i < 5; i++) {
        total += a[i];
    }
    return total;
}

int main(void) {
    int arr[5];
    for (int i = 0; i < 5; i++) {
        arr[i] = i * i;
    }
    Point p;
    p.x = 3;
    p.y = 4;
    printf("sum=%d origin=(%d,%d)\n", sumArr(arr), p.x, p.y);
    return 0;
}
