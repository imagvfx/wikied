package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/imagvfx/wikied"
)

const (
	createUsage  = "usage: wikied create [-author name] [-file path] <slug>"
	getUsage     = "usage: wikied get [-id page-id] [slug]"
	editUsage    = "usage: wikied edit [-author name] [-file path] <slug>"
	renameUsage  = "usage: wikied rename [-author name] <old-slug> <new-slug>"
	deleteUsage  = "usage: wikied delete [-author name] <slug>"
	restoreUsage = "usage: wikied restore [-author name] [-id page-id] [-as slug] [slug]"
	listUsage    = "usage: wikied list [-deleted] [-limit n] [-offset n]"
)

// runCreate creates a new page from a file, stdin, or $EDITOR after
// normalizing the slug.
func runCreate(args []string, stdin io.Reader, stdout io.Writer) error {
	return runCreateWith(args, stdin, stdout, isTerminal)
}

func runCreateWith(args []string, stdin io.Reader, stdout io.Writer, checkTTY func(io.Reader) bool) error {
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
	// Open repository and reject existing active slugs before reading input.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	existing, err := r.Get(slug)
	if err == nil {
		if existing.Slug == slug {
			return fmt.Errorf("%w: %s", wikied.ErrPageExists, slug)
		}
	}
	if err != nil {
		if !errors.Is(err, wikied.ErrPageNotFound) {
			return err
		}
	}
	// Read body from file, $EDITOR, or stdin.
	body, err := readPageBody(flagFile, "", stdin, stdout, checkTTY)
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

func readPageBody(filePath, initial string, stdin io.Reader, stdout io.Writer, checkTTY func(io.Reader) bool) (string, error) {
	if filePath != "" {
		return readBody(filePath, stdin)
	}
	if checkTTY != nil {
		if checkTTY(stdin) {
			return editInEditor(initial, stdin, stdout)
		}
	}
	return readBody("", stdin)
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

// runGet writes the body of a page selected by slug or -id to stdout.
func runGet(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("get", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagID string
	fs.StringVar(&flagID, "id", "", "page id")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, getUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if flagID != "" && len(rest) != 0 {
		return errors.New(getUsage)
	}
	if flagID == "" && len(rest) != 1 {
		return errors.New(getUsage)
	}
	var slug string
	if flagID == "" {
		slug, err = wikied.NormalizeSlug(rest[0])
		if err != nil {
			return err
		}
	}
	// Open repository and fetch page.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	var p wikied.Page
	if flagID != "" {
		p, err = r.Page(flagID)
	} else {
		p, err = r.Get(slug)
	}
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
	body, err := readPageBody(flagFile, p.Body, stdin, stdout, checkTTY)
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

// runRestore restores a deleted page selected by slug or -id.
// It fails with a disambiguation message when multiple deleted pages share the
// requested slug.
func runRestore(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagAuthor, flagID, flagAs string
	fs.StringVar(&flagAuthor, "author", "", "author name")
	fs.StringVar(&flagID, "id", "", "page id to restore")
	fs.StringVar(&flagAs, "as", "", "target slug")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, restoreUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if flagID != "" && len(rest) != 0 {
		return errors.New(restoreUsage)
	}
	if flagID == "" && len(rest) != 1 {
		return errors.New(restoreUsage)
	}
	// Normalize slugs and author.
	var lookupSlug string
	if flagID == "" {
		lookupSlug, err = wikied.NormalizeSlug(rest[0])
		if err != nil {
			return err
		}
	}
	var newSlug string
	if flagAs != "" {
		newSlug, err = wikied.NormalizeSlug(flagAs)
		if err != nil {
			return err
		}
	}
	author, err := resolveAuthor(flagAuthor)
	if err != nil {
		return err
	}
	// Open repository and resolve target page.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	var p wikied.Page
	if flagID != "" {
		p, err = r.Page(flagID)
		if err != nil {
			return err
		}
	} else {
		deleted, err := r.Deleted(lookupSlug)
		if err != nil {
			return err
		}
		if len(deleted) == 0 {
			return fmt.Errorf("%w: %s", wikied.ErrPageNotFound, lookupSlug)
		}
		if len(deleted) > 1 {
			var b strings.Builder
			fmt.Fprintf(&b, "multiple deleted pages for %q; specify -id:", lookupSlug)
			for _, dp := range deleted {
				fmt.Fprintf(&b, "\n  %s %s", dp.PageID, dp.UpdatedAt.UTC().Format(time.RFC3339))
			}
			return errors.New(b.String())
		}
		p = deleted[0]
	}
	// Restore page and report result.
	rev, err := r.Restore(p.PageID, p.HeadRev, newSlug, author)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "restored %s %s\n", rev.Slug, rev.RevHash)
	return err
}

// runList prints active or deleted pages with their page IDs and update times.
func runList(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagDeleted bool
	var flagLimit, flagOffset int
	fs.BoolVar(&flagDeleted, "deleted", false, "list deleted pages")
	fs.IntVar(&flagLimit, "limit", -1, "maximum number of pages")
	fs.IntVar(&flagOffset, "offset", 0, "number of pages to skip")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, listUsage)
		return nil
	}
	if err != nil {
		return err
	}
	if len(fs.Args()) != 0 {
		return errors.New(listUsage)
	}
	// Open repository and query pages.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	var pages []wikied.PageInfo
	if flagDeleted {
		pages, err = r.ListDeleted(flagLimit, flagOffset)
	} else {
		pages, err = r.List(flagLimit, flagOffset)
	}
	if err != nil {
		return err
	}
	// Print one tab-separated line per page.
	for _, p := range pages {
		_, err = fmt.Fprintf(stdout, "%s\t%s\t%s\n", p.Slug, p.PageID, p.UpdatedAt.UTC().Format(time.RFC3339))
		if err != nil {
			return err
		}
	}
	return nil
}
