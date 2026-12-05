package wikied

import (
	"errors"
	"testing"
)

// TestCreateAndGet checks page creation, retrieval, and error cases.
func TestCreateAndGet(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	body := "# Defying Gravity\n"
	rev, err := r.Create("defying_gravity", body, "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if rev.PageID == "" ||
		rev.Op != "create" ||
		rev.Slug != "defying_gravity" ||
		rev.TextHash != hashBytes([]byte(body)) {
		t.Fatalf("Create: unexpected revision: %+v", rev)
	}
	if rev.RevHash != rev.Hash() {
		t.Fatalf("Create: RevHash = %q, want %q", rev.RevHash, rev.Hash())
	}
	p, err := r.Get("defying_gravity")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.PageID != rev.PageID ||
		p.Slug != "defying_gravity" ||
		p.HeadRev != rev.RevHash ||
		p.TextHash != rev.TextHash ||
		p.Body != body ||
		!p.UpdatedAt.Equal(rev.Time) {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	_, err = r.Create("defying_gravity", "dup", "elphaba")
	if !errors.Is(err, ErrPageExists) {
		t.Fatalf("Create: got %v, want ErrPageExists", err)
	}
	_, err = r.Create("", body, "elphaba")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Create: got %v, want ErrInvalidSlug", err)
	}
	_, err = r.Create("Defying_Gravity", body, "elphaba")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Create: got %v, want ErrInvalidSlug", err)
	}
	_, err = r.Create("중력을_벗어나", body, " ")
	if !errors.Is(err, ErrInvalidAuthor) {
		t.Fatalf("Create: got %v, want ErrInvalidAuthor", err)
	}
	_, err = r.Get("missing")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Get: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Get("")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Get: got %v, want ErrInvalidSlug", err)
	}
	_, err = r.Get("Defying_Gravity")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Get: got %v, want ErrInvalidSlug", err)
	}
}

