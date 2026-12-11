package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/imagvfx/wikied"
)

const (
	createUsage = "usage: wikied create [-author name] [-file path] <slug>"
	getUsage    = "usage: wikied get <slug>"
	editUsage   = "usage: wikied edit [-author name] [-file path] <slug>"
	renameUsage = "usage: wikied rename [-author name] <old-slug> <new-slug>"
	deleteUsage = "usage: wikied delete [-author name] <slug>"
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

// runEdit updates an existing page from a file, stdin, or $EDITOR.
func runEdit(args []string, stdin io.Reader, stdout io.Writer) error {
	return runEditWith(args, stdin, stdout, isTerminal)
}

func runEditWith(args []string, stdin io.Reader, stdout io.Writer, checkTTY func(io.Reader) bool) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("edit", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagAuthor, flagFile string
	fs.StringVar(&flagAuthor, "author", "", "author name")
	fs.StringVar(&flagFile, "file", "", "read body from file")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, editUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 1 {
		return errors.New(editUsage)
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
	// Open repository and load current page.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	p, err := r.Get(slug)
	if err != nil {
		return err
	}
	// Read updated body from file, $EDITOR, or stdin.
	var body string
	if flagFile != "" {
		body, err = readBody(flagFile, stdin)
	} else if checkTTY != nil && checkTTY(stdin) {
		body, err = editInEditor(p.Body, stdin, stdout)
	} else {
		body, err = readBody("", stdin)
	}
	if err != nil {
		return err
	}
	// Save revision and report result.
	rev, err := r.Edit(p.PageID, p.HeadRev, body, author)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "edited %s %s\n", rev.Slug, rev.RevHash)
	return err
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// editInEditor writes initial to a temporary file, runs $EDITOR on it, and
// returns the resulting file contents.
func editInEditor(initial string, stdin io.Reader, stdout io.Writer) (string, error) {
	editor := strings.TrimSpace(os.Getenv("EDITOR"))
	if editor == "" {
		return "", errors.New("EDITOR is not set")
	}
	tmp, err := os.CreateTemp("", "wikied-*.md")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	_, err = io.WriteString(tmp, initial)
	if err != nil {
		tmp.Close()
		return "", err
	}
	err = tmp.Close()
	if err != nil {
		return "", err
	}
	cmd := exec.Command("sh", "-c", editor+` "$1"`, "wikied", tmpPath)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = os.Stderr
	err = cmd.Run()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// runRename moves an existing page to a new slug after normalizing both slugs.
func runRename(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("rename", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagAuthor string
	fs.StringVar(&flagAuthor, "author", "", "author name")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, renameUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 2 {
		return errors.New(renameUsage)
	}
	// Normalize slugs and author.
	oldSlug, err := wikied.NormalizeSlug(rest[0])
	if err != nil {
		return err
	}
	newSlug, err := wikied.NormalizeSlug(rest[1])
	if err != nil {
		return err
	}
	author, err := resolveAuthor(flagAuthor)
	if err != nil {
		return err
	}
	// Open repository and rename page.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	p, err := r.Get(oldSlug)
	if err != nil {
		return err
	}
	rev, err := r.Rename(p.PageID, p.HeadRev, newSlug, author)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "renamed %s %s\n", rev.Slug, rev.RevHash)
	return err
}

// runDelete marks an active page as deleted after normalizing the slug.
func runDelete(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("delete", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagAuthor string
	fs.StringVar(&flagAuthor, "author", "", "author name")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, deleteUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 1 {
		return errors.New(deleteUsage)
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
	// Open repository and delete page.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	p, err := r.Get(slug)
	if err != nil {
		return err
	}
	rev, err := r.Delete(p.PageID, p.HeadRev, author)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "deleted %s %s\n", rev.Slug, rev.RevHash)
	return err
}
