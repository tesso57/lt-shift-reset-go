package transform

import (
	"strings"
	"testing"
)

// normalize collapses any run of whitespace (including newlines/tabs) into
// a single space so substring assertions work regardless of the printer's
// line-wrap heuristics on synthesized AST nodes.
func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func wantSubstr(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(normalize(got), normalize(want)) {
		t.Errorf("expected substring %q in:\n%s", want, got)
	}
}

func TestSimpleShift(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func F() int {
	return cc.Reset(func() int {
		return 10 + cc.Shift(func(k func(int) int) int {
			return k(1) + k(2)
		})
	})
}
`
	got, changed, err := RewriteSource("x.go", []byte(src))
	if err != nil {
		t.Fatalf("RewriteSource: %v", err)
	}
	if !changed {
		t.Fatal("expected change")
	}
	s := string(got)
	wantSubstr(t, s, "__cc_k :=")
	wantSubstr(t, s, "return 10 + __cc_v")
}

func TestShiftAsWholeReturn(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func F() int {
	return cc.Reset(func() int {
		return cc.Shift(func(k func(int) int) int {
			return k(42)
		})
	})
}
`
	got, _, err := RewriteSource("x.go", []byte(src))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	wantSubstr(t, string(got), "return __cc_v")
}

func TestHoistSideEffect(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func sideA() int { return 1 }
func sideB() int { return 100 }

func F() int {
	return cc.Reset(func() int {
		return sideA() + cc.Shift(func(k func(int) int) int {
			return k(1) + k(2)
		}) + sideB()
	})
}
`
	got, _, err := RewriteSource("x.go", []byte(src))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	s := string(got)
	wantSubstr(t, s, "__cctmp1 := sideA()")
	wantSubstr(t, s, "__cctmp1 + __cc_v + sideB()")
}

func TestShiftOnLeftOfBinop(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func F() int {
	return cc.Reset(func() int {
		return cc.Shift(func(k func(int) int) int {
			return k(1)
		}) + 7
	})
}
`
	got, _, err := RewriteSource("x.go", []byte(src))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	s := string(got)
	wantSubstr(t, s, "return __cc_v + 7")
	if strings.Contains(s, "__cctmp") {
		t.Errorf("did not expect any __cctmp hoist (shift is leftmost), got:\n%s", s)
	}
}

func TestMultipleShiftsRejected(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func F() int {
	return cc.Reset(func() int {
		return cc.Shift(func(k func(int) int) int { return k(1) }) +
			cc.Shift(func(k func(int) int) int { return k(2) })
	})
}
`
	_, _, err := RewriteSource("x.go", []byte(src))
	if err == nil {
		t.Fatal("expected error for multiple shifts")
	}
	if !strings.Contains(err.Error(), "exactly one cc.Shift") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestNoCC(t *testing.T) {
	src := `package main

func F() int { return 42 }
`
	_, changed, err := RewriteSource("x.go", []byte(src))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if changed {
		t.Error("expected no change for file without cc.*")
	}
}

func TestSubtraction(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func F() int {
	return cc.Reset(func() int {
		return 10 - cc.Shift(func(k func(int) int) int {
			return k(3)
		})
	})
}
`
	got, _, err := RewriteSource("x.go", []byte(src))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	wantSubstr(t, string(got), "return 10 - __cc_v")
}

func TestMultiplication(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func F() int {
	return cc.Reset(func() int {
		return 5 * cc.Shift(func(k func(int) int) int {
			return k(3)
		})
	})
}
`
	got, _, err := RewriteSource("x.go", []byte(src))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	wantSubstr(t, string(got), "return 5 * __cc_v")
}

func TestStringConcat(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func F() string {
	return cc.Reset(func() string {
		return "Hello, " + cc.Shift(func(k func(string) string) string {
			return k("World")
		})
	})
}
`
	got, _, err := RewriteSource("x.go", []byte(src))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	s := string(got)
	wantSubstr(t, s, "__cc_v string")
	wantSubstr(t, s, `return "Hello, " + __cc_v`)
}

func TestMixedOperators(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func F() int {
	return cc.Reset(func() int {
		return 2*5 + cc.Shift(func(k func(int) int) int {
			return k(3)
		}) - 1
	})
}
`
	got, _, err := RewriteSource("x.go", []byte(src))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	s := string(got)
	// 2*5 sits left of the Shift inside the inner `+` and hoists to a tmp;
	// `- 1` is right of the outer `-` so it stays in k's body.
	wantSubstr(t, s, "__cctmp1 :=")
	wantSubstr(t, s, "__cc_v - 1")
}

func TestShortCircuitRejected(t *testing.T) {
	src := `package main

import "github.com/tesso57/lt-shift-reset-go/cc"

func F() bool {
	return cc.Reset(func() bool {
		return true && cc.Shift(func(k func(bool) bool) bool {
			return k(true)
		})
	})
}
`
	_, _, err := RewriteSource("x.go", []byte(src))
	if err == nil {
		t.Fatal("expected error for && operator")
	}
	if !strings.Contains(err.Error(), "not supported") {
		t.Errorf("unexpected error: %v", err)
	}
}
