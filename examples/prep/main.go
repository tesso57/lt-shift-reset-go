// Example prep demonstrates that arbitrary computation can sit to the
// left of cc.Shift in the return expression. cctool hoists the left
// subexpression to a temp var, so even though k is called many times,
// the pre-Shift computation runs exactly once.
package main

import (
	"fmt"

	"github.com/tesso57/lt-shift-reset-go/cc"
)

var aCount, bCount int

func A() int { aCount++; fmt.Println("[A] runs"); return 1 }
func B() int { bCount++; fmt.Println("[B] runs"); return 10 }

func main() {
	x := cc.Reset(func() int {
		return A() + B() + cc.Shift(func(k func(int) int) int {
			return k(0) + k(100) + k(1000)
		})
	})
	// A()+B() = 11 (一度だけ)
	// k(v) = 11 + v
	// k(0)+k(100)+k(1000) = 11 + 111 + 1011 = 1133
	fmt.Printf("x = %d (want 1133)\n", x)
	fmt.Printf("A called %d times (want 1)\n", aCount)
	fmt.Printf("B called %d times (want 1)\n", bCount)
}
