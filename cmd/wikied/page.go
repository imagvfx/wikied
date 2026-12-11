package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/imagvfx/wikied"
)

const (
	createUsage = "usage: wikied create [-author name] [-file path] <slug>"
	getUsage    = "usage: wikied get <slug>"
)

// runCreate creates a new page from stdin or a file after normalizing the slug.
func runCreate(args []string, stdin io.Reader, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagAuthor, flagFile string
	fs.StringVar(&flagAuthor, "author", "", "author name")
	fs.StringVar(&flagFile, "file", "", "read body from file")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, createUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 1 {
		return errors.New(createUsage)
	}
	// Normalize slug and author.
	slug, err := wikied.NormalizeSlug(rest[0])
	if err != nil {
		return err
	}
	author, err := resolveAuthor(flagAuthor)
	if err != nil {
		return err
	}
	// Open repository and read body.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	body, err := readBody(flagFile, stdin)
	if err != nil {
		return err
	}
	// Create page and report result.
	rev, err := r.Create(slug, body, author)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "created %s %s\n", rev.Slug, rev.RevHash)
	return err
}

func readBody(filePath string, stdin io.Reader) (string, error) {
	if filePath == "" || filePath == "-" {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// runGet writes the current body of a page to stdout after normalizing the
// slug.
func runGet(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("get", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, getUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 1 {
		return errors.New(getUsage)
	}
	// Normalize slug and fetch page.
	slug, err := wikied.NormalizeSlug(rest[0])
	if err != nil {
		return err
	}
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	p, err := r.Get(slug)
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, p.Body)
	return err
}
