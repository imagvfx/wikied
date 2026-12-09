package wikied

import (
	"errors"
	"testing"
)

// TestHistory checks page revision history ordering, deletion handling, and pagination.
func TestHistory(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	_, err = r.History("missing", 10, 0)
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("History: got %v, want ErrPageNotFound", err)
	}
	// Create an unrelated page to verify histories stay isolated.
	_, err = r.Create("popular", "# Popular\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Create, edit, rename, and delete the target page.
	revCreate, err := r.Create("dancing_through_life", "# Dancing Through Life\n", "fiyero")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	revEdit, err := r.Edit(revCreate.PageID, revCreate.RevHash, "# Dancing Through Life\n\nLife's more painless for the brainless.\n", "fiyero")
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	revRename, err := r.Rename(revCreate.PageID, revEdit.RevHash, "one_short_day", "glinda")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	revDelete, err := r.Delete(revCreate.PageID, revRename.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Deleted page retains queryable history.
	got, err := r.History(revCreate.PageID, -1, -1)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(got) != 4 || got[0].RevHash != revDelete.RevHash {
		t.Fatalf("History while deleted: unexpected revisions: %+v", got)
	}
	// Restore and verify full newest-to-oldest revision fields.
	revRestore, err := r.Restore(revCreate.PageID, revDelete.RevHash, "", "elphaba")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	got, err = r.History(revCreate.PageID, -1, -1)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	want := []Revision{revRestore, revDelete, revRename, revEdit, revCreate}
	if len(got) != len(want) {
		t.Fatalf("History: got %d revisions, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].RevHash != want[i].RevHash ||
			got[i].PageID != want[i].PageID ||
			got[i].ParentHash != want[i].ParentHash ||
			got[i].Op != want[i].Op ||
			got[i].Slug != want[i].Slug ||
			got[i].TextHash != want[i].TextHash ||
			got[i].Author != want[i].Author ||
			!got[i].Time.Equal(want[i].Time) {
			t.Fatalf("History[%d]: got %+v, want %+v", i, got[i], want[i])
		}
	}
	// Verify pagination with limit and offset.
	got, err = r.History(revCreate.PageID, 2, 1)
	if err != nil {
		t.Fatalf("History(2, 1): %v", err)
	}
	if len(got) != 2 || got[0].RevHash != revDelete.RevHash || got[1].RevHash != revRename.RevHash {
		t.Fatalf("History(2, 1): unexpected revisions: %+v", got)
	}
	got, err = r.History(revCreate.PageID, 0, 0)
	if err != nil {
		t.Fatalf("History(0, 0): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("History(0, 0): got %d revisions, want 0", len(got))
	}
	got, err = r.History(revCreate.PageID, 10, 10)
	if err != nil {
		t.Fatalf("History(10, 10): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("History(10, 10): got %d revisions, want 0", len(got))
	}
}

// TestRevision checks retrieving individual revisions by hash and missing revision errors.
func TestRevision(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	_, err = r.Revision("sha256:missing")
	if !errors.Is(err, ErrRevisionNotFound) {
		t.Fatalf("Revision(missing): got %v, want ErrRevisionNotFound", err)
	}
	_, err = r.Revision("")
	if !errors.Is(err, ErrRevisionNotFound) {
		t.Fatalf("Revision(empty): got %v, want ErrRevisionNotFound", err)
	}
	revCreate, err := r.Create("for_good", "# For Good\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	revEdit, err := r.Edit(revCreate.PageID, revCreate.RevHash, "# For Good\n\nI have been changed for good.\n", "elphaba")
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	revDelete, err := r.Delete(revCreate.PageID, revEdit.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	for _, want := range []Revision{revCreate, revEdit, revDelete} {
		got, err := r.Revision(want.RevHash)
		if err != nil {
			t.Fatalf("Revision(%s): %v", want.Op, err)
		}
		if got.RevHash != want.RevHash ||
			got.PageID != want.PageID ||
			got.ParentHash != want.ParentHash ||
			got.Op != want.Op ||
			got.Slug != want.Slug ||
			got.TextHash != want.TextHash ||
			got.Author != want.Author ||
			!got.Time.Equal(want.Time) {
			t.Fatalf("Revision(%s): got %+v, want %+v", want.Op, got, want)
		}
	}
}
