package main

import "fmt"

type Point struct {
	x, y int
}

func sumArr(a [5]int) int {
	var total int = 0
	for i := 0; i < 5; i++ {
		total += a[i]
	}
	return total
}

func main() {
	var arr [5]int
	for i := 0; i < 5; i++ {
		arr[i] = i * i
	}
	var p Point
	p.x = 3
	p.y = 4
	fmt.Printf("sum=%d origin=(%d,%d)\n", sumArr(arr), p.x, p.y)
}
