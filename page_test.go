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
