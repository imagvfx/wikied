package wikied

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInitAndOpen checks repository creation, table setup, and reopening.
func TestInitAndOpen(t *testing.T) {
	dir := t.TempDir()
	r, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	for _, rel := range []string{
		".wikied/wiki.db",
		".wikied/blobs/sha256",
		".wikied/tmp",
	} {
		_, err = os.Stat(filepath.Join(dir, rel))
		if err != nil {
			t.Errorf("expected %s to exist: %v", rel, err)
		}
	}
	for _, table := range []string{"texts", "revisions", "blobs", "pages", "redirects"} {
		var name string
		err = r.db.QueryRow(
			`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`,
			table,
		).Scan(&name)
		if err != nil {
			t.Errorf("table %s not found: %v", table, err)
		}
	}
	err = r.Close()
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Repository already exists in dir.
	_, err = Init(dir)
	if !errors.Is(err, ErrRepoExists) {
		t.Fatalf("second Init: got %v, want ErrRepoExists", err)
	}
	wantRoot := filepath.Join(dir, ".wikied")
	if !strings.Contains(err.Error(), wantRoot) {
		t.Errorf("second Init err = %q, want %q", err.Error(), wantRoot)
	}
	r2, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	err = r2.Close()
	if err != nil {
		t.Fatalf("Close reopened repo: %v", err)
	}
}

func TestOpenMissingRepo(t *testing.T) {
	dir := t.TempDir()
	// Empty directory has no .wikied directory.
	_, err := Open(dir)
	if !errors.Is(err, ErrRepoNotFound) {
		t.Fatalf("Open empty dir: got %v, want ErrRepoNotFound", err)
	}
	wantRoot := filepath.Join(dir, ".wikied")
	if !strings.Contains(err.Error(), wantRoot) {
		t.Errorf("Open empty dir err = %q, want %q", err.Error(), wantRoot)
	}
	// .wikied directory exists without wiki.db.
	err = os.Mkdir(wantRoot, 0755)
	if err != nil {
		t.Fatalf("Mkdir .wikied: %v", err)
	}
	_, err = Open(dir)
	if !errors.Is(err, ErrRepoNotFound) {
		t.Fatalf("Open without wiki.db: got %v, want ErrRepoNotFound", err)
	}
	if !strings.Contains(err.Error(), wantRoot) {
		t.Errorf("Open without wiki.db err = %q, want %q", err.Error(), wantRoot)
	}
	_, err = os.Stat(filepath.Join(dir, ".wikied", "wiki.db"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("wiki.db should not exist: %v", err)
	}
}

func TestErrorWrapping(t *testing.T) {
	cases := []struct {
		err  error
		base error
		msg  string
	}{
		{ErrRepoNotFound, ErrNotFound, "repository not found"},
		{ErrPageNotFound, ErrNotFound, "page not found"},
		{ErrRevisionNotFound, ErrNotFound, "revision not found"},
		{ErrTextNotFound, ErrNotFound, "text not found"},
		{ErrBlobNotFound, ErrNotFound, "blob not found"},
		{ErrRepoExists, ErrExists, "repository already exists"},
		{ErrPageExists, ErrExists, "page already exists"},
		{ErrInvalidSlug, ErrInvalid, "invalid slug"},
		{ErrInvalidAuthor, ErrInvalid, "invalid author"},
		{ErrInvalidFilename, ErrInvalid, "invalid filename"},
		{ErrInvalidHash, ErrInvalid, "invalid hash"},
	}
	for _, tc := range cases {
		if !errors.Is(tc.err, tc.base) {
			t.Errorf("%v does not match %v", tc.err, tc.base)
		}
		if tc.err.Error() != tc.msg {
			t.Errorf("got %q, want %q", tc.err.Error(), tc.msg)
		}
	}
	_, err := NormalizeSlug("")
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("NormalizeSlug empty: got %v, want ErrInvalid", err)
	}
	err = validateAuthor("")
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("validateAuthor empty: got %v, want ErrInvalid", err)
	}
}
