// Package cc provides marker functions for cctool's AST-based transformation
// of delimited continuations (shift/reset). cc.Reset and cc.Shift call sites
// are rewritten by cctool at compile time via -toolexec. See
// docs/shift-reset-ast-transform.md.
//
// This is a placeholder implementation intended to be replaced by
// tesso57's own implementation. Only the public signatures are
// load-bearing for cctool; the runtime semantics here are minimal.
package cc

// Reset runs body and returns its value. After cctool's transformation,
// body no longer contains cc.Shift call sites, so this pass-through is
// sufficient.
func Reset[T any](body func() T) T {
	return body()
}

// Shift captures the surrounding evaluation context up to the enclosing
// cc.Reset as a function k, and calls body(k). cctool rewrites all
// cc.Shift call sites away; if this implementation runs, the build was
// not preprocessed.
func Shift[A, T any](body func(k func(A) T) T) A {
	panic("cc.Shift was not rewritten: build with -toolexec=<path-to-cctool>")
}
