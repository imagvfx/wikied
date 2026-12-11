package wikied

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func assertCorruptContains(t *testing.T, err error, wants ...string) {
	t.Helper()
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("Verify: got %v, want ErrCorrupt", err)
	}
	msg := err.Error()
	for _, want := range wants {
		if !strings.Contains(msg, want) {
			t.Errorf("Verify error missing %q:\n%s", want, msg)
		}
	}
}

func TestVerifyValid(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	// Empty repository.
	err = r.Verify()
	if err != nil {
		t.Fatalf("Verify empty: %v", err)
	}
	// Full page lifecycle: create, edit, rename chain, slug reuse, delete, restore.
	revElph, err := r.Create("elphaba", "Defying gravity v1", "elphaba")
	if err != nil {
		t.Fatalf("Create elphaba: %v", err)
	}
	revElph, err = r.Edit(revElph.PageID, revElph.RevHash, "Defying gravity v2", "elphaba")
	if err != nil {
		t.Fatalf("Edit elphaba: %v", err)
	}
	revElph, err = r.Rename(revElph.PageID, revElph.RevHash, "wicked_witch", "elphaba")
	if err != nil {
		t.Fatalf("Rename wicked_witch: %v", err)
	}
	_, err = r.Rename(revElph.PageID, revElph.RevHash, "west_witch", "elphaba")
	if err != nil {
		t.Fatalf("Rename west_witch: %v", err)
	}
	_, err = r.Create("elphaba", "No good deed", "glinda")
	if err != nil {
		t.Fatalf("Create new elphaba: %v", err)
	}
	// Multiple deleted pages at the same slug.
	revGlinda1, err := r.Create("glinda", "Popular v1", "glinda")
	if err != nil {
		t.Fatalf("Create glinda 1: %v", err)
	}
	_, err = r.Delete(revGlinda1.PageID, revGlinda1.RevHash, "glinda")
	if err != nil {
		t.Fatalf("Delete glinda 1: %v", err)
	}
	revGlinda2, err := r.Create("glinda", "Popular v2", "glinda")
	if err != nil {
		t.Fatalf("Create glinda 2: %v", err)
	}
	_, err = r.Delete(revGlinda2.PageID, revGlinda2.RevHash, "glinda")
	if err != nil {
		t.Fatalf("Delete glinda 2: %v", err)
	}
	_, err = r.Create("glinda", "For good", "glinda")
	if err != nil {
		t.Fatalf("Create glinda 3: %v", err)
	}
	// Delete and restore with default slug and with a new slug.
	revFiyero, err := r.Create("fiyero", "Dancing through life", "fiyero")
	if err != nil {
		t.Fatalf("Create fiyero: %v", err)
	}
	revFiyero, err = r.Rename(revFiyero.PageID, revFiyero.RevHash, "scarecrow", "fiyero")
	if err != nil {
		t.Fatalf("Rename scarecrow: %v", err)
	}
	revFiyero, err = r.Delete(revFiyero.PageID, revFiyero.RevHash, "fiyero")
	if err != nil {
		t.Fatalf("Delete scarecrow: %v", err)
	}
	_, err = r.Restore(revFiyero.PageID, revFiyero.RevHash, "", "fiyero")
	if err != nil {
		t.Fatalf("Restore scarecrow: %v", err)
	}
	revNessa, err := r.Create("nessarose", "Wicked witch of the east", "nessarose")
	if err != nil {
		t.Fatalf("Create nessarose: %v", err)
	}
	revNessa, err = r.Delete(revNessa.PageID, revNessa.RevHash, "nessarose")
	if err != nil {
		t.Fatalf("Delete nessarose: %v", err)
	}
	_, err = r.Restore(revNessa.PageID, revNessa.RevHash, "wicked_witch", "nessarose")
	if err != nil {
		t.Fatalf("Restore nessarose: %v", err)
	}
	// Blobs including a 0-byte blob.
	_, err = r.PutBlob(strings.NewReader("Unlimited, my future is unlimited.\n"), "grimmerie.txt", "", "elphaba")
	if err != nil {
		t.Fatalf("PutBlob text: %v", err)
	}
	_, err = r.PutBlob(bytes.NewReader(nil), "empty_spell.txt", "", "nessarose")
	if err != nil {
		t.Fatalf("PutBlob empty: %v", err)
	}
	// Temp files in .wikied/tmp should be ignored by Verify.
	err = os.WriteFile(filepath.Join(r.root, "tmp", "orphan-tmp"), []byte("temp"), 0644)
	if err != nil {
		t.Fatalf("WriteFile tmp: %v", err)
	}
	err = r.Verify()
	if err != nil {
		t.Fatalf("Verify valid: %v", err)
	}
}

