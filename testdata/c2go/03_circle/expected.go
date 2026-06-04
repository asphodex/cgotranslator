package main

import "fmt"

func area(r float64) float64 {
	return 3.14159 * r * r
}

func main() {
	r := 2.5
	fmt.Printf("area = %f\n", area(r))
}
