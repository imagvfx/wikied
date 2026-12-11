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
	"golang.org/x/text/unicode/norm"
)

func TestCreate(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.runWithInput("# Oz\n", "create", "oz")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	// Create from stdin with slug normalization.
	body := "# Defying Gravity\n"
	out := c.mustRunWithInput(body, "create", "  Defying  Gravity ")
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	p, err := r.Get("defying_gravity")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	wantOut := fmt.Sprintf("created %s %s\n", p.Slug, p.HeadRev)
	if out != wantOut {
		t.Errorf("create stdin out = %q, want %q", out, wantOut)
	}
	if p.Body != body {
		t.Errorf("body = %q, want %q", p.Body, body)
	}
	rev, err := r.Revision(p.HeadRev)
	if err != nil {
		t.Fatalf("Revision: %v", err)
	}
	if rev.Author != "elphaba" {
		t.Errorf("author = %q, want %q", rev.Author, "elphaba")
	}
	// Create from file with explicit author and NFD Unicode slug.
	fileBody := "# Popular\n\nYou're gonna be popular.\n"
	filePath := filepath.Join(c.dir, "popular.md")
	err = os.WriteFile(filePath, []byte(fileBody), 0644)
	if err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	nfdSlug := norm.NFD.String("중력을 벗어나")
	out = c.mustRun("create", "-author", " glinda ", "-file", filePath, nfdSlug)
	p2, err := r.Get("중력을_벗어나")
	if err != nil {
		t.Fatalf("Get nfd: %v", err)
	}
	wantOut = fmt.Sprintf("created %s %s\n", p2.Slug, p2.HeadRev)
	if out != wantOut {
		t.Errorf("create file out = %q, want %q", out, wantOut)
	}
	if p2.Body != fileBody {
		t.Errorf("file body = %q, want %q", p2.Body, fileBody)
	}
	rev2, err := r.Revision(p2.HeadRev)
	if err != nil {
		t.Fatalf("Revision nfd: %v", err)
	}
	if rev2.Author != "glinda" {
		t.Errorf("author = %q, want %q", rev2.Author, "glinda")
	}
	// Create with -file - from a nested directory.
	nested := filepath.Join(c.dir, "emerald", "city")
	err = os.MkdirAll(nested, 0755)
	if err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	t.Chdir(nested)
	c.mustRunWithInput("No place like home.\n", "create", "-file", "-", "For Good")
	p3, err := r.Get("for_good")
	if err != nil {
		t.Fatalf("Get nested: %v", err)
	}
	if p3.Body != "No place like home.\n" {
		t.Errorf("nested body = %q, want %q", p3.Body, "No place like home.\n")
	}
	// Duplicate slug after case-insensitive normalization.
	_, err = c.runWithInput("dup", "create", "DEFYING_GRAVITY")
	if !errors.Is(err, wikied.ErrPageExists) {
		t.Errorf("duplicate: got %v, want ErrPageExists", err)
	}
	if err.Error() != "page already exists: defying_gravity" {
		t.Errorf("duplicate err = %q", err.Error())
	}
	// Create via $EDITOR on a TTY stdin.
	alwaysTTY := func(io.Reader) bool { return true }
	editorScript := filepath.Join(c.dir, "create-editor.sh")
	err = os.WriteFile(editorScript, []byte("#!/bin/sh\nprintf '# From Editor\\n' > \"$1\"\n"), 0755)
	if err != nil {
		t.Fatalf("WriteFile editor: %v", err)
	}
	t.Setenv("EDITOR", editorScript)
	var buf bytes.Buffer
	err = runCreateWith([]string{"from_editor"}, strings.NewReader(""), &buf, alwaysTTY)
	if err != nil {
		t.Fatalf("create via EDITOR: %v", err)
	}
	p4, err := r.Get("from_editor")
	if err != nil {
		t.Fatalf("Get from_editor: %v", err)
	}
	if p4.Body != "# From Editor\n" {
		t.Errorf("editor body = %q, want %q", p4.Body, "# From Editor\n")
	}
	wantOut = fmt.Sprintf("created %s %s\n", p4.Slug, p4.HeadRev)
	if buf.String() != wantOut {
		t.Errorf("editor out = %q, want %q", buf.String(), wantOut)
	}
	// Duplicate slug fails before launching $EDITOR.
	t.Setenv("EDITOR", "")
	err = runCreateWith([]string{"from_editor"}, strings.NewReader(""), &buf, alwaysTTY)
	if !errors.Is(err, wikied.ErrPageExists) {
		t.Errorf("duplicate on TTY: got %v, want ErrPageExists", err)
	}
	// $EDITOR is unset on a TTY stdin.
	err = runCreateWith([]string{"unset_editor"}, strings.NewReader(""), &buf, alwaysTTY)
	if err == nil || !strings.Contains(err.Error(), "EDITOR") {
		t.Errorf("unset editor: got %v, want EDITOR error", err)
	}
	// $EDITOR fails with non-zero exit status.
	t.Setenv("EDITOR", "false")
	err = runCreateWith([]string{"fail_editor"}, strings.NewReader(""), &buf, alwaysTTY)
	if err == nil {
		t.Error("failing editor: got nil error")
	}
	// Explicit -file - reads stdin even on a TTY.
	buf.Reset()
	err = runCreateWith([]string{"-file", "-", "tty_stdin"}, strings.NewReader("piped\n"), &buf, alwaysTTY)
	if err != nil {
		t.Fatalf("create -file - on TTY: %v", err)
	}
	p5, err := r.Get("tty_stdin")
	if err != nil {
		t.Fatalf("Get tty_stdin: %v", err)
	}
	if p5.Body != "piped\n" {
		t.Errorf("tty_stdin body = %q, want %q", p5.Body, "piped\n")
	}
	// Slug contains slash.
	_, err = c.runWithInput("x", "create", "bad/slug")
	if !errors.Is(err, wikied.ErrInvalidSlug) {
		t.Errorf("invalid slug: got %v, want ErrInvalidSlug", err)
	}
	// Explicit blank author flag.
	_, err = c.runWithInput("x", "create", "-author", "   ", "shiz")
	if !errors.Is(err, wikied.ErrInvalidAuthor) {
		t.Errorf("invalid author: got %v, want ErrInvalidAuthor", err)
	}
	// Input file does not exist.
	_, err = c.run("create", "-file", "missing.md", "shiz")
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: got %v, want os.ErrNotExist", err)
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("create", helpFlag)
		if out != createUsage+"\n" {
			t.Errorf("create %s out = %q, want %q", helpFlag, out, createUsage+"\n")
		}
	}
	badCreateArgs := [][]string{
		{"create"},           // missing required slug argument
		{"create", "a", "b"}, // too many positional arguments
	}
	for _, badArgs := range badCreateArgs {
		_, err = c.run(badArgs...)
		if err == nil {
			t.Fatalf("%v: got nil error", badArgs)
		}
		if !strings.Contains(err.Error(), createUsage) {
			t.Errorf("%v err = %q, want %q", badArgs, err.Error(), createUsage)
		}
	}
	// Undefined flag.
	_, err = c.run("create", "-unknown", "shiz")
	if err == nil {
		t.Fatal("unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("unknown flag err = %q", err.Error())
	}
}

