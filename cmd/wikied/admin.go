package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

const (
	verifyUsage  = "usage: wikied verify"
	rebuildUsage = "usage: wikied rebuild"
)

// runVerify checks repository integrity and reports ok when no issues are
// found.
func runVerify(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, verifyUsage)
		return nil
	}
	if err != nil {
		return err
	}
	if len(fs.Args()) != 0 {
		return errors.New(verifyUsage)
	}
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	err = r.Verify()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, "ok")
	return err
}

// runRebuild reconstructs derived tables from the revision log.
func runRebuild(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("rebuild", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, rebuildUsage)
		return nil
	}
	if err != nil {
		return err
	}
	if len(fs.Args()) != 0 {
		return errors.New(rebuildUsage)
	}
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	err = r.Rebuild()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, "rebuilt")
	return err
}
