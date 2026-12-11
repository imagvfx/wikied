package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	// Nonexistent page.
	_, err = c.run("get", "missing")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("missing: got %v, want ErrPageNotFound", err)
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
		{"get"},           // missing required slug argument
		{"get", "a", "b"}, // too many positional arguments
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
