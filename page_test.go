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
		rev.TextHash != digestBytes([]byte(body)).String() {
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
		p.Slug != rev.Slug ||
		p.HeadRev != rev.RevHash ||
		p.TextHash != rev.TextHash ||
		p.Body != body ||
		p.Deleted ||
		!p.UpdatedAt.Equal(rev.Time) {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Duplicate active slug.
	_, err = r.Create("defying_gravity", "dup", "elphaba")
	if !errors.Is(err, ErrPageExists) {
		t.Fatalf("Create: got %v, want ErrPageExists", err)
	}
	if err.Error() != "page already exists: defying_gravity" {
		t.Errorf("Create err = %q", err.Error())
	}
	// Empty slug.
	_, err = r.Create("", body, "elphaba")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Create: got %v, want ErrInvalidSlug", err)
	}
	// Unnormalized uppercase slug.
	_, err = r.Create("Defying_Gravity", body, "elphaba")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Create: got %v, want ErrInvalidSlug", err)
	}
	// Whitespace-only author.
	_, err = r.Create("중력을_벗어나", body, " ")
	if !errors.Is(err, ErrInvalidAuthor) {
		t.Fatalf("Create: got %v, want ErrInvalidAuthor", err)
	}
	// Nonexistent slug.
	_, err = r.Get("missing")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Get: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("Get err = %q", err.Error())
	}
	// Empty slug.
	_, err = r.Get("")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Get: got %v, want ErrInvalidSlug", err)
	}
	// Unnormalized uppercase slug.
	_, err = r.Get("Defying_Gravity")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Get: got %v, want ErrInvalidSlug", err)
	}
}

