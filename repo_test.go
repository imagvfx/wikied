package wikied

import (
	"errors"
	"os"
	"path/filepath"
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
	_, err = Init(dir)
	if !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("second Init: got %v, want ErrAlreadyExists", err)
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
