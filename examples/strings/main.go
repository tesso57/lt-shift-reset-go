package main

import (
	"fmt"

	"github.com/tesso57/lt-shift-reset-go/cc"
)

func main() {
	x := cc.Reset(func() string {
		return "Hello, " + cc.Shift(func(k func(string) string) string {
			return k("World") + "!"
		})
	})
	fmt.Println(x) // "Hello, World!"
}
