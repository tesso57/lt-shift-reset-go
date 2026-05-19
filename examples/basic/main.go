package main

import (
	"fmt"

	"github.com/tesso57/lt-shift-reset-go/cc"
)

func main() {
	x := cc.Reset(func() int {
		return 10 + cc.Shift(func(k func(int) int) int {
			return k(1) + k(2)
		})
	})
	fmt.Println(x) // 23
}
