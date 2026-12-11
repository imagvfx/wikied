package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/imagvfx/wikied"
)

func TestBlobDispatch(t *testing.T) {
	c := newCLITest(t)
	cases := []struct {
		args    []string
		wantOut string
		wantErr string
	}{
		{[]string{"blob", "help"}, blobHelp + "\n", ""},
		{[]string{"blob", "help", "help"}, blobHelp + "\n", ""},
		{[]string{"blob", "help", "get"}, blobGetUsage + "\n", ""},
		{[]string{"blob", "-h"}, blobHelp + "\n", ""},
		{[]string{"blob", "--help"}, blobHelp + "\n", ""},
		{[]string{"blob"}, "", blobUsage},                                             // missing blob subcommand
		{[]string{"blob", "-unknown"}, "", "flag provided but not defined: -unknown"}, // undefined blob flag
		{[]string{"blob", "bogus"}, "", `unknown blob command "bogus"`},               // unknown blob subcommand
		{[]string{"blob", "help", "bogus"}, "", `unknown blob command "bogus"`},       // unknown blob subcommand via help
	}
	for _, tc := range cases {
		out, err := c.run(tc.args...)
		if out != tc.wantOut {
			t.Errorf("run(%v) out = %q, want %q", tc.args, out, tc.wantOut)
		}
		if tc.wantErr == "" {
			if err != nil {
				t.Errorf("run(%v): unexpected err %v", tc.args, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("run(%v): got nil error, want %q", tc.args, tc.wantErr)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("run(%v) err = %q, want %q", tc.args, err.Error(), tc.wantErr)
		}
	}
}

func TestBlobCommands(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	for _, args := range [][]string{
		{"blob", "put", "-name", "a.txt"},
		{"blob", "get", "sha256:0000"},
		{"blob", "info", "sha256:0000"},
		{"blob", "list"},
	} {
		_, err := c.run(args...)
		if !errors.Is(err, wikied.ErrRepoNotFound) {
			t.Fatalf("%v outside repo: got %v, want ErrRepoNotFound", args, err)
		}
	}
	c.mustRun("init")
	// Empty blob list produces no output.
	out := c.mustRun("blob", "list")
	if out != "" {
		t.Errorf("empty blob list out = %q, want empty", out)
	}
	// Put blob from file using basename by default and auto-detected MIME type.
	fileData := []byte("emerald city map\n")
	filePath := filepath.Join(c.dir, "map.txt")
	err := os.WriteFile(filePath, fileData, 0644)
	if err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	out = c.mustRun("blob", "put", filePath)
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	blobs, err := r.ListBlobs(-1, 0)
	if err != nil {
		t.Fatalf("ListBlobs: %v", err)
	}
	if len(blobs) != 1 {
		t.Fatalf("ListBlobs len = %d, want 1", len(blobs))
	}
	b1 := blobs[0]
	wantOut := fmt.Sprintf("stored %s %s\n", b1.Hash, "map.txt")
	if out != wantOut {
		t.Errorf("blob put file out = %q, want %q", out, wantOut)
	}
	// Put blob from stdin with explicit -name, -mime, and -author.
	stdinData := "\x89PNG\r\n\x1a\nfake-png"
	out = c.mustRunWithInput(stdinData, "blob", "put", "-author", " glinda ", "-name", "broom.png", "-mime", "image/png", "-")
	blobs, err = r.ListBlobs(-1, 0)
	if err != nil {
		t.Fatalf("ListBlobs after stdin: %v", err)
	}
	if len(blobs) != 2 {
		t.Fatalf("ListBlobs len = %d, want 2", len(blobs))
	}
	b2 := blobs[0]
	wantOut = fmt.Sprintf("stored %s %s\n", b2.Hash, "broom.png")
	if out != wantOut {
		t.Errorf("blob put stdin out = %q, want %q", out, wantOut)
	}
	if b2.Author != "glinda" || b2.MimeType != "image/png" {
		t.Errorf("b2 = (%q, %q), want (glinda, image/png)", b2.Author, b2.MimeType)
	}
	// Get blob to stdout and to file via -out.
	out = c.mustRun("blob", "get", b1.Hash)
	if out != string(fileData) {
		t.Errorf("blob get stdout = %q, want %q", out, string(fileData))
	}
	outPath := filepath.Join(c.dir, "downloaded.png")
	out = c.mustRun("blob", "get", "-out", outPath, b2.Hash)
	if out != "" {
		t.Errorf("blob get -out stdout = %q, want empty", out)
	}
	gotBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile -out: %v", err)
	}
	if string(gotBytes) != stdinData {
		t.Errorf("blob get -out bytes = %q, want %q", string(gotBytes), stdinData)
	}
	// Inspect blob metadata with blob info.
	out = c.mustRun("blob", "info", b2.Hash)
	wantInfo := fmt.Sprintf(
		"hash %s\nfilename %s\nmime %s\nsize %d\nauthor %s\ntime %s\n",
		b2.Hash,
		b2.Filename,
		b2.MimeType,
		b2.Size,
		b2.Author,
		b2.CreatedAt.UTC().Format(time.RFC3339),
	)
	if out != wantInfo {
		t.Errorf("blob info out = %q, want %q", out, wantInfo)
	}
	// List blobs newest first and with pagination.
	var wantList strings.Builder
	for _, b := range blobs {
		fmt.Fprintf(&wantList, "%s\t%d\t%s\t%s\t%s\t%s\n", b.Hash, b.Size, b.MimeType, b.Filename, b.Author, b.CreatedAt.UTC().Format(time.RFC3339))
	}
	out = c.mustRun("blob", "list")
	if out != wantList.String() {
		t.Errorf("blob list out = %q, want %q", out, wantList.String())
	}
	out = c.mustRun("blob", "list", "-limit", "1", "-offset", "1")
	wantPage := fmt.Sprintf("%s\t%d\t%s\t%s\t%s\t%s\n", b1.Hash, b1.Size, b1.MimeType, b1.Filename, b1.Author, b1.CreatedAt.UTC().Format(time.RFC3339))
	if out != wantPage {
		t.Errorf("blob list paginated out = %q, want %q", out, wantPage)
	}
	// Error cases for blob put.
	// Reading from stdin without -name.
	_, err = c.runWithInput("data", "blob", "put")
	if !errors.Is(err, wikied.ErrInvalidFilename) {
		t.Errorf("put stdin no name: got %v, want ErrInvalidFilename", err)
	}
	// Missing file argument on a TTY stdin returns usage instead of blocking.
	alwaysTTY := func(io.Reader) bool { return true }
	var buf bytes.Buffer
	err = runBlobPutWith([]string{"-name", "tty.bin"}, strings.NewReader(""), &buf, alwaysTTY)
	if err == nil || !strings.Contains(err.Error(), blobPutUsage) {
		t.Errorf("put missing file on TTY: got %v, want %q", err, blobPutUsage)
	}
	// Explicit "-" reads stdin even on a TTY.
	err = runBlobPutWith([]string{"-name", "tty.bin", "-"}, strings.NewReader("tty-data"), &buf, alwaysTTY)
	if err != nil {
		t.Fatalf("put explicit stdin on TTY: %v", err)
	}
	if !strings.HasPrefix(buf.String(), "stored sha256:") || !strings.HasSuffix(buf.String(), " tty.bin\n") {
		t.Errorf("put explicit stdin out = %q", buf.String())
	}
	// Input file does not exist.
	_, err = c.run("blob", "put", "missing.bin")
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("put missing file: got %v, want os.ErrNotExist", err)
	}
	// Explicit blank author flag.
	_, err = c.runWithInput("data", "blob", "put", "-author", "   ", "-name", "a.txt")
	if !errors.Is(err, wikied.ErrInvalidAuthor) {
		t.Errorf("put blank author: got %v, want ErrInvalidAuthor", err)
	}
	// Error cases for blob get and info.
	missingHash := "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	// Nonexistent blob hash on get.
	_, err = c.run("blob", "get", missingHash)
	if !errors.Is(err, wikied.ErrBlobNotFound) {
		t.Errorf("get missing: got %v, want ErrBlobNotFound", err)
	}
	if err.Error() != "blob not found: "+missingHash {
		t.Errorf("get missing err = %q", err.Error())
	}
	// Invalid hash format on get.
	_, err = c.run("blob", "get", "not-a-hash")
	if !errors.Is(err, wikied.ErrInvalidHash) {
		t.Errorf("get invalid hash: got %v, want ErrInvalidHash", err)
	}
	if err.Error() != "invalid hash: not-a-hash" {
		t.Errorf("get invalid hash err = %q", err.Error())
	}
	// Nonexistent blob hash on info.
	_, err = c.run("blob", "info", missingHash)
	if !errors.Is(err, wikied.ErrBlobNotFound) {
		t.Errorf("info missing: got %v, want ErrBlobNotFound", err)
	}
	if err.Error() != "blob not found: "+missingHash {
		t.Errorf("info missing err = %q", err.Error())
	}
	// Help flags and usage errors for all blob subcommands.
	helpCases := []struct {
		sub   string
		usage string
	}{
		{"put", blobPutUsage},
		{"get", blobGetUsage},
		{"info", blobInfoUsage},
		{"list", blobListUsage},
	}
	for _, hc := range helpCases {
		for _, helpFlag := range []string{"-h", "--help"} {
			out = c.mustRun("blob", hc.sub, helpFlag)
			if out != hc.usage+"\n" {
				t.Errorf("blob %s %s out = %q, want %q", hc.sub, helpFlag, out, hc.usage+"\n")
			}
		}
		// Undefined flag.
		_, err = c.run("blob", hc.sub, "-unknown")
		if err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
			t.Errorf("blob %s -unknown: got %v", hc.sub, err)
		}
	}
	badArgCases := []struct {
		args  []string
		usage string
	}{
		{[]string{"blob", "put", "a", "b"}, blobPutUsage},   // too many positional arguments
		{[]string{"blob", "get"}, blobGetUsage},             // missing required hash
		{[]string{"blob", "get", "a", "b"}, blobGetUsage},   // too many positional arguments
		{[]string{"blob", "info"}, blobInfoUsage},           // missing required hash
		{[]string{"blob", "info", "a", "b"}, blobInfoUsage}, // too many positional arguments
		{[]string{"blob", "list", "extra"}, blobListUsage},  // unexpected positional argument
	}
	for _, bc := range badArgCases {
		_, err = c.run(bc.args...)
		if err == nil || !strings.Contains(err.Error(), bc.usage) {
			t.Errorf("%v: got %v, want %q", bc.args, err, bc.usage)
		}
	}
}
