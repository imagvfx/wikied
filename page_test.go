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
	body := "# Blender\n"
	rev, err := r.Create("Blender", body, "alice")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if rev.PageID == "" ||
		rev.Op != "create" ||
		rev.Slug != "blender" ||
		rev.TextHash != hashBytes([]byte(body)) {
		t.Fatalf("Create: unexpected revision: %+v", rev)
	}
	if rev.RevHash != rev.Hash() {
		t.Fatalf("Create: RevHash = %q, want %q", rev.RevHash, rev.Hash())
	}
	p, err := r.Get(" BLENDER ")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.PageID != rev.PageID ||
		p.Slug != "blender" ||
		p.HeadRev != rev.RevHash ||
		p.TextHash != rev.TextHash ||
		p.Body != body ||
		!p.UpdatedAt.Equal(rev.Time) {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	_, err = r.Create("blender", "dup", "alice")
	if !errors.Is(err, ErrPageExists) {
		t.Fatalf("Create: got %v, want ErrPageExists", err)
	}
	_, err = r.Create("", body, "alice")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Create: got %v, want ErrInvalidSlug", err)
	}
	_, err = r.Create("블렌더", body, " ")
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
}

// TestEdit checks page updates and edit error cases.
func TestEdit(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	rev1, err := r.Create("Blender", "# Blender\n", "alice")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	body := "# Blender 4.0\n"
	rev2, err := r.Edit(rev1.PageID, rev1.RevHash, body, "bob")
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if rev2.PageID != rev1.PageID ||
		rev2.ParentHash != rev1.RevHash ||
		rev2.Op != "edit" ||
		rev2.Slug != "blender" ||
		rev2.TextHash != hashBytes([]byte(body)) ||
		rev2.Author != "bob" {
		t.Fatalf("Edit: unexpected revision: %+v", rev2)
	}
	if rev2.RevHash != rev2.Hash() {
		t.Fatalf("Edit: RevHash = %q, want %q", rev2.RevHash, rev2.Hash())
	}
	p, err := r.Get("blender")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.HeadRev != rev2.RevHash ||
		p.TextHash != rev2.TextHash ||
		p.Body != body ||
		!p.UpdatedAt.Equal(rev2.Time) {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	_, err = r.Edit(rev1.PageID, rev1.RevHash, "# stale\n", "bob")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Edit: got %v, want ErrConflict", err)
	}
	_, err = r.Edit(rev1.PageID, rev2.RevHash, body, "bob")
	if !errors.Is(err, ErrNoChange) {
		t.Fatalf("Edit: got %v, want ErrNoChange", err)
	}
	_, err = r.Edit("missing", rev2.RevHash, "# missing\n", "bob")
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
	rev1, err := r.Create("Blender", "# Blender\n", "alice")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Rename and check direct and redirect lookup.
	rev2, err := r.Rename(rev1.PageID, rev1.RevHash, "Mixer", "bob")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if rev2.PageID != rev1.PageID ||
		rev2.ParentHash != rev1.RevHash ||
		rev2.Op != "rename" ||
		rev2.Slug != "mixer" ||
		rev2.TextHash != rev1.TextHash ||
		rev2.Author != "bob" {
		t.Fatalf("Rename: unexpected revision: %+v", rev2)
	}
	if rev2.RevHash != rev2.Hash() {
		t.Fatalf("Rename: RevHash = %q, want %q", rev2.RevHash, rev2.Hash())
	}
	for _, slug := range []string{"mixer", "blender"} {
		p, err := r.Get(slug)
		if err != nil {
			t.Fatalf("Get(%q): %v", slug, err)
		}
		if p.PageID != rev1.PageID || p.Slug != "mixer" || p.HeadRev != rev2.RevHash {
			t.Fatalf("Get(%q): unexpected page: %+v", slug, p)
		}
	}
	// Rename back to original slug.
	rev3, err := r.Rename(rev1.PageID, rev2.RevHash, "blender", "bob")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	p, err := r.Get("mixer")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.Slug != "blender" || p.HeadRev != rev3.RevHash {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Check error cases.
	_, err = r.Rename(rev1.PageID, rev2.RevHash, "other", "bob")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Rename: got %v, want ErrConflict", err)
	}
	_, err = r.Rename(rev1.PageID, rev3.RevHash, "blender", "bob")
	if !errors.Is(err, ErrNoChange) {
		t.Fatalf("Rename: got %v, want ErrNoChange", err)
	}
	_, err = r.Create("블렌더", "# 블렌더\n", "alice")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = r.Rename(rev1.PageID, rev3.RevHash, "블렌더", "bob")
	if !errors.Is(err, ErrPageExists) {
		t.Fatalf("Rename: got %v, want ErrPageExists", err)
	}
	_, err = r.Rename("missing", rev3.RevHash, "other", "bob")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Rename: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Rename(rev1.PageID, rev3.RevHash, "", "bob")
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
	rev1, err := r.Create("Blender", "# Blender\n", "alice")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Delete page and check revision.
	rev2, err := r.Delete(rev1.PageID, rev1.RevHash, "bob")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if rev2.PageID != rev1.PageID ||
		rev2.ParentHash != rev1.RevHash ||
		rev2.Op != "delete" ||
		rev2.Slug != "blender" ||
		rev2.TextHash != "" ||
		rev2.Author != "bob" {
		t.Fatalf("Delete: unexpected revision: %+v", rev2)
	}
	if rev2.RevHash != rev2.Hash() {
		t.Fatalf("Delete: RevHash = %q, want %q", rev2.RevHash, rev2.Hash())
	}
	// Check deleted page is inaccessible.
	_, err = r.Get("blender")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Get: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Edit(rev1.PageID, rev2.RevHash, "# edit\n", "bob")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Edit: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Rename(rev1.PageID, rev2.RevHash, "mixer", "bob")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Rename: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Delete(rev1.PageID, rev2.RevHash, "bob")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Delete: got %v, want ErrPageNotFound", err)
	}
	// Reuse deleted slug and check error cases.
	rev3, err := r.Create("Blender", "# New Blender\n", "alice")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = r.Delete(rev3.PageID, "stale", "bob")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Delete: got %v, want ErrConflict", err)
	}
	_, err = r.Delete("missing", rev3.RevHash, "bob")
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
	body := "# Blender\n"
	rev1, err := r.Create("Blender", body, "alice")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	rev2, err := r.Delete(rev1.PageID, rev1.RevHash, "bob")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Restore with stale parent fails with conflict.
	_, err = r.Restore(rev1.PageID, rev1.RevHash, "", "bob")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Restore: got %v, want ErrConflict", err)
	}
	// Restore to original slug and check revision and page.
	rev3, err := r.Restore(rev1.PageID, rev2.RevHash, "", "alice")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if rev3.PageID != rev1.PageID ||
		rev3.ParentHash != rev2.RevHash ||
		rev3.Op != "restore" ||
		rev3.Slug != "blender" ||
		rev3.TextHash != rev1.TextHash ||
		rev3.Author != "alice" {
		t.Fatalf("Restore: unexpected revision: %+v", rev3)
	}
	if rev3.RevHash != rev3.Hash() {
		t.Fatalf("Restore: RevHash = %q, want %q", rev3.RevHash, rev3.Hash())
	}
	p, err := r.Get("blender")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.PageID != rev1.PageID ||
		p.Slug != "blender" ||
		p.HeadRev != rev3.RevHash ||
		p.TextHash != rev1.TextHash ||
		p.Body != body ||
		!p.UpdatedAt.Equal(rev3.Time) {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Restore an active page fails.
	_, err = r.Restore(rev1.PageID, rev3.RevHash, "", "alice")
	if !errors.Is(err, ErrPageNotDeleted) {
		t.Fatalf("Restore: got %v, want ErrPageNotDeleted", err)
	}
	// Restore to a new slug when original slug is taken.
	rev4, err := r.Delete(rev1.PageID, rev3.RevHash, "bob")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	_, err = r.Create("Blender", "# New Blender\n", "alice")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = r.Restore(rev1.PageID, rev4.RevHash, "", "alice")
	if !errors.Is(err, ErrPageExists) {
		t.Fatalf("Restore: got %v, want ErrPageExists", err)
	}
	rev5, err := r.Restore(rev1.PageID, rev4.RevHash, "Mixer", "alice")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if rev5.Slug != "mixer" || rev5.TextHash != rev1.TextHash {
		t.Fatalf("Restore: unexpected revision: %+v", rev5)
	}
	p, err = r.Get("mixer")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if p.PageID != rev1.PageID || p.Slug != "mixer" || p.HeadRev != rev5.RevHash || p.Body != body {
		t.Fatalf("Get: unexpected page: %+v", p)
	}
	// Check remaining error cases.
	_, err = r.Restore("missing", rev5.RevHash, "", "alice")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("Restore: got %v, want ErrPageNotFound", err)
	}
	_, err = r.Restore(rev1.PageID, rev5.RevHash, "@bad", "alice")
	if !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("Restore: got %v, want ErrInvalidSlug", err)
	}
	_, err = r.Restore(rev1.PageID, rev5.RevHash, "", " ")
	if !errors.Is(err, ErrInvalidAuthor) {
		t.Fatalf("Restore: got %v, want ErrInvalidAuthor", err)
	}
}
