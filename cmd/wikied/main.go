package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/imagvfx/wikied"
)

const usage = "usage: wikied <command> [args]"

func main() {
	err := run(os.Args[1:], os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "wikied: %v\n", err)
		os.Exit(1)
	}
}

// run parses top-level flags and dispatches the requested subcommand.
func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("wikied", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, usage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return errors.New(usage)
	}
	switch rest[0] {
	case "help":
		fmt.Fprintln(stdout, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q", rest[0])
	}
}

// findRepoRoot walks up from startDir until it finds a directory containing
// .wikied and returns that directory.
// It returns wikied.ErrRepoNotFound if no repository root is found.
func findRepoRoot(startDir string) (string, error) {
	// Validate starting directory.
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}
	startInfo, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !startInfo.IsDir() {
		return "", fmt.Errorf("not a directory: %s", startDir)
	}
	// Walk up parent directories looking for .wikied.
	for {
		info, err := os.Stat(filepath.Join(dir, ".wikied"))
		if err == nil {
			if info.IsDir() {
				return dir, nil
			}
		}
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			// filepath.Dir returns dir itself at the filesystem root.
			return "", wikied.ErrRepoNotFound
		}
		dir = parent
	}
}