func TestGet(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.run("get", "oz")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	// Create pages and verify verbatim output with slug normalization.
	body := "# Defying Gravity\n"
	c.mustRunWithInput(body, "create", "defying_gravity")
	out := c.mustRun("get", "  Defying  Gravity ")
	if out != body {
		t.Errorf("get normalized out = %q, want %q", out, body)
	}
	noNewline := "You're gonna be popular."
	c.mustRunWithInput(noNewline, "create", "중력을_벗어나")
	out = c.mustRun("get", norm.NFD.String("중력을 벗어나"))
	if out != noNewline {
		t.Errorf("get nfd out = %q, want %q", out, noNewline)
	}
	// Follow redirect after rename and work from a nested directory.
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	p, err := r.Get("defying_gravity")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	_, err = r.Rename(p.PageID, p.HeadRev, "unlimited", "elphaba")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	nested := filepath.Join(c.dir, "shiz", "dorm")
	err = os.MkdirAll(nested, 0755)
	if err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	t.Chdir(nested)
	out = c.mustRun("get", "Defying Gravity")
	if out != body {
		t.Errorf("get redirect out = %q, want %q", out, body)
	}
	// Get active and deleted pages by -id.
	out = c.mustRun("get", "-id", p.PageID)
	if out != body {
		t.Errorf("get active -id out = %q, want %q", out, body)
	}
	c.mustRun("delete", "unlimited")
	out = c.mustRun("get", "-id", p.PageID)
	if out != body {
		t.Errorf("get deleted -id out = %q, want %q", out, body)
	}
	// Unknown page_id.
	_, err = c.run("get", "-id", "no-such-id")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("unknown id: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: no-such-id" {
		t.Errorf("unknown id err = %q", err.Error())
	}
	// Nonexistent page.
	_, err = c.run("get", "missing")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("missing: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("missing err = %q", err.Error())
	}
	// Slug contains slash.
	_, err = c.run("get", "bad/slug")
	if !errors.Is(err, wikied.ErrInvalidSlug) {
		t.Errorf("invalid slug: got %v, want ErrInvalidSlug", err)
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("get", helpFlag)
		if out != getUsage+"\n" {
			t.Errorf("get %s out = %q, want %q", helpFlag, out, getUsage+"\n")
		}
	}
	badGetArgs := [][]string{
		{"get"},                     // missing required slug or -id
		{"get", "a", "b"},           // too many positional arguments
		{"get", "-id", "abc", "oz"}, // both -id and positional slug
	}
	for _, badArgs := range badGetArgs {
		_, err = c.run(badArgs...)
		if err == nil {
			t.Fatalf("%v: got nil error", badArgs)
		}
		if !strings.Contains(err.Error(), getUsage) {
			t.Errorf("%v err = %q, want %q", badArgs, err.Error(), getUsage)
		}
	}
	// Undefined flag.
	_, err = c.run("get", "-unknown", "unlimited")
	if err == nil {
		t.Fatal("unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("unknown flag err = %q", err.Error())
	}
}

func TestEdit(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.runWithInput("updated\n", "edit", "oz")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	c.mustRunWithInput("# Defying Gravity\n", "create", "defying_gravity")
	// Edit from stdin with slug normalization.
	v2 := "# Defying Gravity\n\nI'm through accepting limits.\n"
	out := c.mustRunWithInput(v2, "edit", "  Defying  Gravity ")
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	p, err := r.Get("defying_gravity")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	wantOut := fmt.Sprintf("edited %s %s\n", p.Slug, p.HeadRev)
	if out != wantOut {
		t.Errorf("edit stdin out = %q, want %q", out, wantOut)
	}
	if p.Body != v2 {
		t.Errorf("body = %q, want %q", p.Body, v2)
	}
	rev, err := r.Revision(p.HeadRev)
	if err != nil {
		t.Fatalf("Revision: %v", err)
	}
	if rev.Author != "elphaba" {
		t.Errorf("author = %q, want %q", rev.Author, "elphaba")
	}
	// Edit from file with explicit author and NFD slug.
	v3 := "# Defying Gravity\n\nSome things I cannot change.\n"
	filePath := filepath.Join(c.dir, "edit.md")
	err = os.WriteFile(filePath, []byte(v3), 0644)
	if err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	c.mustRunWithInput("initial\n", "create", "중력을_벗어나")
	out = c.mustRun("edit", "-author", " glinda ", "-file", filePath, norm.NFD.String("중력을 벗어나"))
	p2, err := r.Get("중력을_벗어나")
	if err != nil {
		t.Fatalf("Get nfd: %v", err)
	}
	wantOut = fmt.Sprintf("edited %s %s\n", p2.Slug, p2.HeadRev)
	if out != wantOut {
		t.Errorf("edit file out = %q, want %q", out, wantOut)
	}
	if p2.Body != v3 {
		t.Errorf("file body = %q, want %q", p2.Body, v3)
	}
	rev2, err := r.Revision(p2.HeadRev)
	if err != nil {
		t.Fatalf("Revision nfd: %v", err)
	}
	if rev2.Author != "glinda" {
		t.Errorf("author = %q, want %q", rev2.Author, "glinda")
	}
	// Edit via $EDITOR on a TTY stdin.
	alwaysTTY := func(io.Reader) bool { return true }
	editorScript := filepath.Join(c.dir, "editor.sh")
	err = os.WriteFile(editorScript, []byte("#!/bin/sh\nprintf 'edited via editor\\n' >> \"$1\"\n"), 0755)
	if err != nil {
		t.Fatalf("WriteFile editor: %v", err)
	}
	t.Setenv("EDITOR", editorScript)
	var buf bytes.Buffer
	err = runEditWith([]string{"defying_gravity"}, strings.NewReader(""), &buf, alwaysTTY)
	if err != nil {
		t.Fatalf("edit via EDITOR: %v", err)
	}
	p, err = r.Get("defying_gravity")
	if err != nil {
		t.Fatalf("Get after editor: %v", err)
	}
	wantEditorBody := v2 + "edited via editor\n"
	if p.Body != wantEditorBody {
		t.Errorf("editor body = %q, want %q", p.Body, wantEditorBody)
	}
	wantOut = fmt.Sprintf("edited %s %s\n", p.Slug, p.HeadRev)
	if buf.String() != wantOut {
		t.Errorf("editor out = %q, want %q", buf.String(), wantOut)
	}
	// $EDITOR leaves file unchanged.
	t.Setenv("EDITOR", "true")
	buf.Reset()
	err = runEditWith([]string{"defying_gravity"}, strings.NewReader(""), &buf, alwaysTTY)
	if !errors.Is(err, wikied.ErrNoChange) {
		t.Errorf("unchanged editor: got %v, want ErrNoChange", err)
	}
	// $EDITOR fails with non-zero exit status.
	t.Setenv("EDITOR", "false")
	err = runEditWith([]string{"defying_gravity"}, strings.NewReader(""), &buf, alwaysTTY)
	if err == nil {
		t.Error("failing editor: got nil error")
	}
	// $EDITOR is unset on a TTY stdin.
	t.Setenv("EDITOR", "")
	err = runEditWith([]string{"defying_gravity"}, strings.NewReader(""), &buf, alwaysTTY)
	if err == nil || !strings.Contains(err.Error(), "EDITOR") {
		t.Errorf("unset editor: got %v, want EDITOR error", err)
	}
	// Follow redirect after rename with -file - from a nested directory.
	_, err = r.Rename(p.PageID, p.HeadRev, "unlimited", "elphaba")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	nested := filepath.Join(c.dir, "emerald", "tower")
	err = os.MkdirAll(nested, 0755)
	if err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	t.Chdir(nested)
	v4 := "Together we're unlimited.\n"
	out = c.mustRunWithInput(v4, "edit", "-file", "-", "Defying Gravity")
	p, err = r.Get("unlimited")
	if err != nil {
		t.Fatalf("Get redirected: %v", err)
	}
	wantOut = fmt.Sprintf("edited %s %s\n", p.Slug, p.HeadRev)
	if out != wantOut {
		t.Errorf("edit redirect out = %q, want %q", out, wantOut)
	}
	if p.Body != v4 {
		t.Errorf("redirect body = %q, want %q", p.Body, v4)
	}
	// Same body produces no change.
	_, err = c.runWithInput(v4, "edit", "unlimited")
	if !errors.Is(err, wikied.ErrNoChange) {
		t.Errorf("no change: got %v, want ErrNoChange", err)
	}
	// Nonexistent page.
	_, err = c.runWithInput("x", "edit", "missing")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("missing: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("missing err = %q", err.Error())
	}
	// Slug contains slash.
	_, err = c.runWithInput("x", "edit", "bad/slug")
	if !errors.Is(err, wikied.ErrInvalidSlug) {
		t.Errorf("invalid slug: got %v, want ErrInvalidSlug", err)
	}
	// Explicit blank author flag.
	_, err = c.runWithInput("x", "edit", "-author", "   ", "unlimited")
	if !errors.Is(err, wikied.ErrInvalidAuthor) {
		t.Errorf("invalid author: got %v, want ErrInvalidAuthor", err)
	}
	// Input file does not exist.
	_, err = c.run("edit", "-file", "missing.md", "unlimited")
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: got %v, want os.ErrNotExist", err)
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("edit", helpFlag)
		if out != editUsage+"\n" {
			t.Errorf("edit %s out = %q, want %q", helpFlag, out, editUsage+"\n")
		}
	}
	badEditArgs := [][]string{
		{"edit"},           // missing required slug argument
		{"edit", "a", "b"}, // too many positional arguments
	}
	for _, badArgs := range badEditArgs {
		_, err = c.run(badArgs...)
		if err == nil {
			t.Fatalf("%v: got nil error", badArgs)
		}
		if !strings.Contains(err.Error(), editUsage) {
			t.Errorf("%v err = %q, want %q", badArgs, err.Error(), editUsage)
		}
	}
	// Undefined flag.
	_, err = c.run("edit", "-unknown", "unlimited")
	if err == nil {
		t.Fatal("unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("unknown flag err = %q", err.Error())
	}
}

func TestRename(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.run("rename", "old", "new")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	c.mustRunWithInput("# Oz\n", "create", "defying_gravity")
	c.mustRunWithInput("# Popular\n", "create", "popular")
	// Rename with slug normalization and explicit author.
	out := c.mustRun("rename", "-author", " glinda ", "  Defying  Gravity ", norm.NFD.String("중력을 벗어나"))
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	p, err := r.Get("중력을_벗어나")
	if err != nil {
		t.Fatalf("Get renamed: %v", err)
	}
	wantOut := fmt.Sprintf("renamed %s %s\n", p.Slug, p.HeadRev)
	if out != wantOut {
		t.Errorf("rename out = %q, want %q", out, wantOut)
	}
	rev, err := r.Revision(p.HeadRev)
	if err != nil {
		t.Fatalf("Revision: %v", err)
	}
	if rev.Author != "glinda" {
		t.Errorf("author = %q, want %q", rev.Author, "glinda")
	}
	// Rename via old redirect slug from a nested directory.
	nested := filepath.Join(c.dir, "shiz", "hall")
	err = os.MkdirAll(nested, 0755)
	if err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	t.Chdir(nested)
	out = c.mustRun("rename", "defying_gravity", "Unlimited")
	p, err = r.Get("unlimited")
	if err != nil {
		t.Fatalf("Get redirected rename: %v", err)
	}
	wantOut = fmt.Sprintf("renamed %s %s\n", p.Slug, p.HeadRev)
	if out != wantOut {
		t.Errorf("rename redirect out = %q, want %q", out, wantOut)
	}
	// Rename to same slug.
	_, err = c.run("rename", "unlimited", "UNLIMITED")
	if !errors.Is(err, wikied.ErrNoChange) {
		t.Errorf("same slug: got %v, want ErrNoChange", err)
	}
	// Target slug already exists.
	_, err = c.run("rename", "unlimited", "popular")
	if !errors.Is(err, wikied.ErrPageExists) {
		t.Errorf("target exists: got %v, want ErrPageExists", err)
	}
	if err.Error() != "page already exists: popular" {
		t.Errorf("target exists err = %q", err.Error())
	}
	// Source page does not exist.
	_, err = c.run("rename", "missing", "new_slug")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("missing: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("missing err = %q", err.Error())
	}
	// Invalid old slug.
	_, err = c.run("rename", "bad/slug", "new_slug")
	if !errors.Is(err, wikied.ErrInvalidSlug) {
		t.Errorf("invalid old slug: got %v, want ErrInvalidSlug", err)
	}
	// Invalid new slug.
	_, err = c.run("rename", "unlimited", "bad/slug")
	if !errors.Is(err, wikied.ErrInvalidSlug) {
		t.Errorf("invalid new slug: got %v, want ErrInvalidSlug", err)
	}
	// Explicit blank author flag.
	_, err = c.run("rename", "-author", "   ", "unlimited", "new_slug")
	if !errors.Is(err, wikied.ErrInvalidAuthor) {
		t.Errorf("invalid author: got %v, want ErrInvalidAuthor", err)
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("rename", helpFlag)
		if out != renameUsage+"\n" {
			t.Errorf("rename %s out = %q, want %q", helpFlag, out, renameUsage+"\n")
		}
	}
	badArgsList := [][]string{
		{"rename"},                // missing both slug arguments
		{"rename", "a"},           // missing new slug argument
		{"rename", "a", "b", "c"}, // too many positional arguments
	}
	for _, badArgs := range badArgsList {
		_, err = c.run(badArgs...)
		if err == nil {
			t.Fatalf("%v: got nil error", badArgs)
		}
		if !strings.Contains(err.Error(), renameUsage) {
			t.Errorf("%v err = %q, want %q", badArgs, err.Error(), renameUsage)
		}
	}
	// Undefined flag.
	_, err = c.run("rename", "-unknown", "unlimited", "new_slug")
	if err == nil {
		t.Fatal("unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("unknown flag err = %q", err.Error())
	}
}

func TestDelete(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.run("delete", "oz")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	c.mustRunWithInput("# Oz\n", "create", "defying_gravity")
	// Delete with slug normalization and explicit author.
	out := c.mustRun("delete", "-author", " glinda ", "  Defying  Gravity ")
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	_, err = r.Get("defying_gravity")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Fatalf("Get after delete: got %v, want ErrPageNotFound", err)
	}
	deleted, err := r.Deleted("defying_gravity")
	if err != nil {
		t.Fatalf("Deleted: %v", err)
	}
	if len(deleted) != 1 {
		t.Fatalf("Deleted len = %d, want 1", len(deleted))
	}
	wantOut := fmt.Sprintf("deleted %s %s\n", deleted[0].Slug, deleted[0].HeadRev)
	if out != wantOut {
		t.Errorf("delete out = %q, want %q", out, wantOut)
	}
	rev, err := r.Revision(deleted[0].HeadRev)
	if err != nil {
		t.Fatalf("Revision: %v", err)
	}
	if rev.Author != "glinda" {
		t.Errorf("author = %q, want %q", rev.Author, "glinda")
	}
	// Delete via old redirect slug from a nested directory.
	c.mustRunWithInput("# Popular\n", "create", "popular")
	c.mustRun("rename", "popular", "for_good")
	nested := filepath.Join(c.dir, "emerald", "gate")
	err = os.MkdirAll(nested, 0755)
	if err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	t.Chdir(nested)
	out = c.mustRun("delete", "Popular")
	deleted, err = r.Deleted("for_good")
	if err != nil {
		t.Fatalf("Deleted for_good: %v", err)
	}
	if len(deleted) != 1 {
		t.Fatalf("Deleted for_good len = %d, want 1", len(deleted))
	}
	wantOut = fmt.Sprintf("deleted %s %s\n", deleted[0].Slug, deleted[0].HeadRev)
	if out != wantOut {
		t.Errorf("delete redirect out = %q, want %q", out, wantOut)
	}
	// Already deleted page.
	_, err = c.run("delete", "for_good")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("already deleted: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: for_good" {
		t.Errorf("already deleted err = %q", err.Error())
	}
	// Nonexistent page.
	_, err = c.run("delete", "missing")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("missing: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("missing err = %q", err.Error())
	}
	// Slug contains slash.
	_, err = c.run("delete", "bad/slug")
	if !errors.Is(err, wikied.ErrInvalidSlug) {
		t.Errorf("invalid slug: got %v, want ErrInvalidSlug", err)
	}
	// Explicit blank author flag.
	_, err = c.run("delete", "-author", "   ", "for_good")
	if !errors.Is(err, wikied.ErrInvalidAuthor) {
		t.Errorf("invalid author: got %v, want ErrInvalidAuthor", err)
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("delete", helpFlag)
		if out != deleteUsage+"\n" {
			t.Errorf("delete %s out = %q, want %q", helpFlag, out, deleteUsage+"\n")
		}
	}
	badArgsList := [][]string{
		{"delete"},           // missing required slug argument
		{"delete", "a", "b"}, // too many positional arguments
	}
	for _, badArgs := range badArgsList {
		_, err = c.run(badArgs...)
		if err == nil {
			t.Fatalf("%v: got nil error", badArgs)
		}
		if !strings.Contains(err.Error(), deleteUsage) {
			t.Errorf("%v err = %q, want %q", badArgs, err.Error(), deleteUsage)
		}
	}
	// Undefined flag.
	_, err = c.run("delete", "-unknown", "for_good")
	if err == nil {
		t.Fatal("unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("unknown flag err = %q", err.Error())
	}
}

func TestRestore(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.run("restore", "oz")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	c.mustRunWithInput("first version\n", "create", "defying_gravity")
	c.mustRun("delete", "defying_gravity")
	// Restore by slug with normalization and explicit author.
	out := c.mustRun("restore", "-author", " glinda ", "  Defying  Gravity ")
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	p, err := r.Get("defying_gravity")
	if err != nil {
		t.Fatalf("Get restored: %v", err)
	}
	wantOut := fmt.Sprintf("restored %s %s\n", p.Slug, p.HeadRev)
	if out != wantOut {
		t.Errorf("restore out = %q, want %q", out, wantOut)
	}
	if p.Body != "first version\n" {
		t.Errorf("body = %q, want %q", p.Body, "first version\n")
	}
	rev, err := r.Revision(p.HeadRev)
	if err != nil {
		t.Fatalf("Revision: %v", err)
	}
	if rev.Author != "glinda" {
		t.Errorf("author = %q, want %q", rev.Author, "glinda")
	}
	// Restore to a new slug with -as when original slug is in use.
	c.mustRun("delete", "defying_gravity")
	c.mustRunWithInput("replacement\n", "create", "defying_gravity")
	// Target slug already exists by default.
	_, err = c.run("restore", "defying_gravity")
	if !errors.Is(err, wikied.ErrPageExists) {
		t.Errorf("restore conflict: got %v, want ErrPageExists", err)
	}
	if err.Error() != "page already exists: defying_gravity" {
		t.Errorf("restore conflict err = %q", err.Error())
	}
	out = c.mustRun("restore", "-as", norm.NFD.String("중력을 벗어나"), "defying_gravity")
	p2, err := r.Get("중력을_벗어나")
	if err != nil {
		t.Fatalf("Get restored -as: %v", err)
	}
	wantOut = fmt.Sprintf("restored %s %s\n", p2.Slug, p2.HeadRev)
	if out != wantOut {
		t.Errorf("restore -as out = %q, want %q", out, wantOut)
	}
	if p2.Body != "first version\n" {
		t.Errorf("body -as = %q, want %q", p2.Body, "first version\n")
	}
	// Multiple deleted pages with the same slug require -id disambiguation.
	c.mustRunWithInput("draft one\n", "create", "popular")
	c.mustRun("delete", "popular")
	c.mustRunWithInput("draft two\n", "create", "popular")
	c.mustRun("delete", "popular")
	deleted, err := r.Deleted("popular")
	if err != nil {
		t.Fatalf("Deleted popular: %v", err)
	}
	if len(deleted) != 2 {
		t.Fatalf("Deleted popular len = %d, want 2", len(deleted))
	}
	// Ambiguous slug without -id lists candidate page IDs.
	_, err = c.run("restore", "popular")
	if err == nil {
		t.Fatal("ambiguous restore: got nil error")
	}
	for _, dp := range deleted {
		if !strings.Contains(err.Error(), dp.PageID) {
			t.Errorf("ambiguous err %q missing page_id %s", err.Error(), dp.PageID)
		}
	}
	// Disambiguate using -id to restore the older deleted page.
	older := deleted[1]
	newer := deleted[0]
	out = c.mustRun("restore", "-id", older.PageID)
	p3, err := r.Get("popular")
	if err != nil {
		t.Fatalf("Get restored by id: %v", err)
	}
	wantOut = fmt.Sprintf("restored %s %s\n", p3.Slug, p3.HeadRev)
	if out != wantOut {
		t.Errorf("restore -id out = %q, want %q", out, wantOut)
	}
	if p3.PageID != older.PageID || p3.Body != "draft one\n" {
		t.Errorf("restored page = (%s, %q), want (%s, %q)", p3.PageID, p3.Body, older.PageID, "draft one\n")
	}
	// Restore the second deleted page using -id and -as.
	out = c.mustRun("restore", "-id", newer.PageID, "-as", "Popular Two")
	p4, err := r.Get("popular_two")
	if err != nil {
		t.Fatalf("Get restored -id -as: %v", err)
	}
	wantOut = fmt.Sprintf("restored %s %s\n", p4.Slug, p4.HeadRev)
	if out != wantOut {
		t.Errorf("restore -id -as out = %q, want %q", out, wantOut)
	}
	if p4.Body != "draft two\n" {
		t.Errorf("body = %q, want %q", p4.Body, "draft two\n")
	}
	// Restore active page by -id fails with ErrPageNotDeleted.
	_, err = c.run("restore", "-id", p3.PageID)
	if !errors.Is(err, wikied.ErrPageNotDeleted) {
		t.Errorf("restore active: got %v, want ErrPageNotDeleted", err)
	}
	if err.Error() != "page is not deleted: "+p3.PageID {
		t.Errorf("restore active err = %q", err.Error())
	}
	// Unknown page_id.
	_, err = c.run("restore", "-id", "no-such-id")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("unknown id: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: no-such-id" {
		t.Errorf("unknown id err = %q", err.Error())
	}
	// No deleted page at slug.
	_, err = c.run("restore", "missing")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("missing slug: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("missing slug err = %q", err.Error())
	}
	// Invalid lookup slug.
	_, err = c.run("restore", "bad/slug")
	if !errors.Is(err, wikied.ErrInvalidSlug) {
		t.Errorf("invalid slug: got %v, want ErrInvalidSlug", err)
	}
	// Invalid target -as slug.
	_, err = c.run("restore", "-as", "bad/slug", "popular")
	if !errors.Is(err, wikied.ErrInvalidSlug) {
		t.Errorf("invalid -as slug: got %v, want ErrInvalidSlug", err)
	}
	// Explicit blank author flag.
	_, err = c.run("restore", "-author", "   ", "popular")
	if !errors.Is(err, wikied.ErrInvalidAuthor) {
		t.Errorf("invalid author: got %v, want ErrInvalidAuthor", err)
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("restore", helpFlag)
		if out != restoreUsage+"\n" {
			t.Errorf("restore %s out = %q, want %q", helpFlag, out, restoreUsage+"\n")
		}
	}
	badArgsList := [][]string{
		{"restore"},                     // missing slug or -id
		{"restore", "a", "b"},           // too many positional arguments
		{"restore", "-id", "abc", "oz"}, // both -id and positional slug
	}
	for _, badArgs := range badArgsList {
		_, err = c.run(badArgs...)
		if err == nil {
			t.Fatalf("%v: got nil error", badArgs)
		}
		if !strings.Contains(err.Error(), restoreUsage) {
			t.Errorf("%v err = %q, want %q", badArgs, err.Error(), restoreUsage)
		}
	}
	// Undefined flag.
	_, err = c.run("restore", "-unknown", "popular")
	if err == nil {
		t.Fatal("unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("unknown flag err = %q", err.Error())
	}
}

func TestList(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.run("list")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	if err.Error() != "repository not found" {
		t.Errorf("outside repo err = %q", err.Error())
	}
	c.mustRun("init")
	// Empty repository produces no output.
	out := c.mustRun("list")
	if out != "" {
		t.Errorf("empty list out = %q, want empty", out)
	}
	out = c.mustRun("list", "-deleted")
	if out != "" {
		t.Errorf("empty deleted list out = %q, want empty", out)
	}
	// Create pages and delete some to test active and deleted listings.
	c.mustRunWithInput("1\n", "create", "popular")
	c.mustRunWithInput("2\n", "create", "defying_gravity")
	c.mustRunWithInput("3\n", "create", "for_good")
	c.mustRun("delete", "popular")
	c.mustRunWithInput("4\n", "create", "popular")
	c.mustRun("delete", "popular")
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	active, err := r.List(-1, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var wantActive strings.Builder
	for _, p := range active {
		fmt.Fprintf(&wantActive, "%s\t%s\t%s\n", p.Slug, p.PageID, p.UpdatedAt.UTC().Format(time.RFC3339))
	}
	out = c.mustRun("list")
	if out != wantActive.String() {
		t.Errorf("list active out = %q, want %q", out, wantActive.String())
	}
	// Pagination with -limit and -offset.
	out = c.mustRun("list", "-limit", "1", "-offset", "1")
	wantSlice := fmt.Sprintf("%s\t%s\t%s\n", active[1].Slug, active[1].PageID, active[1].UpdatedAt.UTC().Format(time.RFC3339))
	if out != wantSlice {
		t.Errorf("list paginated out = %q, want %q", out, wantSlice)
	}
	// Deleted listing with --deleted returns most recently deleted first.
	deleted, err := r.ListDeleted(-1, 0)
	if err != nil {
		t.Fatalf("ListDeleted: %v", err)
	}
	var wantDeleted strings.Builder
	for _, p := range deleted {
		fmt.Fprintf(&wantDeleted, "%s\t%s\t%s\n", p.Slug, p.PageID, p.UpdatedAt.UTC().Format(time.RFC3339))
	}
	out = c.mustRun("list", "--deleted")
	if out != wantDeleted.String() {
		t.Errorf("list deleted out = %q, want %q", out, wantDeleted.String())
	}
	out = c.mustRun("list", "-deleted", "-limit", "1")
	wantDeletedOne := fmt.Sprintf("%s\t%s\t%s\n", deleted[0].Slug, deleted[0].PageID, deleted[0].UpdatedAt.UTC().Format(time.RFC3339))
	if out != wantDeletedOne {
		t.Errorf("list deleted limit out = %q, want %q", out, wantDeletedOne)
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("list", helpFlag)
		if out != listUsage+"\n" {
			t.Errorf("list %s out = %q, want %q", helpFlag, out, listUsage+"\n")
		}
	}
	// Unexpected positional argument.
	_, err = c.run("list", "extra")
	if err == nil || !strings.Contains(err.Error(), listUsage) {
		t.Errorf("extra arg: got %v, want %q", err, listUsage)
	}
	// Undefined flag.
	_, err = c.run("list", "-unknown")
	if err == nil {
		t.Fatal("unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("unknown flag err = %q", err.Error())
	}
}
