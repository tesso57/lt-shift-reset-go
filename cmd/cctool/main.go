// Command cctool is a Go toolchain wrapper for use with `go build -toolexec`.
// It intercepts calls to `compile`, rewrites .go source files containing
// cc.Reset / cc.Shift via package transform, and hands the rewritten files
// to the underlying compiler. Other tools (link, asm, vet, ...) pass through
// unchanged.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tesso57/lt-shift-reset-go/internal/transform"
)

func main() {
	if len(os.Args) < 2 {
		die("usage: cctool <tool> [args...]")
	}
	toolPath := os.Args[1]
	toolArgs := os.Args[2:]

	if filepath.Base(toolPath) == "compile" {
		rewritten, err := rewriteCompileArgs(toolArgs)
		if err != nil {
			die("cctool: %v", err)
		}
		toolArgs = rewritten
	}

	cmd := exec.Command(toolPath, toolArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			os.Exit(ee.ExitCode())
		}
		die("cctool: exec failed: %v", err)
	}
}

// rewriteCompileArgs scans args for positional .go files, runs the transform
// on each, writes rewritten copies to a fresh temp dir, and substitutes
// their paths back into args. Untouched files (no cc.* references) are
// passed through unchanged.
func rewriteCompileArgs(args []string) ([]string, error) {
	out := append([]string(nil), args...)
	var workDir string
	for i, a := range out {
		if strings.HasPrefix(a, "-") || !strings.HasSuffix(a, ".go") {
			continue
		}
		rewritten, ok, err := transform.RewriteFile(a)
		if err != nil {
			return nil, fmt.Errorf("transform %s: %w", a, err)
		}
		if !ok {
			continue
		}
		if workDir == "" {
			workDir, err = os.MkdirTemp("", "cctool-")
			if err != nil {
				return nil, err
			}
		}
		newPath := filepath.Join(workDir, filepath.Base(a))
		if err := os.WriteFile(newPath, rewritten, 0o644); err != nil {
			return nil, err
		}
		out[i] = newPath
	}
	return out, nil
}

func die(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(2)
}
