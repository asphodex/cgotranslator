#include <stdio.h>

double area(double r) {
    return 3.14159 * r * r;
}

int main(void) {
    double r = 2.5;
    printf("area = %f\n", area(r));
    return 0;
}
