// Command cctool is a Go toolchain wrapper for use with `go build -toolexec`.
// It intercepts calls to `compile`, rewrites .go source files containing
// cc.Reset / cc.Shift via package transform, and hands the rewritten files
// to the underlying compiler. Other tools (link, asm, vet, ...) pass through
// unchanged.
//
// Environment variables:
//
//	CCTOOL_DUMP=<dir>     If set, copies each rewritten .go file to
//	                      <dir>/<import-path>/<file>.go for inspection.
//	CCTOOL_VERBOSE=1      Logs each rewrite to stderr: "cctool: rewrote
//	                      <orig> → <temp> [dump=<dump>]".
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
//
// If CCTOOL_DUMP is set, rewritten files are also copied under
// <dump>/<import-path>/<basename> for inspection.
func rewriteCompileArgs(args []string) ([]string, error) {
	dump := os.Getenv("CCTOOL_DUMP")
	verbose := os.Getenv("CCTOOL_VERBOSE") != ""
	importPath := os.Getenv("TOOLEXEC_IMPORTPATH")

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

		var dumpPath string
		if dump != "" {
			pkgDir := dump
			if importPath != "" {
				pkgDir = filepath.Join(dump, filepath.FromSlash(importPath))
			}
			if err := os.MkdirAll(pkgDir, 0o755); err != nil {
				return nil, fmt.Errorf("CCTOOL_DUMP mkdir: %w", err)
			}
			dumpPath = filepath.Join(pkgDir, filepath.Base(a))
			if err := os.WriteFile(dumpPath, rewritten, 0o644); err != nil {
				return nil, fmt.Errorf("CCTOOL_DUMP write: %w", err)
			}
		}
		if verbose {
			if dumpPath != "" {
				fmt.Fprintf(os.Stderr, "cctool: rewrote %s → %s [dump=%s]\n", a, newPath, dumpPath)
			} else {
				fmt.Fprintf(os.Stderr, "cctool: rewrote %s → %s\n", a, newPath)
			}
		}
	}
	return out, nil
}

func die(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(2)
}
