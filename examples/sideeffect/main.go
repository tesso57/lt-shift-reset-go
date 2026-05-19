package main

import (
	"fmt"

	"github.com/tesso57/lt-shift-reset-go/cc"
)

var (
	sideACount int
	sideBCount int
)

func sideA() int {
	sideACount++
	return 1
}

func sideB() int {
	sideBCount++
	return 100
}

func main() {
	x := cc.Reset(func() int {
		return sideA() + cc.Shift(func(k func(int) int) int {
			return k(1) + k(2)
		}) + sideB()
	})
	// k(v) = sideA_result + v + sideB(): sideA evaluated once, sideB
	// evaluated on every k call.
	// k(1) = 1 + 1 + 100 = 102, k(2) = 1 + 2 + 100 = 103, sum = 205.
	fmt.Printf("x = %d (want 205)\n", x)
	fmt.Printf("sideA called %d times (want 1)\n", sideACount)
	fmt.Printf("sideB called %d times (want 2)\n", sideBCount)
}
