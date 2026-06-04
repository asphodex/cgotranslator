package main

import "fmt"

func main() {
	var n int
	sum := 0
	fmt.Scanf("%d", &n)
	i := 1
	for i <= n {
		sum += i
		i++
	}
	fmt.Printf("sum = %d\n", sum)
}
