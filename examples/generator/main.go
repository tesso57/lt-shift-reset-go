// Example generator demonstrates yielding intermediate states through
// a delimited continuation. The Shift body acts like a generator:
// it calls k(i) for each yielded value, observes the result coming
// back, and decides whether to yield again.
package main

import (
	"fmt"

	"github.com/tesso57/lt-shift-reset-go/cc"
)

func main() {
	final := cc.Reset(func() int {
		return 100 + cc.Shift(func(k func(int) int) int {
			for i := 1; i <= 3; i++ {
				fmt.Printf("[yield] i=%d\n", i)
				r := k(i)
				fmt.Printf("[back]  r=%d (= 100 + %d)\n", r, i)
			}
			return -1
		})
	})
	fmt.Println("[done]", final)
}
