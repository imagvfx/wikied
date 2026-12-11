package wikied

import (
	"reflect"
	"testing"
	"time"
)

func snapshotPages(t *testing.T, r *Repo) map[string]PageInfo {
	t.Helper()
	rows, err := r.db.Query(
		`SELECT page_id, slug, head_rev, text_hash, deleted, updated_at FROM pages`,
	)
	if err != nil {
		t.Fatalf("query pages: %v", err)
	}
	defer rows.Close()
	pages := make(map[string]PageInfo)
	for rows.Next() {
		var p PageInfo
		var deleted int
		var ts string
		err = rows.Scan(&p.PageID, &p.Slug, &p.HeadRev, &p.TextHash, &deleted, &ts)
		if err != nil {
			t.Fatalf("scan pages: %v", err)
		}
		p.Deleted = deleted != 0
		p.UpdatedAt, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			t.Fatalf("parse updated_at: %v", err)
		}
		pages[p.PageID] = p
	}
	err = rows.Err()
	if err != nil {
		t.Fatalf("rows pages: %v", err)
	}
	return pages
}

func snapshotRedirects(t *testing.T, r *Repo) map[string]string {
	t.Helper()
	rows, err := r.db.Query(`SELECT old_slug, page_id FROM redirects`)
	if err != nil {
		t.Fatalf("query redirects: %v", err)
	}
	defer rows.Close()
	redirects := make(map[string]string)
	for rows.Next() {
		var oldSlug, pageID string
		err = rows.Scan(&oldSlug, &pageID)
		if err != nil {
			t.Fatalf("scan redirects: %v", err)
		}
		redirects[oldSlug] = pageID
	}
	err = rows.Err()
	if err != nil {
		t.Fatalf("rows redirects: %v", err)
	}
	return redirects
}

