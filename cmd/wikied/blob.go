package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	blobUsage = "usage: wikied blob <put|get|info|list> [args]"
	blobHelp  = blobUsage + `

commands:
  put       store a binary blob
  get       download a binary blob
  info      show blob metadata
  list      list stored blobs
  help      show this help message`
	blobPutUsage  = "usage: wikied blob put [-author name] [-name filename] [-mime type] [file]"
	blobGetUsage  = "usage: wikied blob get [-out path] <hash>"
	blobInfoUsage = "usage: wikied blob info <hash>"
	blobListUsage = "usage: wikied blob list [-limit n] [-offset n]"
)

// runBlob parses blob flags and dispatches the requested blob subcommand.
func runBlob(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("blob", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, blobHelp)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return errors.New(blobUsage)
	}
	switch rest[0] {
	case "help":
		if len(rest) > 1 && rest[1] != "help" {
			return runBlob(slices.Concat(rest[1:], []string{"-h"}), stdin, stdout)
		}
		fmt.Fprintln(stdout, blobHelp)
		return nil
	case "put":
		return runBlobPut(rest[1:], stdin, stdout)
	case "get":
		return runBlobGet(rest[1:], stdout)
	case "info":
		return runBlobInfo(rest[1:], stdout)
	case "list":
		return runBlobList(rest[1:], stdout)
	default:
		return fmt.Errorf("unknown blob command %q", rest[0])
	}
}

// runBlobPut stores a blob from a file or stdin and prints its hash and
// filename.
func runBlobPut(args []string, stdin io.Reader, stdout io.Writer) error {
	return runBlobPutWith(args, stdin, stdout, isTerminal)
}

func runBlobPutWith(args []string, stdin io.Reader, stdout io.Writer, checkTTY func(io.Reader) bool) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("blob put", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagAuthor, flagName, flagMime string
	fs.StringVar(&flagAuthor, "author", "", "author name")
	fs.StringVar(&flagName, "name", "", "stored filename")
	fs.StringVar(&flagMime, "mime", "", "MIME type")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, blobPutUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) > 1 {
		return errors.New(blobPutUsage)
	}
	if len(rest) == 0 {
		if checkTTY != nil {
			if checkTTY(stdin) {
				return errors.New(blobPutUsage)
			}
		}
	}
	author, err := resolveAuthor(flagAuthor)
	if err != nil {
		return err
	}
	// Open repository and input source.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	src := stdin
	filename := flagName
	if len(rest) == 1 && rest[0] != "-" {
		f, err := os.Open(rest[0])
		if err != nil {
			return err
		}
		defer f.Close()
		src = f
		if filename == "" {
			filename = filepath.Base(rest[0])
		}
	}
	// Store blob and report result.
	b, err := r.PutBlob(src, filename, flagMime, author)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "stored %s %s\n", b.Hash, b.Filename)
	return err
}

// runBlobGet streams a blob's content to stdout or to the file specified by
// -out.
func runBlobGet(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("blob get", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagOut string
	fs.StringVar(&flagOut, "out", "", "write output to file")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, blobGetUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 1 {
		return errors.New(blobGetUsage)
	}
	// Open repository and blob stream.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	rc, err := r.OpenBlob(rest[0])
	if err != nil {
		return err
	}
	defer rc.Close()
	if flagOut == "" || flagOut == "-" {
		_, err = io.Copy(stdout, rc)
		return err
	}
	// Write blob content to output file.
	f, err := os.Create(flagOut)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, rc)
	closeErr := f.Close()
	if copyErr != nil {
		os.Remove(flagOut)
		return copyErr
	}
	if closeErr != nil {
		os.Remove(flagOut)
		return closeErr
	}
	return nil
}

// runBlobInfo prints metadata for the blob identified by hash.
func runBlobInfo(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("blob info", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, blobInfoUsage)
		return nil
	}
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 1 {
		return errors.New(blobInfoUsage)
	}
	// Open repository and fetch metadata.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	b, err := r.Blob(rest[0])
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(
		stdout,
		"hash %s\nfilename %s\nmime %s\nsize %d\nauthor %s\ntime %s\n",
		b.Hash,
		b.Filename,
		b.MimeType,
		b.Size,
		b.Author,
		b.CreatedAt.UTC().Format(time.RFC3339),
	)
	return err
}

// runBlobList prints stored blobs ordered from newest to oldest.
func runBlobList(args []string, stdout io.Writer) error {
	// Parse flags and arguments.
	fs := flag.NewFlagSet("blob list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var flagLimit, flagOffset int
	fs.IntVar(&flagLimit, "limit", -1, "maximum number of blobs")
	fs.IntVar(&flagOffset, "offset", 0, "number of blobs to skip")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, blobListUsage)
		return nil
	}
	if err != nil {
		return err
	}
	if len(fs.Args()) != 0 {
		return errors.New(blobListUsage)
	}
	// Open repository and list blobs.
	r, err := openRepo()
	if err != nil {
		return err
	}
	defer r.Close()
	blobs, err := r.ListBlobs(flagLimit, flagOffset)
	if err != nil {
		return err
	}
	for _, b := range blobs {
		_, err = fmt.Fprintf(
			stdout,
			"%s\t%d\t%s\t%s\t%s\t%s\n",
			b.Hash,
			b.Size,
			b.MimeType,
			b.Filename,
			b.Author,
			b.CreatedAt.UTC().Format(time.RFC3339),
		)
		if err != nil {
			return err
		}
	}
	return nil
}
