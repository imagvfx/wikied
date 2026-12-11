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
	// Nonexistent page ID.
	_, err = r.History("missing", 10, 0)
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("History: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("History err = %q", err.Error())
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

func assertRevision(t *testing.T, got, want Revision) {
	t.Helper()
	if !got.Time.Equal(want.Time) {
		t.Fatalf("Time = %v, want %v", got.Time, want.Time)
	}
	want.Time = got.Time
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestChanges(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	got, err := r.Changes(-1, -1)
	if err != nil {
		t.Fatalf("Changes empty: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d revisions, want 0", len(got))
	}
	// Interleave operations across two pages, including delete and restore.
	revA1, err := r.Create("popular", "# Popular\n", "glinda")
	if err != nil {
		t.Fatalf("Create A: %v", err)
	}
	revB1, err := r.Create("defying_gravity", "# Defying Gravity\n", "elphaba")
	if err != nil {
		t.Fatalf("Create B: %v", err)
	}
	revA2, err := r.Edit(revA1.PageID, revA1.RevHash, "# Popular\n\nYou're gonna be popular.\n", "glinda")
	if err != nil {
		t.Fatalf("Edit A: %v", err)
	}
	revB2, err := r.Rename(revB1.PageID, revB1.RevHash, "unlimited", "elphaba")
	if err != nil {
		t.Fatalf("Rename B: %v", err)
	}
	revA3, err := r.Delete(revA1.PageID, revA2.RevHash, "glinda")
	if err != nil {
		t.Fatalf("Delete A: %v", err)
	}
	revA4, err := r.Restore(revA1.PageID, revA3.RevHash, "", "glinda")
	if err != nil {
		t.Fatalf("Restore A: %v", err)
	}
	revB3, err := r.Delete(revB1.PageID, revB2.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete B: %v", err)
	}
	// Verify full newest-to-oldest order across active and deleted pages.
	got, err = r.Changes(-1, -1)
	if err != nil {
		t.Fatalf("Changes all: %v", err)
	}
	want := []Revision{revB3, revA4, revA3, revB2, revA2, revB1, revA1}
	if len(got) != len(want) {
		t.Fatalf("got %d revisions, want %d", len(got), len(want))
	}
	for i := range want {
		assertRevision(t, got[i], want[i])
	}
	// Verify pagination with limit and offset.
	got, err = r.Changes(3, 2)
	if err != nil {
		t.Fatalf("Changes(3, 2): %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d revisions, want 3", len(got))
	}
	assertRevision(t, got[0], revA3)
	assertRevision(t, got[1], revB2)
	assertRevision(t, got[2], revA2)
	got, err = r.Changes(2, -1)
	if err != nil {
		t.Fatalf("Changes(2, -1): %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d revisions, want 2", len(got))
	}
	assertRevision(t, got[0], revB3)
	assertRevision(t, got[1], revA4)
	got, err = r.Changes(-1, 5)
	if err != nil {
		t.Fatalf("Changes(-1, 5): %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d revisions, want 2", len(got))
	}
	assertRevision(t, got[0], revB1)
	assertRevision(t, got[1], revA1)
	got, err = r.Changes(0, 0)
	if err != nil {
		t.Fatalf("Changes(0, 0): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d revisions, want 0", len(got))
	}
	got, err = r.Changes(10, 10)
	if err != nil {
		t.Fatalf("Changes(10, 10): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d revisions, want 0", len(got))
	}
}

// TestRevision checks retrieving individual revisions by hash and missing revision errors.
func TestRevision(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	// Nonexistent revision hash.
	_, err = r.Revision("sha256:missing")
	if !errors.Is(err, ErrRevisionNotFound) {
		t.Fatalf("Revision(missing): got %v, want ErrRevisionNotFound", err)
	}
	if err.Error() != "revision not found: sha256:missing" {
		t.Errorf("Revision(missing) err = %q", err.Error())
	}
	// Empty revision hash.
	_, err = r.Revision("")
	if !errors.Is(err, ErrRevisionNotFound) {
		t.Fatalf("Revision(empty): got %v, want ErrRevisionNotFound", err)
	}
	if err.Error() != "revision not found" {
		t.Errorf("Revision(empty) err = %q", err.Error())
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

// TestText checks retrieving text bodies by hash, empty bodies, and missing text errors.
func TestText(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	// Nonexistent text hash.
	_, err = r.Text("sha256:missing")
	if !errors.Is(err, ErrTextNotFound) {
		t.Fatalf("Text(missing): got %v, want ErrTextNotFound", err)
	}
	if err.Error() != "text not found: sha256:missing" {
		t.Errorf("Text(missing) err = %q", err.Error())
	}
	// Empty text hash.
	_, err = r.Text("")
	if !errors.Is(err, ErrTextNotFound) {
		t.Fatalf("Text(empty hash): got %v, want ErrTextNotFound", err)
	}
	if err.Error() != "text not found" {
		t.Errorf("Text(empty hash) err = %q", err.Error())
	}
	body1 := "# Defying Gravity\n"
	revCreate, err := r.Create("defying_gravity", body1, "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	body2 := "# Defying Gravity\n\nI'm flying high.\n"
	revEdit, err := r.Edit(revCreate.PageID, revCreate.RevHash, body2, "elphaba")
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	revDelete, err := r.Delete(revCreate.PageID, revEdit.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	revEmpty, err := r.Create("something_bad", "", "dillamond")
	if err != nil {
		t.Fatalf("Create empty: %v", err)
	}
	got, err := r.Text(revCreate.TextHash)
	if err != nil {
		t.Fatalf("Text(create): %v", err)
	}
	if got != body1 {
		t.Fatalf("Text(create): got %q, want %q", got, body1)
	}
	got, err = r.Text(revEdit.TextHash)
	if err != nil {
		t.Fatalf("Text(edit): %v", err)
	}
	if got != body2 {
		t.Fatalf("Text(edit): got %q, want %q", got, body2)
	}
	got, err = r.Text(revEmpty.TextHash)
	if err != nil {
		t.Fatalf("Text(empty body): %v", err)
	}
	if got != "" {
		t.Fatalf("Text(empty body): got %q, want empty", got)
	}
	// Delete revisions have an empty TextHash.
	_, err = r.Text(revDelete.TextHash)
	if !errors.Is(err, ErrTextNotFound) {
		t.Fatalf("Text(delete): got %v, want ErrTextNotFound", err)
	}
}