// TestEdit checks page updates and edit error cases.
func TestEdit(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	rev1, err := r.Create("what_is_this_feeling", "# What Is This Feeling?\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	body := "# What Is This Feeling?\n\nUnadulterated loathing.\n"
	rev2, err := r.Edit(rev1.PageID, rev1.RevHash, body, "glinda")
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if rev2.PageID != rev1.PageID ||
		rev2.ParentHash != rev1.RevHash ||
		rev2.Op != "edit" ||
		rev2.Slug != "what_is_this_feeling" ||
		rev2.TextHash != hashBytes([]byte(body)) ||
		rev2.Author != "glinda" {
		t.Fatalf("Edit: unexpected revision: %+v", rev2)
	}
	if rev2.RevHash != rev2.Hash() {
		t.Fatalf("Edit: RevHash = %q, want %q", rev2.RevHash, rev2.Hash())
	}
	p, err := r.Get("what_is_this_feeling")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.HeadRev != rev2.RevHash ||
		p.TextHash != rev2.TextHash ||
		p.Body != body ||
		!p.UpdatedAt.Equal(rev2.Time) {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	_, err = r.Edit(rev1.PageID, rev1.RevHash, "# stale\n", "glinda")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Edit: got %v, want ErrConflict", err)
	}
	_, err = r.Edit(rev1.PageID, rev2.RevHash, body, "glinda")
	if !errors.Is(err, ErrNoChange) {
		t.Fatalf("Edit: got %v, want ErrNoChange", err)
	}
	_, err = r.Edit("missing", rev2.RevHash, "# missing\n", "glinda")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Edit: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Edit(rev1.PageID, rev2.RevHash, "# bad\n", " ")
	if !errors.Is(err, ErrInvalidAuthor) {
		t.Fatalf("Edit: got %v, want ErrInvalidAuthor", err)
	}
}

// TestRename checks page renaming, redirect resolution, and error cases.
func TestRename(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	rev1, err := r.Create("no_one_mourns_the_wicked", "# No One Mourns the Wicked\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Rename and check direct and redirect lookup.
	rev2, err := r.Rename(rev1.PageID, rev1.RevHash, "thank_goodness", "glinda")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if rev2.PageID != rev1.PageID ||
		rev2.ParentHash != rev1.RevHash ||
		rev2.Op != "rename" ||
		rev2.Slug != "thank_goodness" ||
		rev2.TextHash != rev1.TextHash ||
		rev2.Author != "glinda" {
		t.Fatalf("Rename: unexpected revision: %+v", rev2)
	}
	if rev2.RevHash != rev2.Hash() {
		t.Fatalf("Rename: RevHash = %q, want %q", rev2.RevHash, rev2.Hash())
	}
	for _, slug := range []string{"thank_goodness", "no_one_mourns_the_wicked"} {
		p, err := r.Get(slug)
		if err != nil {
			t.Fatalf("Get(%q): %v", slug, err)
		}
		if p.PageID != rev1.PageID || p.Slug != "thank_goodness" || p.HeadRev != rev2.RevHash {
			t.Fatalf("Get(%q): unexpected page: %+v", slug, p)
		}
	}
	// Rename back to original slug.
	rev3, err := r.Rename(rev1.PageID, rev2.RevHash, "no_one_mourns_the_wicked", "glinda")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	p, err := r.Get("thank_goodness")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.Slug != "no_one_mourns_the_wicked" || p.HeadRev != rev3.RevHash {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Check error cases.
	_, err = r.Rename(rev1.PageID, rev2.RevHash, "other", "glinda")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Rename: got %v, want ErrConflict", err)
	}
	_, err = r.Rename(rev1.PageID, rev3.RevHash, "no_one_mourns_the_wicked", "glinda")
	if !errors.Is(err, ErrNoChange) {
		t.Fatalf("Rename: got %v, want ErrNoChange", err)
	}
	_, err = r.Create("중력을_벗어나", "# 중력을 벗어나\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = r.Rename(rev1.PageID, rev3.RevHash, "중력을_벗어나", "glinda")
	if !errors.Is(err, ErrPageExists) {
		t.Fatalf("Rename: got %v, want ErrPageExists", err)
	}
	_, err = r.Rename("missing", rev3.RevHash, "other", "glinda")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Rename: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Rename(rev1.PageID, rev3.RevHash, "", "glinda")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Rename: got %v, want ErrInvalidSlug", err)
	}
	_, err = r.Rename(rev1.PageID, rev3.RevHash, "other", " ")
	if !errors.Is(err, ErrInvalidAuthor) {
		t.Fatalf("Rename: got %v, want ErrInvalidAuthor", err)
	}
}

// TestDelete checks page deletion, slug reuse, and error cases.
func TestDelete(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	rev1, err := r.Create("wizard_and_i", "# The Wizard and I\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Delete page and check revision.
	rev2, err := r.Delete(rev1.PageID, rev1.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if rev2.PageID != rev1.PageID ||
		rev2.ParentHash != rev1.RevHash ||
		rev2.Op != "delete" ||
		rev2.Slug != "wizard_and_i" ||
		rev2.TextHash != "" ||
		rev2.Author != "elphaba" {
		t.Fatalf("Delete: unexpected revision: %+v", rev2)
	}
	if rev2.RevHash != rev2.Hash() {
		t.Fatalf("Delete: RevHash = %q, want %q", rev2.RevHash, rev2.Hash())
	}
	// Check deleted page is inaccessible.
	_, err = r.Get("wizard_and_i")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Get: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Edit(rev1.PageID, rev2.RevHash, "# edit\n", "morrible")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Edit: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Rename(rev1.PageID, rev2.RevHash, "wonderful", "morrible")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Rename: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Delete(rev1.PageID, rev2.RevHash, "morrible")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Delete: got %v, want ErrPageNotFound", err)
	}
	// Reuse deleted slug and check error cases.
	rev3, err := r.Create("wizard_and_i", "# Official Oz Notice\n", "morrible")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = r.Delete(rev3.PageID, "stale", "morrible")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Delete: got %v, want ErrConflict", err)
	}
	_, err = r.Delete("missing", rev3.RevHash, "morrible")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Delete: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Delete(rev3.PageID, rev3.RevHash, " ")
	if !errors.Is(err, ErrInvalidAuthor) {
		t.Fatalf("Delete: got %v, want ErrInvalidAuthor", err)
	}
}

// TestRestore checks page restoration, slug override, and error cases.
func TestRestore(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	body := "# As Long as You're Mine\n"
	rev1, err := r.Create("as_long_as_youre_mine", body, "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	rev2, err := r.Delete(rev1.PageID, rev1.RevHash, "fiyero")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Restore with stale parent fails with conflict.
	_, err = r.Restore(rev1.PageID, rev1.RevHash, "", "fiyero")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Restore: got %v, want ErrConflict", err)
	}
	// Restore to original slug and check revision and page.
	rev3, err := r.Restore(rev1.PageID, rev2.RevHash, "", "elphaba")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if rev3.PageID != rev1.PageID ||
		rev3.ParentHash != rev2.RevHash ||
		rev3.Op != "restore" ||
		rev3.Slug != "as_long_as_youre_mine" ||
		rev3.TextHash != rev1.TextHash ||
		rev3.Author != "elphaba" {
		t.Fatalf("Restore: unexpected revision: %+v", rev3)
	}
	if rev3.RevHash != rev3.Hash() {
		t.Fatalf("Restore: RevHash = %q, want %q", rev3.RevHash, rev3.Hash())
	}
	p, err := r.Get("as_long_as_youre_mine")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.PageID != rev1.PageID ||
		p.Slug != "as_long_as_youre_mine" ||
		p.HeadRev != rev3.RevHash ||
		p.TextHash != rev1.TextHash ||
		p.Body != body ||
		!p.UpdatedAt.Equal(rev3.Time) {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Restore an active page fails.
	_, err = r.Restore(rev1.PageID, rev3.RevHash, "", "elphaba")
	if !errors.Is(err, ErrPageNotDeleted) {
		t.Fatalf("Restore: got %v, want ErrPageNotDeleted", err)
	}
	// Restore to a new slug when original slug is taken.
	rev4, err := r.Delete(rev1.PageID, rev3.RevHash, "fiyero")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	_, err = r.Create("as_long_as_youre_mine", "# As Long as You're Mine (Reprise)\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = r.Restore(rev1.PageID, rev4.RevHash, "", "elphaba")
	if !errors.Is(err, ErrPageExists) {
		t.Fatalf("Restore: got %v, want ErrPageExists", err)
	}
	rev5, err := r.Restore(rev1.PageID, rev4.RevHash, "no_good_deed", "elphaba")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if rev5.Slug != "no_good_deed" || rev5.TextHash != rev1.TextHash {
		t.Fatalf("Restore: unexpected revision: %+v", rev5)
	}
	p, err = r.Get("no_good_deed")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.PageID != rev1.PageID || p.Slug != "no_good_deed" || p.HeadRev != rev5.RevHash || p.Body != body {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Check remaining error cases.
	_, err = r.Restore("missing", rev5.RevHash, "", "elphaba")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Restore: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Restore(rev1.PageID, rev5.RevHash, "@bad", "elphaba")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Restore: got %v, want ErrInvalidSlug", err)
	}
	_, err = r.Restore(rev1.PageID, rev5.RevHash, "", " ")
	if !errors.Is(err, ErrInvalidAuthor) {
		t.Fatalf("Restore: got %v, want ErrInvalidAuthor", err)
	}
}

// TestDeleted checks lookup of deleted pages by slug, ordering, and error cases.
func TestDeleted(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	got, err := r.Deleted("wizard_and_i")
	if err != nil {
		t.Fatalf("Deleted: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("Deleted: got %d pages, want 0", len(got))
	}
	// Create, edit, and delete first page.
	rev1, err := r.Create("wizard_and_i", "# The Wizard and I\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	body1 := "# The Wizard and I\n\nMy future is unlimited.\n"
	edit1, err := r.Edit(rev1.PageID, rev1.RevHash, body1, "elphaba")
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	del1, err := r.Delete(rev1.PageID, edit1.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Create and delete second page at the same slug, plus an active third page.
	body2 := "# The Wizard and I\n\nA celebration throughout Oz.\n"
	rev2, err := r.Create("wizard_and_i", body2, "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	del2, err := r.Delete(rev2.PageID, rev2.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	_, err = r.Create("wizard_and_i", "# The Wizard and I\n\nThe Wizard will see you now.\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Verify newest-first ordering and pre-delete body retrieval.
	got, err = r.Deleted("wizard_and_i")
	if err != nil {
		t.Fatalf("Deleted: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("Deleted: got %d pages, want 2", len(got))
	}
	if got[0].PageID != rev2.PageID ||
		got[0].Slug != "wizard_and_i" ||
		got[0].HeadRev != del2.RevHash ||
		got[0].TextHash != rev2.TextHash ||
		got[0].Body != body2 ||
		!got[0].UpdatedAt.Equal(del2.Time) {
		t.Fatalf("Deleted[0]: unexpected page: %+v", got[0])
	}
	if got[1].PageID != rev1.PageID ||
		got[1].Slug != "wizard_and_i" ||
		got[1].HeadRev != del1.RevHash ||
		got[1].TextHash != edit1.TextHash ||
		got[1].Body != body1 ||
		!got[1].UpdatedAt.Equal(del1.Time) {
		t.Fatalf("Deleted[1]: unexpected page: %+v", got[1])
	}
	// Restored page is no longer returned by Deleted.
	_, err = r.Restore(got[1].PageID, got[1].HeadRev, "wizard_and_i_draft", "elphaba")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	got, err = r.Deleted("wizard_and_i")
	if err != nil {
		t.Fatalf("Deleted: %v", err)
	}
	if len(got) != 1 || got[0].PageID != rev2.PageID {
		t.Fatalf("Deleted after Restore: unexpected pages: %+v", got)
	}
	// Check invalid slug error cases.
	_, err = r.Deleted("")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Deleted: got %v, want ErrInvalidSlug", err)
	}
	_, err = r.Deleted("a/b")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Deleted: got %v, want ErrInvalidSlug", err)
	}
}

// TestList verifies listing active pages with ordering and pagination.
func TestList(t *testing.T) {
	dir := t.TempDir()
	r, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	// Empty repository returns no pages.
	got, err := r.List(10, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("List: got %d pages, want 0", len(got))
	}
	revPopular, err := r.Create("popular", "# Popular\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	revDefying, err := r.Create("defying_gravity", "# Defying Gravity\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	revForGood, err := r.Create("for_good", "# For Good\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Deleted page is excluded from List.
	revWizard, err := r.Create("wizard_and_i", "# The Wizard and I\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = r.Delete(revWizard.PageID, revWizard.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Negative limit returns all active pages ordered by slug.
	got, err = r.List(-1, -1)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("List: got %d pages, want 3", len(got))
	}
	if got[0].PageID != revDefying.PageID ||
		got[0].Slug != "defying_gravity" ||
		got[0].HeadRev != revDefying.RevHash ||
		got[0].TextHash != revDefying.TextHash ||
		!got[0].UpdatedAt.Equal(revDefying.Time) {
		t.Fatalf("List[0]: unexpected page: %+v", got[0])
	}
	if got[1].PageID != revForGood.PageID || got[1].Slug != "for_good" {
		t.Fatalf("List[1]: unexpected page: %+v", got[1])
	}
	if got[2].PageID != revPopular.PageID || got[2].Slug != "popular" {
		t.Fatalf("List[2]: unexpected page: %+v", got[2])
	}
	// Limit and offset paginate the result.
	got, err = r.List(1, 1)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 || got[0].Slug != "for_good" {
		t.Fatalf("List(1, 1): unexpected pages: %+v", got)
	}
	// Zero limit returns no pages.
	got, err = r.List(0, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("List(0, 0): got %d pages, want 0", len(got))
	}
}