func assertPage(t *testing.T, got, want Page) {
	t.Helper()
	if !got.UpdatedAt.Equal(want.UpdatedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", got.UpdatedAt, want.UpdatedAt)
	}
	want.UpdatedAt = got.UpdatedAt
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestPage(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	// Nonexistent page ID.
	_, err = r.Page("missing")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Page: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("Page(missing) err = %q", err.Error())
	}
	// Empty page ID.
	_, err = r.Page("")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Page: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found" {
		t.Errorf("Page(empty) err = %q", err.Error())
	}
	// Create, edit, and rename an active page.
	revCreate, err := r.Create("popular", "# Popular\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := r.Page(revCreate.PageID)
	if err != nil {
		t.Fatalf("Page: %v", err)
	}
	assertPage(t, got, Page{
		PageID:    revCreate.PageID,
		Slug:      revCreate.Slug,
		HeadRev:   revCreate.RevHash,
		TextHash:  revCreate.TextHash,
		Body:      "# Popular\n",
		Deleted:   false,
		UpdatedAt: revCreate.Time,
	})
	editBody := "# Popular\n\nYou're gonna be popular.\n"
	revEdit, err := r.Edit(revCreate.PageID, revCreate.RevHash, editBody, "glinda")
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	revRename, err := r.Rename(revCreate.PageID, revEdit.RevHash, "for_good", "glinda")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	got, err = r.Page(revCreate.PageID)
	if err != nil {
		t.Fatalf("Page after Rename: %v", err)
	}
	assertPage(t, got, Page{
		PageID:    revCreate.PageID,
		Slug:      revRename.Slug,
		HeadRev:   revRename.RevHash,
		TextHash:  revEdit.TextHash,
		Body:      editBody,
		Deleted:   false,
		UpdatedAt: revRename.Time,
	})
	// Delete the page and reuse its slug on a new page.
	revDelete, err := r.Delete(revCreate.PageID, revRename.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	revOther, err := r.Create("for_good", "# For Good (Reprise)\n", "elphaba")
	if err != nil {
		t.Fatalf("Create replacement: %v", err)
	}
	got, err = r.Page(revCreate.PageID)
	if err != nil {
		t.Fatalf("Page while deleted: %v", err)
	}
	assertPage(t, got, Page{
		PageID:    revCreate.PageID,
		Slug:      revDelete.Slug,
		HeadRev:   revDelete.RevHash,
		TextHash:  revEdit.TextHash,
		Body:      editBody,
		Deleted:   true,
		UpdatedAt: revDelete.Time,
	})
	gotOther, err := r.Page(revOther.PageID)
	if err != nil {
		t.Fatalf("Page replacement: %v", err)
	}
	assertPage(t, gotOther, Page{
		PageID:    revOther.PageID,
		Slug:      revOther.Slug,
		HeadRev:   revOther.RevHash,
		TextHash:  revOther.TextHash,
		Body:      "# For Good (Reprise)\n",
		Deleted:   false,
		UpdatedAt: revOther.Time,
	})
	// Restore the deleted page under a new slug.
	revRestore, err := r.Restore(revCreate.PageID, revDelete.RevHash, "for_good_draft", "glinda")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	got, err = r.Page(revCreate.PageID)
	if err != nil {
		t.Fatalf("Page after Restore: %v", err)
	}
	assertPage(t, got, Page{
		PageID:    revCreate.PageID,
		Slug:      revRestore.Slug,
		HeadRev:   revRestore.RevHash,
		TextHash:  revEdit.TextHash,
		Body:      editBody,
		Deleted:   false,
		UpdatedAt: revRestore.Time,
	})
}

// TestEdit checks page updates and edit error cases.
func TestEdit(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	revCreate, err := r.Create("what_is_this_feeling", "# What Is This Feeling?\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	body := "# What Is This Feeling?\n\nUnadulterated loathing.\n"
	revEdit, err := r.Edit(revCreate.PageID, revCreate.RevHash, body, "glinda")
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if revEdit.PageID != revCreate.PageID ||
		revEdit.ParentHash != revCreate.RevHash ||
		revEdit.Op != "edit" ||
		revEdit.Slug != revCreate.Slug ||
		revEdit.TextHash != digestBytes([]byte(body)).String() ||
		revEdit.Author != "glinda" {
		t.Fatalf("Edit: unexpected revision: %+v", revEdit)
	}
	if revEdit.RevHash != revEdit.Hash() {
		t.Fatalf("Edit: RevHash = %q, want %q", revEdit.RevHash, revEdit.Hash())
	}
	p, err := r.Get("what_is_this_feeling")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.HeadRev != revEdit.RevHash ||
		p.TextHash != revEdit.TextHash ||
		p.Body != body ||
		!p.UpdatedAt.Equal(revEdit.Time) {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Stale parent revision (head is now revEdit).
	_, err = r.Edit(revCreate.PageID, revCreate.RevHash, "# stale\n", "glinda")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Edit: got %v, want ErrConflict", err)
	}
	if err.Error() != "revision conflict: "+revCreate.PageID {
		t.Errorf("Edit conflict err = %q", err.Error())
	}
	// Body unchanged from current head.
	_, err = r.Edit(revCreate.PageID, revEdit.RevHash, body, "glinda")
	if !errors.Is(err, ErrNoChange) {
		t.Fatalf("Edit: got %v, want ErrNoChange", err)
	}
	// Nonexistent page ID.
	_, err = r.Edit("missing", revEdit.RevHash, "# missing\n", "glinda")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Edit: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("Edit missing err = %q", err.Error())
	}
	// Whitespace-only author.
	_, err = r.Edit(revCreate.PageID, revEdit.RevHash, "# bad\n", " ")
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
	revMourns, err := r.Create("no_one_mourns_the_wicked", "# No One Mourns the Wicked\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Rename and check direct and redirect lookup.
	revThank, err := r.Rename(revMourns.PageID, revMourns.RevHash, "thank_goodness", "glinda")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if revThank.PageID != revMourns.PageID ||
		revThank.ParentHash != revMourns.RevHash ||
		revThank.Op != "rename" ||
		revThank.Slug != "thank_goodness" ||
		revThank.TextHash != revMourns.TextHash ||
		revThank.Author != "glinda" {
		t.Fatalf("Rename: unexpected revision: %+v", revThank)
	}
	if revThank.RevHash != revThank.Hash() {
		t.Fatalf("Rename: RevHash = %q, want %q", revThank.RevHash, revThank.Hash())
	}
	for _, slug := range []string{"thank_goodness", "no_one_mourns_the_wicked"} {
		p, err := r.Get(slug)
		if err != nil {
			t.Fatalf("Get(%q): %v", slug, err)
		}
		if p.PageID != revMourns.PageID || p.Slug != revThank.Slug || p.HeadRev != revThank.RevHash {
			t.Fatalf("Get(%q): unexpected page: %+v", slug, p)
		}
	}
	// Rename back to original slug.
	revBack, err := r.Rename(revMourns.PageID, revThank.RevHash, "no_one_mourns_the_wicked", "glinda")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	p, err := r.Get("thank_goodness")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.Slug != revMourns.Slug || p.HeadRev != revBack.RevHash {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Stale parent revision (head is now revBack).
	_, err = r.Rename(revMourns.PageID, revThank.RevHash, "other", "glinda")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Rename: got %v, want ErrConflict", err)
	}
	if err.Error() != "revision conflict: "+revMourns.PageID {
		t.Errorf("Rename conflict err = %q", err.Error())
	}
	// Target slug matches current slug.
	_, err = r.Rename(revMourns.PageID, revBack.RevHash, "no_one_mourns_the_wicked", "glinda")
	if !errors.Is(err, ErrNoChange) {
		t.Fatalf("Rename: got %v, want ErrNoChange", err)
	}
	// Target slug already belongs to another active page.
	_, err = r.Create("중력을_벗어나", "# 중력을 벗어나\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = r.Rename(revMourns.PageID, revBack.RevHash, "중력을_벗어나", "glinda")
	if !errors.Is(err, ErrPageExists) {
		t.Fatalf("Rename: got %v, want ErrPageExists", err)
	}
	if err.Error() != "page already exists: 중력을_벗어나" {
		t.Errorf("Rename exists err = %q", err.Error())
	}
	// Nonexistent page ID.
	_, err = r.Rename("missing", revBack.RevHash, "other", "glinda")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Rename: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("Rename missing err = %q", err.Error())
	}
	// Empty target slug.
	_, err = r.Rename(revMourns.PageID, revBack.RevHash, "", "glinda")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Rename: got %v, want ErrInvalidSlug", err)
	}
	// Whitespace-only author.
	_, err = r.Rename(revMourns.PageID, revBack.RevHash, "other", " ")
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
	revCreate, err := r.Create("wizard_and_i", "# The Wizard and I\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Delete page and check revision.
	revDelete, err := r.Delete(revCreate.PageID, revCreate.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if revDelete.PageID != revCreate.PageID ||
		revDelete.ParentHash != revCreate.RevHash ||
		revDelete.Op != "delete" ||
		revDelete.Slug != revCreate.Slug ||
		revDelete.TextHash != "" ||
		revDelete.Author != "elphaba" {
		t.Fatalf("Delete: unexpected revision: %+v", revDelete)
	}
	if revDelete.RevHash != revDelete.Hash() {
		t.Fatalf("Delete: RevHash = %q, want %q", revDelete.RevHash, revDelete.Hash())
	}
	// Check deleted page is inaccessible.
	_, err = r.Get("wizard_and_i")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Get: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Edit(revCreate.PageID, revDelete.RevHash, "# edit\n", "morrible")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Edit: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: "+revCreate.PageID {
		t.Errorf("Edit deleted err = %q", err.Error())
	}
	_, err = r.Rename(revCreate.PageID, revDelete.RevHash, "wonderful", "morrible")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Rename: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: "+revCreate.PageID {
		t.Errorf("Rename deleted err = %q", err.Error())
	}
	_, err = r.Delete(revCreate.PageID, revDelete.RevHash, "morrible")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Delete: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: "+revCreate.PageID {
		t.Errorf("Delete deleted err = %q", err.Error())
	}
	// Reuse deleted slug and check error cases.
	revNotice, err := r.Create("wizard_and_i", "# Official Oz Notice\n", "morrible")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Stale parent revision.
	_, err = r.Delete(revNotice.PageID, "stale", "morrible")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Delete: got %v, want ErrConflict", err)
	}
	if err.Error() != "revision conflict: "+revNotice.PageID {
		t.Errorf("Delete conflict err = %q", err.Error())
	}
	// Nonexistent page ID.
	_, err = r.Delete("missing", revNotice.RevHash, "morrible")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Delete: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("Delete missing err = %q", err.Error())
	}
	// Whitespace-only author.
	_, err = r.Delete(revNotice.PageID, revNotice.RevHash, " ")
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
	revCreate, err := r.Create("as_long_as_youre_mine", body, "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	revDelete, err := r.Delete(revCreate.PageID, revCreate.RevHash, "fiyero")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Restore with stale parent fails with conflict.
	_, err = r.Restore(revCreate.PageID, revCreate.RevHash, "", "fiyero")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Restore: got %v, want ErrConflict", err)
	}
	if err.Error() != "revision conflict: "+revCreate.PageID {
		t.Errorf("Restore conflict err = %q", err.Error())
	}
	// Restore to original slug and check revision and page.
	revRestore, err := r.Restore(revCreate.PageID, revDelete.RevHash, "", "elphaba")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if revRestore.PageID != revCreate.PageID ||
		revRestore.ParentHash != revDelete.RevHash ||
		revRestore.Op != "restore" ||
		revRestore.Slug != revCreate.Slug ||
		revRestore.TextHash != revCreate.TextHash ||
		revRestore.Author != "elphaba" {
		t.Fatalf("Restore: unexpected revision: %+v", revRestore)
	}
	if revRestore.RevHash != revRestore.Hash() {
		t.Fatalf("Restore: RevHash = %q, want %q", revRestore.RevHash, revRestore.Hash())
	}
	p, err := r.Get("as_long_as_youre_mine")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.PageID != revCreate.PageID ||
		p.Slug != revRestore.Slug ||
		p.HeadRev != revRestore.RevHash ||
		p.TextHash != revCreate.TextHash ||
		p.Body != body ||
		!p.UpdatedAt.Equal(revRestore.Time) {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Restore an active page fails.
	_, err = r.Restore(revCreate.PageID, revRestore.RevHash, "", "elphaba")
	if !errors.Is(err, ErrPageNotDeleted) {
		t.Fatalf("Restore: got %v, want ErrPageNotDeleted", err)
	}
	if err.Error() != "page is not deleted: "+revCreate.PageID {
		t.Errorf("Restore active err = %q", err.Error())
	}
	// Restore to a new slug when original slug is taken.
	revDeleteAgain, err := r.Delete(revCreate.PageID, revRestore.RevHash, "fiyero")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	_, err = r.Create("as_long_as_youre_mine", "# As Long as You're Mine (Reprise)\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Default original slug is now taken by another active page.
	_, err = r.Restore(revCreate.PageID, revDeleteAgain.RevHash, "", "elphaba")
	if !errors.Is(err, ErrPageExists) {
		t.Fatalf("Restore: got %v, want ErrPageExists", err)
	}
	if err.Error() != "page already exists: as_long_as_youre_mine" {
		t.Errorf("Restore exists err = %q", err.Error())
	}
	revNoGoodDeed, err := r.Restore(revCreate.PageID, revDeleteAgain.RevHash, "no_good_deed", "elphaba")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if revNoGoodDeed.Slug != "no_good_deed" || revNoGoodDeed.TextHash != revCreate.TextHash {
		t.Fatalf("Restore: unexpected revision: %+v", revNoGoodDeed)
	}
	p, err = r.Get("no_good_deed")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.PageID != revCreate.PageID || p.Slug != revNoGoodDeed.Slug || p.HeadRev != revNoGoodDeed.RevHash || p.Body != body {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Nonexistent page ID.
	_, err = r.Restore("missing", revNoGoodDeed.RevHash, "", "elphaba")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Restore: got %v, want ErrPageNotFound", err)
	}
	if err.Error() != "page not found: missing" {
		t.Errorf("Restore missing err = %q", err.Error())
	}
	// Target slug starts with "@".
	_, err = r.Restore(revCreate.PageID, revNoGoodDeed.RevHash, "@bad", "elphaba")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Restore: got %v, want ErrInvalidSlug", err)
	}
	// Whitespace-only author.
	_, err = r.Restore(revCreate.PageID, revNoGoodDeed.RevHash, "", " ")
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
	// Create, edit, and delete older page.
	createOld, err := r.Create("wizard_and_i", "# The Wizard and I\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	bodyOld := "# The Wizard and I\n\nMy future is unlimited.\n"
	editOld, err := r.Edit(createOld.PageID, createOld.RevHash, bodyOld, "elphaba")
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	delOld, err := r.Delete(createOld.PageID, editOld.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Create and delete newer page at the same slug, plus an active third page.
	bodyNew := "# The Wizard and I\n\nA celebration throughout Oz.\n"
	createNew, err := r.Create("wizard_and_i", bodyNew, "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	delNew, err := r.Delete(createNew.PageID, createNew.RevHash, "elphaba")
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
	if got[0].PageID != createNew.PageID ||
		got[0].Slug != createNew.Slug ||
		got[0].HeadRev != delNew.RevHash ||
		got[0].TextHash != createNew.TextHash ||
		got[0].Body != bodyNew ||
		!got[0].Deleted ||
		!got[0].UpdatedAt.Equal(delNew.Time) {
		t.Fatalf("Deleted[0]: unexpected page: %+v", got[0])
	}
	if got[1].PageID != createOld.PageID ||
		got[1].Slug != createOld.Slug ||
		got[1].HeadRev != delOld.RevHash ||
		got[1].TextHash != editOld.TextHash ||
		got[1].Body != bodyOld ||
		!got[1].Deleted ||
		!got[1].UpdatedAt.Equal(delOld.Time) {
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
	if len(got) != 1 || got[0].PageID != createNew.PageID {
		t.Fatalf("Deleted after Restore: unexpected pages: %+v", got)
	}
	// Empty slug.
	_, err = r.Deleted("")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Deleted: got %v, want ErrInvalidSlug", err)
	}
	// Slug contains slash.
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
		got[0].Slug != revDefying.Slug ||
		got[0].HeadRev != revDefying.RevHash ||
		got[0].TextHash != revDefying.TextHash ||
		got[0].Deleted ||
		!got[0].UpdatedAt.Equal(revDefying.Time) {
		t.Fatalf("List[0]: unexpected page: %+v", got[0])
	}
	if got[1].PageID != revForGood.PageID || got[1].Slug != revForGood.Slug {
		t.Fatalf("List[1]: unexpected page: %+v", got[1])
	}
	if got[2].PageID != revPopular.PageID || got[2].Slug != revPopular.Slug {
		t.Fatalf("List[2]: unexpected page: %+v", got[2])
	}
	// Limit and offset paginate the result.
	got, err = r.List(1, 1)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 || got[0].Slug != revForGood.Slug {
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

// TestListDeleted verifies listing deleted pages with ordering and pagination.
func TestListDeleted(t *testing.T) {
	dir := t.TempDir()
	r, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	// Empty repository returns no pages.
	got, err := r.ListDeleted(10, 0)
	if err != nil {
		t.Fatalf("ListDeleted: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListDeleted: got %d pages, want 0", len(got))
	}
	// Active page is excluded from ListDeleted.
	_, err = r.Create("for_good", "# For Good\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	revWizard, err := r.Create("wizard_and_i", "# The Wizard and I\n", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	delWizard, err := r.Delete(revWizard.PageID, revWizard.RevHash, "elphaba")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	revSomething, err := r.Create("something_bad", "# Something Bad\n", "dillamond")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	delSomething, err := r.Delete(revSomething.PageID, revSomething.RevHash, "morrible")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	revPopular, err := r.Create("popular", "# Popular\n", "glinda")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	delPopular, err := r.Delete(revPopular.PageID, revPopular.RevHash, "glinda")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Negative limit returns all deleted pages ordered newest-deleted first.
	got, err = r.ListDeleted(-1, -1)
	if err != nil {
		t.Fatalf("ListDeleted: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("ListDeleted: got %d pages, want 3", len(got))
	}
	if got[0].PageID != revPopular.PageID ||
		got[0].Slug != revPopular.Slug ||
		got[0].HeadRev != delPopular.RevHash ||
		got[0].TextHash != "" ||
		!got[0].Deleted ||
		!got[0].UpdatedAt.Equal(delPopular.Time) {
		t.Fatalf("ListDeleted[0]: unexpected page: %+v", got[0])
	}
	if got[1].PageID != revSomething.PageID || got[1].HeadRev != delSomething.RevHash {
		t.Fatalf("ListDeleted[1]: unexpected page: %+v", got[1])
	}
	if got[2].PageID != revWizard.PageID || got[2].HeadRev != delWizard.RevHash {
		t.Fatalf("ListDeleted[2]: unexpected page: %+v", got[2])
	}
	// Limit and offset paginate the result.
	got, err = r.ListDeleted(1, 1)
	if err != nil {
		t.Fatalf("ListDeleted: %v", err)
	}
	if len(got) != 1 || got[0].PageID != revSomething.PageID {
		t.Fatalf("ListDeleted(1, 1): unexpected pages: %+v", got)
	}
	// Zero limit returns no pages.
	got, err = r.ListDeleted(0, 0)
	if err != nil {
		t.Fatalf("ListDeleted: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListDeleted(0, 0): got %d pages, want 0", len(got))
	}
}
