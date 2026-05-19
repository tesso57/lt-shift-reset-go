// Example multi demonstrates mixed operators (-, +) and three-way branching
// by calling the captured continuation three times.
package main

import (
	"fmt"

	"github.com/tesso57/lt-shift-reset-go/cc"
)

func main() {
	x := cc.Reset(func() int {
		return 100 - cc.Shift(func(k func(int) int) int {
			return k(10) + k(20) + k(30)
		})
	})
	// k(v) = 100 - v: k(10)=90, k(20)=80, k(30)=70.
	// shift body returns 90 + 80 + 70 = 240.
	fmt.Printf("x = %d (want 240)\n", x)
}
