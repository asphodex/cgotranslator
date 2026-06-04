package main

import "fmt"

func factorial(n int) int {
	if n <= 1 {
		return 1
	}
	return n * factorial(n-1)
}

func main() {
	var x int
	fmt.Scan(&x)
	for i := 1; i <= x; i++ {
		fmt.Printf("%d! = %d\n", i, factorial(i))
	}
}
