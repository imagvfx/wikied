package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"

	"github.com/imagvfx/wikied"
)

const (
	usage    = "usage: wikied <command> [args]"
	helpText = usage + `

commands:
  init      initialize a new repository
  create    create a new page
  get       print a page body
  edit      edit an existing page
  rename    rename a page
  delete    delete a page
  restore   restore a deleted page
  list      list active or deleted pages
  log       show page history or recent changes
  show      inspect a revision header and body
  blob      manage binary blobs
  serve     start the web server
  verify    check repository integrity
  rebuild   rebuild derived tables from revisions
  help      show this help message`
)

func main() {
	err := run(os.Args[1:], os.Stdin, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run parses top-level flags and dispatches the requested subcommand.
func run(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("wikied", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, helpText)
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
		if len(rest) > 1 && rest[1] != "help" {
			return run(slices.Concat(rest[1:], []string{"-h"}), stdin, stdout)
		}
		fmt.Fprintln(stdout, helpText)
		return nil
	case "init":
		return runInit(rest[1:], stdout)
	case "create":
		return runCreate(rest[1:], stdin, stdout)
	case "get":
		return runGet(rest[1:], stdout)
	case "edit":
		return runEdit(rest[1:], stdin, stdout)
	case "rename":
		return runRename(rest[1:], stdout)
	case "delete":
		return runDelete(rest[1:], stdout)
	case "restore":
		return runRestore(rest[1:], stdout)
	case "list":
		return runList(rest[1:], stdout)
	case "log":
		return runLog(rest[1:], stdout)
	case "show":
		return runShow(rest[1:], stdout)
	case "blob":
		return runBlob(rest[1:], stdin, stdout)
	case "serve":
		return runServe(rest[1:], stdout)
	case "verify":
		return runVerify(rest[1:], stdout)
	case "rebuild":
		return runRebuild(rest[1:], stdout)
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

func openRepo() (*wikied.Repo, error) {
	root, err := findRepoRoot(".")
	if err != nil {
		return nil, err
	}
	return wikied.Open(root)
}

// resolveAuthor determines the author name from flagAuthor, WIKIED_AUTHOR,
// USER, LOGNAME, or the current OS user.
// It returns wikied.ErrInvalidAuthor if no valid author name is found.
func resolveAuthor(flagAuthor string) (string, error) {
	return resolveAuthorWith(flagAuthor, os.Getenv, currentUsername)
}

func currentUsername() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.Username, nil
}

func resolveAuthorWith(flagAuthor string, getenv func(string) string, lookupUser func() (string, error)) (string, error) {
	if flagAuthor != "" {
		return wikied.NormalizeAuthor(flagAuthor)
	}
	for _, key := range []string{"WIKIED_AUTHOR", "USER", "LOGNAME"} {
		val := getenv(key)
		if strings.TrimSpace(val) != "" {
			return wikied.NormalizeAuthor(val)
		}
	}
	if lookupUser != nil {
		name, err := lookupUser()
		if err == nil {
			return wikied.NormalizeAuthor(name)
		}
	}
	return "", fmt.Errorf("%w: empty", wikied.ErrInvalidAuthor)
}
