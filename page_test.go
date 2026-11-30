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
