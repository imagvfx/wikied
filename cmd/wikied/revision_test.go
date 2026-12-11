package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/imagvfx/wikied"
	"golang.org/x/text/unicode/norm"
)

func formatRevs(revs []wikied.Revision) string {
	var b strings.Builder
	for _, rev := range revs {
		fmt.Fprintf(
			&b,
			"%s\t%s\t%s\t%s\t%s\n",
			rev.RevHash,
			rev.Time.UTC().Format(time.RFC3339),
			rev.Op,
			rev.Slug,
			rev.Author,
		)
	}
	return b.String()
}

func TestLog(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.run("log")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	// Empty repository produces no output.
	out := c.mustRun("log")
	if out != "" {
		t.Errorf("empty log out = %q, want empty", out)
	}
	// Build history across two pages including edit, rename, and delete.
	c.mustRunWithInput("v1\n", "create", "defying_gravity")
	c.mustRunWithInput("v2\n", "edit", "-author", "glinda", "defying_gravity")
	c.mustRun("rename", "defying_gravity", "중력을_벗어나")
	c.mustRunWithInput("pop\n", "create", "popular")
	c.mustRun("delete", "popular")
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	// Global recent changes.
	allRevs, err := r.Changes(-1, 0)
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	out = c.mustRun("log")
	if out != formatRevs(allRevs) {
		t.Errorf("global log out = %q, want %q", out, formatRevs(allRevs))
	}
	// Pagination on global changes.
	out = c.mustRun("log", "-limit", "2", "-offset", "1")
	if out != formatRevs(allRevs[1:3]) {
		t.Errorf("global log paginated out = %q, want %q", out, formatRevs(allRevs[1:3]))
	}
	// Per-page history by normalized NFD slug and by old redirect slug.
	p, err := r.Get("중력을_벗어나")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	pageRevs, err := r.History(p.PageID, -1, 0)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	out = c.mustRun("log", norm.NFD.String("중력을 벗어나"))
	if out != formatRevs(pageRevs) {
		t.Errorf("page log out = %q, want %q", out, formatRevs(pageRevs))
	}
	out = c.mustRun("log", "Defying Gravity")
	if out != formatRevs(pageRevs) {
		t.Errorf("redirect log out = %q, want %q", out, formatRevs(pageRevs))
	}
	// Per-page history of a deleted page using -id.
	deleted, err := r.Deleted("popular")
	if err != nil {
		t.Fatalf("Deleted: %v", err)
	}
	delRevs, err := r.History(deleted[0].PageID, -1, 0)
	if err != nil {
		t.Fatalf("History deleted: %v", err)
	}
	out = c.mustRun("log", "-id", deleted[0].PageID)
	if out != formatRevs(delRevs) {
		t.Errorf("deleted log out = %q, want %q", out, formatRevs(delRevs))
	}
	// Nonexistent slug.
	_, err = c.run("log", "missing")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("missing slug: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("missing slug err = %q", err.Error())
	}
	// Unknown page_id.
	_, err = c.run("log", "-id", "no-such-id")
	if !errors.Is(err, wikied.ErrPageNotFound) {
		t.Errorf("unknown id: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: no-such-id" {
		t.Errorf("unknown id err = %q", err.Error())
	}
	// Slug contains slash.
	_, err = c.run("log", "bad/slug")
	if !errors.Is(err, wikied.ErrInvalidSlug) {
		t.Errorf("invalid slug: got %v, want ErrInvalidSlug", err)
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("log", helpFlag)
		if out != logUsage+"\n" {
			t.Errorf("log %s out = %q, want %q", helpFlag, out, logUsage+"\n")
		}
	}
	badArgsList := [][]string{
		{"log", "a", "b"},           // too many positional arguments
		{"log", "-id", "abc", "oz"}, // both -id and positional slug
	}
	for _, badArgs := range badArgsList {
		_, err = c.run(badArgs...)
		if err == nil {
			t.Fatalf("%v: got nil error", badArgs)
		}
		if !strings.Contains(err.Error(), logUsage) {
			t.Errorf("%v err = %q, want %q", badArgs, err.Error(), logUsage)
		}
	}
	// Undefined flag.
	_, err = c.run("log", "-unknown")
	if err == nil {
		t.Fatal("unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("unknown flag err = %q", err.Error())
	}
}

func TestShow(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.run("show", "sha256:0000")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	body1 := "# Defying Gravity\n"
	body2 := "No trailing newline"
	c.mustRunWithInput(body1, "create", "defying_gravity")
	c.mustRunWithInput(body2, "edit", "-author", "glinda", "defying_gravity")
	c.mustRun("delete", "defying_gravity")
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()
	revs, err := r.Changes(-1, 0)
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	// revs is newest first: [delete, edit, create].
	delRev, editRev, createRev := revs[0], revs[1], revs[2]
	wantHeader := func(rev wikied.Revision) string {
		return fmt.Sprintf(
			"page %s\nparent %s\nop %s\nslug %s\ntext %s\nauthor %s\ntime %s\n",
			rev.PageID,
			rev.ParentHash,
			rev.Op,
			rev.Slug,
			rev.TextHash,
			rev.Author,
			rev.Time.UTC().Format(time.RFC3339),
		)
	}
	// Show create revision with empty parent and body text.
	out := c.mustRun("show", createRev.RevHash)
	wantCreate := wantHeader(createRev) + "\n" + body1
	if out != wantCreate {
		t.Errorf("show create out = %q, want %q", out, wantCreate)
	}
	// Show edit revision with parent and verbatim body without trailing newline.
	out = c.mustRun("show", editRev.RevHash)
	wantEdit := wantHeader(editRev) + "\n" + body2
	if out != wantEdit {
		t.Errorf("show edit out = %q, want %q", out, wantEdit)
	}
	// Show delete revision with empty text hash prints header only.
	out = c.mustRun("show", delRev.RevHash)
	wantDel := wantHeader(delRev)
	if out != wantDel {
		t.Errorf("show delete out = %q, want %q", out, wantDel)
	}
	// Nonexistent revision hash.
	missingRev := "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	_, err = c.run("show", missingRev)
	if !errors.Is(err, wikied.ErrRevisionNotFound) {
		t.Errorf("missing rev: got %v, want ErrRevisionNotFound", err)
	}
	if err.Error() != "revision not found: "+missingRev {
		t.Errorf("missing rev err = %q", err.Error())
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("show", helpFlag)
		if out != showUsage+"\n" {
			t.Errorf("show %s out = %q, want %q", helpFlag, out, showUsage+"\n")
		}
	}
	badArgsList := [][]string{
		{"show"},           // missing required revision hash
		{"show", "a", "b"}, // too many positional arguments
	}
	for _, badArgs := range badArgsList {
		_, err = c.run(badArgs...)
		if err == nil {
			t.Fatalf("%v: got nil error", badArgs)
		}
		if !strings.Contains(err.Error(), showUsage) {
			t.Errorf("%v err = %q, want %q", badArgs, err.Error(), showUsage)
		}
	}
	// Undefined flag.
	_, err = c.run("show", "-unknown", createRev.RevHash)
	if err == nil {
		t.Fatal("unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("unknown flag err = %q", err.Error())
	}
}