func TestRebuild(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	// Empty repository rebuild.
	err = r.Rebuild()
	if err != nil {
		t.Fatalf("Rebuild empty: %v", err)
	}
	active, err := r.List(-1, 0)
	if err != nil {
		t.Fatalf("List empty: %v", err)
	}
	if len(active) != 0 {
		t.Fatalf("List empty: got %d, want 0", len(active))
	}
	deleted, err := r.ListDeleted(-1, 0)
	if err != nil {
		t.Fatalf("ListDeleted empty: %v", err)
	}
	if len(deleted) != 0 {
		t.Fatalf("ListDeleted empty: got %d, want 0", len(deleted))
	}
	// Create, edit, and rename chain: elphaba -> wicked_witch -> west_witch.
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
	revElph, err = r.Rename(revElph.PageID, revElph.RevHash, "west_witch", "elphaba")
	if err != nil {
		t.Fatalf("Rename west_witch: %v", err)
	}
	// New page reuses elphaba slug and clears its redirect.
	revElphNew, err := r.Create("elphaba", "No good deed", "glinda")
	if err != nil {
		t.Fatalf("Create new elphaba: %v", err)
	}
	// Deleted slug reused by a new active page.
	revGlinda1, err := r.Create("glinda", "Popular v1", "glinda")
	if err != nil {
		t.Fatalf("Create glinda 1: %v", err)
	}
	revGlinda1, err = r.Delete(revGlinda1.PageID, revGlinda1.RevHash, "glinda")
	if err != nil {
		t.Fatalf("Delete glinda 1: %v", err)
	}
	_, err = r.Create("glinda", "Popular v2", "glinda")
	if err != nil {
		t.Fatalf("Create glinda 2: %v", err)
	}
	// Rename, delete, then restore with default slug (keeps fiyero redirect).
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
	// Delete then restore with a new slug that clears an existing redirect.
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
		t.Fatalf("Restore nessarose as wicked_witch: %v", err)
	}
	wantPages := snapshotPages(t, r)
	wantRedirects := snapshotRedirects(t, r)
	// Wipe and pollute derived tables.
	_, err = r.db.Exec(`DELETE FROM pages`)
	if err != nil {
		t.Fatalf("delete pages: %v", err)
	}
	_, err = r.db.Exec(`DELETE FROM redirects`)
	if err != nil {
		t.Fatalf("delete redirects: %v", err)
	}
	_, err = r.db.Exec(
		`INSERT INTO pages (page_id, slug, head_rev, text_hash, deleted, updated_at) VALUES ('bogus-id', 'bogus', 'sha256:bogus', 'sha256:bogus', 0, '2026-01-01T00:00:00Z')`,
	)
	if err != nil {
		t.Fatalf("insert bogus page: %v", err)
	}
	_, err = r.db.Exec(
		`INSERT INTO redirects (old_slug, page_id) VALUES ('bogus_redirect', 'bogus-id')`,
	)
	if err != nil {
		t.Fatalf("insert bogus redirect: %v", err)
	}
	// Rebuild and compare derived tables.
	err = r.Rebuild()
	if err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	gotPages := snapshotPages(t, r)
	if !reflect.DeepEqual(gotPages, wantPages) {
		t.Fatalf("pages mismatch:\ngot:  %+v\nwant: %+v", gotPages, wantPages)
	}
	gotRedirects := snapshotRedirects(t, r)
	if !reflect.DeepEqual(gotRedirects, wantRedirects) {
		t.Fatalf("redirects mismatch:\ngot:  %+v\nwant: %+v", gotRedirects, wantRedirects)
	}
	// Rebuild a second time to check idempotency.
	err = r.Rebuild()
	if err != nil {
		t.Fatalf("second Rebuild: %v", err)
	}
	if !reflect.DeepEqual(snapshotPages(t, r), wantPages) {
		t.Fatal("pages changed after second Rebuild")
	}
	if !reflect.DeepEqual(snapshotRedirects(t, r), wantRedirects) {
		t.Fatal("redirects changed after second Rebuild")
	}
	// Verify public query and edit behavior after rebuild.
	pWest, err := r.Get("west_witch")
	if err != nil {
		t.Fatalf("Get west_witch: %v", err)
	}
	if pWest.PageID != revElph.PageID || pWest.Body != "Defying gravity v2" {
		t.Fatalf("Get west_witch: got %+v", pWest)
	}
	pElph, err := r.Get("elphaba")
	if err != nil {
		t.Fatalf("Get elphaba: %v", err)
	}
	if pElph.PageID != revElphNew.PageID || pElph.Slug != "elphaba" {
		t.Fatalf("Get elphaba: got %+v", pElph)
	}
	pFiyero, err := r.Get("fiyero")
	if err != nil {
		t.Fatalf("Get fiyero redirect: %v", err)
	}
	if pFiyero.PageID != revFiyero.PageID || pFiyero.Slug != "scarecrow" {
		t.Fatalf("Get fiyero redirect: got %+v", pFiyero)
	}
	pWicked, err := r.Get("wicked_witch")
	if err != nil {
		t.Fatalf("Get wicked_witch: %v", err)
	}
	if pWicked.PageID != revNessa.PageID || pWicked.Slug != "wicked_witch" {
		t.Fatalf("Get wicked_witch: got %+v", pWicked)
	}
	delGlinda, err := r.Deleted("glinda")
	if err != nil {
		t.Fatalf("Deleted glinda: %v", err)
	}
	if len(delGlinda) != 1 || delGlinda[0].PageID != revGlinda1.PageID {
		t.Fatalf("Deleted glinda: got %+v", delGlinda)
	}
	_, err = r.Edit(pWest.PageID, pWest.HeadRev, "Defying gravity v3", "elphaba")
	if err != nil {
		t.Fatalf("Edit west_witch after rebuild: %v", err)
	}
}

func TestRebuildRollbackOnCorruptRevision(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	rev, err := r.Create("oz", "Emerald City", "wizard")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	wantPages := snapshotPages(t, r)
	wantRedirects := snapshotRedirects(t, r)
	// Insert a revision with an unknown op so Rebuild fails and rolls back.
	_, err = r.db.Exec(
		`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"sha256:corrupt", rev.PageID, rev.RevHash, "bogus", "oz", rev.TextHash, "wizard", rev.Time.UTC().Format(time.RFC3339),
	)
	if err != nil {
		t.Fatalf("insert corrupt revision: %v", err)
	}
	err = r.Rebuild()
	if err == nil {
		t.Fatal("Rebuild: expected error on corrupt revision")
	}
	gotPages := snapshotPages(t, r)
	if !reflect.DeepEqual(gotPages, wantPages) {
		t.Fatalf("pages modified on rollback:\ngot:  %+v\nwant: %+v", gotPages, wantPages)
	}
	gotRedirects := snapshotRedirects(t, r)
	if !reflect.DeepEqual(gotRedirects, wantRedirects) {
		t.Fatalf("redirects modified on rollback:\ngot:  %+v\nwant: %+v", gotRedirects, wantRedirects)
	}
}
