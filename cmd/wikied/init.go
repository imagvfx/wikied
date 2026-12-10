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

const initUsage = "usage: wikied init [dir]"

// runInit creates a new .wikied repository in the target directory.
// It uses the current directory when no path argument is given.
func runInit(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, initUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) > 1 {
		return errors.New(initUsage)
	}
	dir := "."
	if len(rest) == 1 {
		dir = rest[0]
	}
	err = os.Mkdir(dir, 0755)
	if err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	r, err := wikied.Init(dir)
	if err != nil {
		return err
	}
	err = r.Close()
	if err != nil {
		return err
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "initialized %s\n", filepath.Join(absDir, ".wikied"))
	return err
}
