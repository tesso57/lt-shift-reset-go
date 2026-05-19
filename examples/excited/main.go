// Example excited demonstrates that wrapping a value in `k` multiple times
// composes the surrounding context. Here k(v) = v + "!", so each nested
// call adds another "!".
package main

import (
	"fmt"

	"github.com/tesso57/lt-shift-reset-go/cc"
)

func main() {
	x := cc.Reset(func() string {
		return cc.Shift(func(k func(string) string) string {
			return k(k(k("Hello, World")))
		}) + "!"
	})
	fmt.Println(x) // => Hello, World!!!
}