func TestVerifyTexts(t *testing.T) {
	t.Run("hash mismatch", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("elphaba", "Defying gravity", "elphaba")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		_, err = r.db.Exec(`UPDATE texts SET body = ? WHERE hash = ?`, "Tampered gravity", rev.TextHash)
		if err != nil {
			t.Fatalf("update text body: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "hash mismatch")
	})
	t.Run("size mismatch", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("glinda", "Popular", "glinda")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		_, err = r.db.Exec(`UPDATE texts SET size = 999 WHERE hash = ?`, rev.TextHash)
		if err != nil {
			t.Fatalf("update text size: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "size mismatch")
	})
}

func TestVerifyRevisions(t *testing.T) {
	t.Run("tampered rev_hash", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("elphaba", "Defying gravity", "elphaba")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		_, err = r.db.Exec(`UPDATE revisions SET author = 'wizard' WHERE rev_hash = ?`, rev.RevHash)
		if err != nil {
			t.Fatalf("update author: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "hash mismatch")
	})
	t.Run("missing referenced text", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("oz", "Emerald City", "wizard")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		_, err = r.db.Exec(`DELETE FROM texts WHERE hash = ?`, rev.TextHash)
		if err != nil {
			t.Fatalf("delete text: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "missing text")
	})
	t.Run("invalid slug author and non-canonical timestamp", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		body := "Shiz University"
		textHash := digestBytes([]byte(body)).String()
		_, err = r.db.Exec(`INSERT INTO texts (hash, body, size) VALUES (?, ?, ?)`, textHash, body, len(body))
		if err != nil {
			t.Fatalf("insert text: %v", err)
		}
		rev := Revision{
			PageID:   "page-1",
			Op:       "create",
			Slug:     "Bad Slug",
			TextHash: textHash,
			Author:   " wizard",
			Time:     time.Date(2026, 12, 9, 10, 0, 0, 0, time.FixedZone("KST", 9*3600)),
		}
		rev.RevHash = rev.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			rev.RevHash, rev.PageID, rev.ParentHash, rev.Op, rev.Slug, rev.TextHash, rev.Author, "2026-12-09T10:00:00+09:00",
		)
		if err != nil {
			t.Fatalf("insert revision: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "invalid slug", "invalid author", "non-canonical timestamp")
	})
	t.Run("empty page_id and invalid timestamp", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		body := "Ozdust Ballroom"
		textHash := digestBytes([]byte(body)).String()
		_, err = r.db.Exec(`INSERT INTO texts (hash, body, size) VALUES (?, ?, ?)`, textHash, body, len(body))
		if err != nil {
			t.Fatalf("insert text: %v", err)
		}
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			"sha256:"+strings.Repeat("1", 64), "", "", "create", "ozdust", textHash, "elphaba", "not-a-timestamp",
		)
		if err != nil {
			t.Fatalf("insert revision: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "empty page_id", "invalid timestamp")
	})
	t.Run("duplicate active slug on create", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("shiz", "Shiz v1", "elphaba")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		dup := Revision{
			PageID:   "other-page-id",
			Op:       "create",
			Slug:     "shiz",
			TextHash: rev.TextHash,
			Author:   "glinda",
			Time:     rev.Time.Add(time.Second),
		}
		dup.RevHash = dup.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			dup.RevHash, dup.PageID, dup.ParentHash, dup.Op, dup.Slug, dup.TextHash, dup.Author, dup.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert dup create: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "create slug \"shiz\" already active")
	})
	t.Run("edit changed slug and unchanged text_hash", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("emerald_city", "One short day", "glinda")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		badEdit := Revision{
			PageID:     rev.PageID,
			ParentHash: rev.RevHash,
			Op:         "edit",
			Slug:       "other_city",
			TextHash:   rev.TextHash,
			Author:     "glinda",
			Time:       rev.Time.Add(time.Second),
		}
		badEdit.RevHash = badEdit.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			badEdit.RevHash, badEdit.PageID, badEdit.ParentHash, badEdit.Op, badEdit.Slug, badEdit.TextHash, badEdit.Author, badEdit.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert bad edit: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "edit changed slug", "edit did not change text_hash")
	})
	t.Run("rename invariant violations", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev1, err := r.Create("glinda", "Popular", "glinda")
		if err != nil {
			t.Fatalf("Create glinda: %v", err)
		}
		rev2, err := r.Create("galinda", "Shiz", "glinda")
		if err != nil {
			t.Fatalf("Create galinda: %v", err)
		}
		// Rename to active slug with changed text_hash.
		badRename := Revision{
			PageID:     rev2.PageID,
			ParentHash: rev2.RevHash,
			Op:         "rename",
			Slug:       "glinda",
			TextHash:   rev1.TextHash,
			Author:     "glinda",
			Time:       rev2.Time.Add(time.Second),
		}
		badRename.RevHash = badRename.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			badRename.RevHash, badRename.PageID, badRename.ParentHash, badRename.Op, badRename.Slug, badRename.TextHash, badRename.Author, badRename.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert bad rename: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "rename changed text_hash", "rename slug \"glinda\" already active")
	})
	t.Run("rename kept same slug and delete on deleted page", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("fiyero", "Dancing", "fiyero")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		// Rename without changing slug.
		sameRename := Revision{
			PageID:     rev.PageID,
			ParentHash: rev.RevHash,
			Op:         "rename",
			Slug:       "fiyero",
			TextHash:   rev.TextHash,
			Author:     "fiyero",
			Time:       rev.Time.Add(time.Second),
		}
		sameRename.RevHash = sameRename.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			sameRename.RevHash, sameRename.PageID, sameRename.ParentHash, sameRename.Op, sameRename.Slug, sameRename.TextHash, sameRename.Author, sameRename.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert same rename: %v", err)
		}
		// Delete with mismatched slug.
		del1 := Revision{
			PageID:     rev.PageID,
			ParentHash: sameRename.RevHash,
			Op:         "delete",
			Slug:       "wrong_slug",
			Author:     "fiyero",
			Time:       rev.Time.Add(2 * time.Second),
		}
		del1.RevHash = del1.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			del1.RevHash, del1.PageID, del1.ParentHash, del1.Op, del1.Slug, del1.TextHash, del1.Author, del1.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert del1: %v", err)
		}
		// Second delete on already deleted page.
		del2 := Revision{
			PageID:     rev.PageID,
			ParentHash: del1.RevHash,
			Op:         "delete",
			Slug:       "fiyero",
			Author:     "fiyero",
			Time:       rev.Time.Add(3 * time.Second),
		}
		del2.RevHash = del2.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			del2.RevHash, del2.PageID, del2.ParentHash, del2.Op, del2.Slug, del2.TextHash, del2.Author, del2.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert del2: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "rename kept same slug", "delete changed slug", "delete on already deleted page")
	})
	t.Run("restore on active page does not report self slug conflict", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("elphaba", "Defying gravity", "elphaba")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		badRestore := Revision{
			PageID:     rev.PageID,
			ParentHash: rev.RevHash,
			Op:         "restore",
			Slug:       "elphaba",
			TextHash:   rev.TextHash,
			Author:     "elphaba",
			Time:       rev.Time.Add(time.Second),
		}
		badRestore.RevHash = badRestore.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			badRestore.RevHash, badRestore.PageID, badRestore.ParentHash, badRestore.Op, badRestore.Slug, badRestore.TextHash, badRestore.Author, badRestore.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert bad restore: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "restore on active page")
		if strings.Contains(err.Error(), "already active") {
			t.Fatalf("unexpected self-slug conflict error:\n%s", err)
		}
	})
	t.Run("edit on deleted page", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("fiyero", "Dancing v1", "fiyero")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		delRev, err := r.Delete(rev.PageID, rev.RevHash, "fiyero")
		if err != nil {
			t.Fatalf("Delete: %v", err)
		}
		body := "Dancing v2"
		textHash := digestBytes([]byte(body)).String()
		_, err = r.db.Exec(`INSERT INTO texts (hash, body, size) VALUES (?, ?, ?)`, textHash, body, len(body))
		if err != nil {
			t.Fatalf("insert text: %v", err)
		}
		badEdit := Revision{
			PageID:     rev.PageID,
			ParentHash: delRev.RevHash,
			Op:         "edit",
			Slug:       "fiyero",
			TextHash:   textHash,
			Author:     "fiyero",
			Time:       delRev.Time.Add(time.Second),
		}
		badEdit.RevHash = badEdit.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			badEdit.RevHash, badEdit.PageID, badEdit.ParentHash, badEdit.Op, badEdit.Slug, badEdit.TextHash, badEdit.Author, badEdit.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert bad edit: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "edit on deleted page")
	})
	t.Run("restore with wrong text hash", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("boq", "Munchkinland v1", "boq")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		delRev, err := r.Delete(rev.PageID, rev.RevHash, "boq")
		if err != nil {
			t.Fatalf("Delete: %v", err)
		}
		otherBody := "Other text"
		otherHash := digestBytes([]byte(otherBody)).String()
		_, err = r.db.Exec(`INSERT INTO texts (hash, body, size) VALUES (?, ?, ?)`, otherHash, otherBody, len(otherBody))
		if err != nil {
			t.Fatalf("insert text: %v", err)
		}
		badRestore := Revision{
			PageID:     rev.PageID,
			ParentHash: delRev.RevHash,
			Op:         "restore",
			Slug:       "boq",
			TextHash:   otherHash,
			Author:     "boq",
			Time:       delRev.Time.Add(time.Second),
		}
		badRestore.RevHash = badRestore.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			badRestore.RevHash, badRestore.PageID, badRestore.ParentHash, badRestore.Op, badRestore.Slug, badRestore.TextHash, badRestore.Author, badRestore.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert bad restore: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "restore text_hash")
	})
	t.Run("delete with non-empty text hash", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("morrible", "Weather control", "morrible")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		badDel := Revision{
			PageID:     rev.PageID,
			ParentHash: rev.RevHash,
			Op:         "delete",
			Slug:       "morrible",
			TextHash:   rev.TextHash,
			Author:     "morrible",
			Time:       rev.Time.Add(time.Second),
		}
		badDel.RevHash = badDel.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			badDel.RevHash, badDel.PageID, badDel.ParentHash, badDel.Op, badDel.Slug, badDel.TextHash, badDel.Author, badDel.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert bad delete: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "non-empty text_hash")
	})
	t.Run("broken parent hash", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("dillamond", "Something bad", "dillamond")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		body := "Something bad v2"
		textHash := digestBytes([]byte(body)).String()
		_, err = r.db.Exec(`INSERT INTO texts (hash, body, size) VALUES (?, ?, ?)`, textHash, body, len(body))
		if err != nil {
			t.Fatalf("insert text: %v", err)
		}
		badEdit := Revision{
			PageID:     rev.PageID,
			ParentHash: "sha256:" + strings.Repeat("0", 64),
			Op:         "edit",
			Slug:       "dillamond",
			TextHash:   textHash,
			Author:     "dillamond",
			Time:       rev.Time.Add(time.Second),
		}
		badEdit.RevHash = badEdit.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			badEdit.RevHash, badEdit.PageID, badEdit.ParentHash, badEdit.Op, badEdit.Slug, badEdit.TextHash, badEdit.Author, badEdit.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert bad parent edit: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "parent mismatch")
		if strings.Count(err.Error(), badEdit.RevHash) != 1 {
			t.Fatalf("expected revision hash once, got:\n%s", err)
		}
	})
	t.Run("unknown op", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		rev, err := r.Create("chistery", "Flying monkeys", "wizard")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		badOp := Revision{
			PageID:     rev.PageID,
			ParentHash: rev.RevHash,
			Op:         "bogus",
			Slug:       "chistery",
			Author:     "wizard",
			Time:       rev.Time.Add(time.Second),
		}
		badOp.RevHash = badOp.Hash()
		_, err = r.db.Exec(
			`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			badOp.RevHash, badOp.PageID, badOp.ParentHash, badOp.Op, badOp.Slug, badOp.TextHash, badOp.Author, badOp.Time.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert bad op: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "unknown revision op")
		if strings.Contains(err.Error(), "empty text_hash") {
			t.Fatalf("unexpected empty text_hash for unknown op:\n%s", err)
		}
	})
}

func TestVerifyDerived(t *testing.T) {
	setupRepo := func(t *testing.T) (*Repo, Revision) {
		t.Helper()
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		rev, err := r.Create("elphaba", "Defying gravity", "elphaba")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		rev, err = r.Rename(rev.PageID, rev.RevHash, "wicked_witch", "elphaba")
		if err != nil {
			t.Fatalf("Rename: %v", err)
		}
		return r, rev
	}
	t.Run("missing page row repaired by Rebuild", func(t *testing.T) {
		r, rev := setupRepo(t)
		defer r.Close()
		_, err := r.db.Exec(`DELETE FROM pages WHERE page_id = ?`, rev.PageID)
		if err != nil {
			t.Fatalf("delete page: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "missing from pages table")
		err = r.Rebuild()
		if err != nil {
			t.Fatalf("Rebuild: %v", err)
		}
		err = r.Verify()
		if err != nil {
			t.Fatalf("Verify after Rebuild: %v", err)
		}
	})
	t.Run("extra and modified page rows", func(t *testing.T) {
		r, rev := setupRepo(t)
		defer r.Close()
		_, err := r.db.Exec(`UPDATE pages SET slug = 'wrong_slug' WHERE page_id = ?`, rev.PageID)
		if err != nil {
			t.Fatalf("update page: %v", err)
		}
		_, err = r.db.Exec(
			`INSERT INTO pages (page_id, slug, head_rev, text_hash, deleted, updated_at) VALUES ('extra-id', 'extra', 'sha256:extra', 'sha256:extra', 0, '2026-12-09T00:00:00Z')`,
		)
		if err != nil {
			t.Fatalf("insert extra page: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "mismatch", "unexpected row in pages table")
	})
	t.Run("invalid deleted and updated_at in pages", func(t *testing.T) {
		r, rev := setupRepo(t)
		defer r.Close()
		_, err := r.db.Exec(`UPDATE pages SET deleted = 2, updated_at = 'not-a-time' WHERE page_id = ?`, rev.PageID)
		if err != nil {
			t.Fatalf("update page: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "invalid deleted value", "invalid updated_at")
		// Fix deleted and keep only invalid updated_at: should not emit redundant mismatch.
		_, err = r.db.Exec(`UPDATE pages SET deleted = 0 WHERE page_id = ?`, rev.PageID)
		if err != nil {
			t.Fatalf("reset deleted: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "invalid updated_at")
		if strings.Contains(err.Error(), "mismatch") {
			t.Fatalf("unexpected redundant mismatch error:\n%s", err)
		}
		// Non-canonical UTC offset for the same instant.
		kst := rev.Time.In(time.FixedZone("KST", 9*3600)).Format(time.RFC3339)
		_, err = r.db.Exec(`UPDATE pages SET updated_at = ? WHERE page_id = ?`, kst, rev.PageID)
		if err != nil {
			t.Fatalf("update non-canonical updated_at: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "non-canonical updated_at")
	})
	t.Run("missing extra and mismatched redirects", func(t *testing.T) {
		r, _ := setupRepo(t)
		defer r.Close()
		_, err := r.db.Exec(`UPDATE redirects SET page_id = 'wrong-page-id' WHERE old_slug = 'elphaba'`)
		if err != nil {
			t.Fatalf("update redirect: %v", err)
		}
		_, err = r.db.Exec(`INSERT INTO redirects (old_slug, page_id) VALUES ('extra_old', 'extra-id')`)
		if err != nil {
			t.Fatalf("insert extra redirect: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "page_id mismatch", "unexpected row in redirects table")
		_, err = r.db.Exec(`DELETE FROM redirects WHERE old_slug = 'elphaba'`)
		if err != nil {
			t.Fatalf("delete redirect: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "missing from redirects table")
	})
}

func TestVerifyBlobs(t *testing.T) {
	t.Run("missing blob file", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		b, err := r.PutBlob(strings.NewReader("emerald"), "emerald.txt", "text/plain", "wizard")
		if err != nil {
			t.Fatalf("PutBlob: %v", err)
		}
		d, err := parseDigest(b.Hash)
		if err != nil {
			t.Fatalf("parseDigest: %v", err)
		}
		err = os.Remove(r.blobPath(d))
		if err != nil {
			t.Fatalf("Remove blob: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "file missing")
	})
	t.Run("tampered blob content", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		b, err := r.PutBlob(strings.NewReader("emerald"), "emerald.txt", "text/plain", "wizard")
		if err != nil {
			t.Fatalf("PutBlob: %v", err)
		}
		d, err := parseDigest(b.Hash)
		if err != nil {
			t.Fatalf("parseDigest: %v", err)
		}
		err = os.WriteFile(r.blobPath(d), []byte("ruby slippers"), 0644)
		if err != nil {
			t.Fatalf("WriteFile tampered blob: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "size mismatch", "hash mismatch")
	})
	t.Run("invalid metadata and non-canonical created_at in db", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		b, err := r.PutBlob(strings.NewReader("emerald"), "emerald.txt", "text/plain", "wizard")
		if err != nil {
			t.Fatalf("PutBlob: %v", err)
		}
		_, err = r.db.Exec(
			`UPDATE blobs SET filename = 'a/b.txt', author = ' wizard', mime_type = '   ', created_at = '2026-12-09T10:00:00+09:00' WHERE hash = ?`,
			b.Hash,
		)
		if err != nil {
			t.Fatalf("update blob metadata: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "invalid filename", "invalid author", "empty mime_type", "non-canonical created_at")
	})
	t.Run("symlink blob file", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		b, err := r.PutBlob(strings.NewReader("emerald"), "emerald.txt", "text/plain", "wizard")
		if err != nil {
			t.Fatalf("PutBlob: %v", err)
		}
		d, err := parseDigest(b.Hash)
		if err != nil {
			t.Fatalf("parseDigest: %v", err)
		}
		target := filepath.Join(t.TempDir(), "target.txt")
		err = os.WriteFile(target, []byte("emerald"), 0644)
		if err != nil {
			t.Fatalf("WriteFile target: %v", err)
		}
		err = os.Remove(r.blobPath(d))
		if err != nil {
			t.Fatalf("Remove blob: %v", err)
		}
		err = os.Symlink(target, r.blobPath(d))
		if err != nil {
			t.Fatalf("Symlink: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "not a regular file")
	})
	t.Run("missing and non-directory blobs path", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		blobsDir := filepath.Join(r.root, "blobs")
		// Missing blobs directory.
		err = os.RemoveAll(blobsDir)
		if err != nil {
			t.Fatalf("RemoveAll blobs: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "blobs directory missing")
		// Regular file in place of blobs directory.
		err = os.WriteFile(blobsDir, []byte("not a dir"), 0644)
		if err != nil {
			t.Fatalf("WriteFile blobs: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "blobs path is not a directory")
		// Symlink in place of blobs directory.
		err = os.Remove(blobsDir)
		if err != nil {
			t.Fatalf("Remove blobs file: %v", err)
		}
		err = os.Symlink(t.TempDir(), blobsDir)
		if err != nil {
			t.Fatalf("Symlink blobs: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "blobs path is not a directory")
	})
	t.Run("prefix dir replaced with regular file", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		b, err := r.PutBlob(strings.NewReader("emerald"), "emerald.txt", "text/plain", "wizard")
		if err != nil {
			t.Fatalf("PutBlob: %v", err)
		}
		d, err := parseDigest(b.Hash)
		if err != nil {
			t.Fatalf("parseDigest: %v", err)
		}
		prefixDir := filepath.Dir(r.blobPath(d))
		err = os.RemoveAll(prefixDir)
		if err != nil {
			t.Fatalf("RemoveAll prefixDir: %v", err)
		}
		err = os.WriteFile(prefixDir, []byte("not a dir"), 0644)
		if err != nil {
			t.Fatalf("WriteFile prefixDir: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "file missing", "untracked blob file")
	})
	t.Run("invalid hash in db", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		_, err = r.db.Exec(
			`INSERT INTO blobs (hash, mime_type, size, filename, author, created_at) VALUES ('md5:bad', 'text/plain', 3, 'oz.txt', 'wizard', '2026-12-09T00:00:00Z')`,
		)
		if err != nil {
			t.Fatalf("insert invalid blob: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "invalid hash")
	})
	t.Run("untracked blob file", func(t *testing.T) {
		r, err := Init(t.TempDir())
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		defer r.Close()
		untracked := filepath.Join(r.root, "blobs", "sha256", "aa", strings.Repeat("a", 64))
		err = os.MkdirAll(filepath.Dir(untracked), 0755)
		if err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		err = os.WriteFile(untracked, []byte("stray"), 0644)
		if err != nil {
			t.Fatalf("WriteFile untracked: %v", err)
		}
		err = r.Verify()
		assertCorruptContains(t, err, "untracked blob file")
	})
}

func TestVerifyMultipleIssues(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	rev, err := r.Create("elphaba", "Defying gravity", "elphaba")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = r.db.Exec(`UPDATE texts SET size = 1 WHERE hash = ?`, rev.TextHash)
	if err != nil {
		t.Fatalf("update text size: %v", err)
	}
	_, err = r.db.Exec(`INSERT INTO redirects (old_slug, page_id) VALUES ('bad_redirect', 'missing-page')`)
	if err != nil {
		t.Fatalf("insert bad redirect: %v", err)
	}
	untracked := filepath.Join(r.root, "blobs", "sha256", "bb", strings.Repeat("b", 64))
	err = os.MkdirAll(filepath.Dir(untracked), 0755)
	if err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	err = os.WriteFile(untracked, []byte("orphan"), 0644)
	if err != nil {
		t.Fatalf("WriteFile untracked: %v", err)
	}
	err = r.Verify()
	assertCorruptContains(t, err, "size mismatch", "unexpected row in redirects table", "untracked blob file")
}
