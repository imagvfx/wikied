package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/imagvfx/wikied"
	_ "github.com/mattn/go-sqlite3"
)

func TestVerifyAndRebuild(t *testing.T) {
	c := newCLITest(t)
	t.Setenv("WIKIED_AUTHOR", "elphaba")
	// Outside a repository.
	_, err := c.run("verify")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("verify outside repo: got %v, want ErrRepoNotFound", err)
	}
	_, err = c.run("rebuild")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("rebuild outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	c.mustRunWithInput("# Oz\n", "create", "defying_gravity")
	c.mustRun("rename", "defying_gravity", "unlimited")
	c.mustRunWithInput("binary data", "blob", "put", "-name", "note.bin")
	// Clean repository verifies cleanly.
	out := c.mustRun("verify")
	if out != "ok\n" {
		t.Errorf("verify clean out = %q, want %q", out, "ok\n")
	}
	// Corrupt derived tables directly in wiki.db.
	db, err := sql.Open("sqlite3", filepath.Join(c.dir, ".wikied", "wiki.db"))
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	_, err = db.Exec(`DELETE FROM pages; DELETE FROM redirects;`)
	if err != nil {
		db.Close()
		t.Fatalf("corrupt derived tables: %v", err)
	}
	err = db.Close()
	if err != nil {
		t.Fatalf("db.Close: %v", err)
	}
	// Corrupted derived tables fail verification with ErrCorrupt.
	_, err = c.run("verify")
	if !errors.Is(err, wikied.ErrCorrupt) {
		t.Fatalf("verify corrupt: got %v, want ErrCorrupt", err)
	}
	// Rebuild from a nested directory restores derived tables and redirects.
	nested := filepath.Join(c.dir, "emerald", "city")
	err = os.MkdirAll(nested, 0755)
	if err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	t.Chdir(nested)
	out = c.mustRun("rebuild")
	if out != "rebuilt\n" {
		t.Errorf("rebuild out = %q, want %q", out, "rebuilt\n")
	}
	out = c.mustRun("verify")
	if out != "ok\n" {
		t.Errorf("verify after rebuild out = %q, want %q", out, "ok\n")
	}
	out = c.mustRun("get", "defying_gravity")
	if out != "# Oz\n" {
		t.Errorf("get after rebuild out = %q, want %q", out, "# Oz\n")
	}
	// Help flags, extra args, and unknown flags.
	cmdCases := []struct {
		name  string
		usage string
	}{
		{"verify", verifyUsage},
		{"rebuild", rebuildUsage},
	}
	for _, tc := range cmdCases {
		for _, helpFlag := range []string{"-h", "--help"} {
			out = c.mustRun(tc.name, helpFlag)
			if out != tc.usage+"\n" {
				t.Errorf("%s %s out = %q, want %q", tc.name, helpFlag, out, tc.usage+"\n")
			}
		}
		// Unexpected positional argument.
		_, err = c.run(tc.name, "extra")
		if err == nil || !strings.Contains(err.Error(), tc.usage) {
			t.Errorf("%s extra arg: got %v, want %q", tc.name, err, tc.usage)
		}
		// Undefined flag.
		_, err = c.run(tc.name, "-unknown")
		if err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
			t.Errorf("%s -unknown: got %v", tc.name, err)
		}
	}
}
