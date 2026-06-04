#include <stdio.h>

int factorial(int n) {
    if (n <= 1) {
        return 1;
    }
    return n * factorial(n - 1);
}

int main(void) {
    int x;
    scanf("%d", &x);
    for (int i = 1; i <= x; i++) {
        printf("%d! = %d\n", i, factorial(i));
    }
    return 0;
}
