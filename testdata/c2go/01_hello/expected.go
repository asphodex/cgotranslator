package main

import "fmt"

type Point struct {
	x int
	y int
}

func factorial(n int) int {
	if n <= 1 {
		return 1
	}
	return n * factorial(n-1)
}

func main() {
	var p Point
	p.x = 3
	p.y = 4
	var arr [5]int
	for i := 0; i < 5; i++ {
		arr[i] = i * i
	}
	fmt.Printf("hello %d\n", factorial(5))
}
