package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/imagvfx/wikied"
)

const (
	logUsage  = "usage: wikied log [-id page-id] [-limit n] [-offset n] [slug]"
	showUsage = "usage: wikied show <rev-hash>"
)

// runLog prints page revision history or global recent changes from newest to
// oldest.
func runLog(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("log", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagID string
	var flagLimit, flagOffset int
	fs.StringVar(&flagID, "id", "", "page id")
	fs.IntVar(&flagLimit, "limit", -1, "maximum number of revisions")
	fs.IntVar(&flagOffset, "offset", 0, "number of revisions to skip")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, logUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if flagID != "" && len(rest) != 0 {
		return errors.New(logUsage)
	}
	if len(rest) > 1 {
		return errors.New(logUsage)
	}
	var slug string
	if len(rest) == 1 {
		slug, err = wikied.NormalizeSlug(rest[0])
		if err != nil {
			return err
		}
	}
	// Open repository and query revisions.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	var revs []wikied.Revision
	if flagID != "" {
		revs, err = r.History(flagID, flagLimit, flagOffset)
	} else if slug != "" {
		var p wikied.Page
		p, err = r.Get(slug)
		if err != nil {
			return err
		}
		revs, err = r.History(p.PageID, flagLimit, flagOffset)
	} else {
		revs, err = r.Changes(flagLimit, flagOffset)
	}
	if err != nil {
		return err
	}
	// Print one tab-separated line per revision.
	for _, rev := range revs {
		_, err = fmt.Fprintf(
			stdout,
			"%s\t%s\t%s\t%s\t%s\n",
			rev.RevHash,
			rev.Time.UTC().Format(time.RFC3339),
			rev.Op,
			rev.Slug,
			rev.Author,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// runShow prints a revision's header lines and, if present, its body text.
func runShow(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, showUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 1 {
		return errors.New(showUsage)
	}
	// Open repository and fetch revision and text.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	rev, err := r.Revision(rest[0])
	if err != nil {
		return err
	}
	var body string
	if rev.TextHash != "" {
		body, err = r.Text(rev.TextHash)
		if err != nil {
			return err
		}
	}
	// Print header and optional body.
	_, err = fmt.Fprintf(
		stdout,
		"page %s\nparent %s\nop %s\nslug %s\ntext %s\nauthor %s\ntime %s\n",
		rev.PageID,
		rev.ParentHash,
		rev.Op,
		rev.Slug,
		rev.TextHash,
		rev.Author,
		rev.Time.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return err
	}
	if rev.TextHash == "" {
		return nil
	}
	_, err = io.WriteString(stdout, "\n"+body)
	return err
}
