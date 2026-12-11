package wikied

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
	"uuid"
)

var (
	ErrPageExists     = fmt.Errorf("page %w", ErrExists)
	ErrPageNotFound   = fmt.Errorf("page %w", ErrNotFound)
	ErrPageNotDeleted = errors.New("page is not deleted")
	ErrConflict       = errors.New("revision conflict")
	ErrNoChange       = errors.New("no change")
)

type Page struct {
	PageID    string
	Slug      string
	HeadRev   string
	TextHash  string
	Body      string
	Deleted   bool
	UpdatedAt time.Time
}

// PageInfo holds page metadata without the body text.
// It is used by listing queries that do not need to load page content.
type PageInfo struct {
	PageID    string
	Slug      string
	HeadRev   string
	TextHash  string
	Deleted   bool
	UpdatedAt time.Time
}

// Create creates a new page at slug with the given body and author.
// It returns ErrInvalidSlug, ErrInvalidAuthor, or ErrPageExists on invalid
// input or slug conflict.
func (r *Repo) Create(slug, body, author string) (Revision, error) {
	// Validate input.
	err := validateSlug(slug)
	if err != nil {
		return Revision{}, err
	}
	err = validateAuthor(author)
	if err != nil {
		return Revision{}, err
	}
	// Build initial revision.
	now := time.Now().UTC().Truncate(time.Second)
	ts := now.Format(time.RFC3339)
	rev := Revision{
		PageID:   uuid.NewV7().String(),
		Op:       "create",
		Slug:     slug,
		TextHash: digestBytes([]byte(body)).String(),
		Author:   author,
		Time:     now,
	}
	rev.RevHash = rev.Hash()
	// Begin transaction and check slug conflict.
	tx, err := r.db.Begin()
	if err != nil {
		return Revision{}, err
	}
	defer tx.Rollback()
	var exists int
	err = tx.QueryRow(`SELECT 1 FROM pages WHERE slug = ? AND deleted = 0`, slug).Scan(&exists)
	if err == nil {
		return Revision{}, wrapErr(ErrPageExists, slug)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Revision{}, err
	}
	// Store text, revision, and page.
	_, err = tx.Exec(
		`INSERT OR IGNORE INTO texts (hash, body, size) VALUES (?, ?, ?)`,
		rev.TextHash, body, len(body),
	)
	if err != nil {
		return Revision{}, err
	}
	_, err = tx.Exec(
		`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rev.RevHash, rev.PageID, rev.ParentHash, rev.Op, rev.Slug, rev.TextHash, rev.Author, ts,
	)
	if err != nil {
		return Revision{}, err
	}
	_, err = tx.Exec(
		`INSERT INTO pages (page_id, slug, head_rev, text_hash, deleted, updated_at) VALUES (?, ?, ?, ?, 0, ?)`,
		rev.PageID, rev.Slug, rev.RevHash, rev.TextHash, ts,
	)
	if err != nil {
		return Revision{}, err
	}
	_, err = tx.Exec(`DELETE FROM redirects WHERE old_slug = ?`, slug)
	if err != nil {
		return Revision{}, err
	}
	// Commit transaction.
	err = tx.Commit()
	if err != nil {
		return Revision{}, err
	}
	return rev, nil
}

// Get returns the current page at slug, following redirects.
// It returns ErrInvalidSlug or ErrPageNotFound if the slug is invalid or does
// not exist.
func (r *Repo) Get(slug string) (Page, error) {
	// Validate slug.
	err := validateSlug(slug)
	if err != nil {
		return Page{}, err
	}
	// Look up active page by slug.
	var p Page
	var ts string
	err = r.db.QueryRow(
		`SELECT p.page_id, p.slug, p.head_rev, p.text_hash, t.body, p.updated_at
		 FROM pages p
		 JOIN texts t ON t.hash = p.text_hash
		 WHERE p.slug = ? AND p.deleted = 0`,
		slug,
	).Scan(&p.PageID, &p.Slug, &p.HeadRev, &p.TextHash, &p.Body, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		// Fall back to redirects.
		err = r.db.QueryRow(
			`SELECT p.page_id, p.slug, p.head_rev, p.text_hash, t.body, p.updated_at
			 FROM redirects rd
			 JOIN pages p ON p.page_id = rd.page_id
			 JOIN texts t ON t.hash = p.text_hash
			 WHERE rd.old_slug = ? AND p.deleted = 0`,
			slug,
		).Scan(&p.PageID, &p.Slug, &p.HeadRev, &p.TextHash, &p.Body, &ts)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Page{}, wrapErr(ErrPageNotFound, slug)
	}
	if err != nil {
		return Page{}, err
	}
	p.UpdatedAt, err = time.Parse(time.RFC3339, ts)
	if err != nil {
		return Page{}, err
	}
	return p, nil
}

// Page returns the active or deleted page identified by pageID.
// For a deleted page, HeadRev holds the delete revision and TextHash and Body
// hold the last content before deletion.
// It returns ErrPageNotFound if no matching page exists.
func (r *Repo) Page(pageID string) (Page, error) {
	var p Page
	var deleted int
	var ts string
	err := r.db.QueryRow(
		`SELECT p.page_id, p.slug, p.head_rev, t.hash, t.body, p.deleted, p.updated_at
		 FROM pages p
		 JOIN texts t ON t.hash = CASE
		 	WHEN p.deleted = 0 THEN p.text_hash
		 	ELSE (
		 		SELECT r.text_hash
		 		FROM revisions r
		 		WHERE r.page_id = p.page_id AND r.text_hash != ''
		 		ORDER BY r.seq DESC
		 		LIMIT 1
		 	)
		 END
		 WHERE p.page_id = ?`,
		pageID,
	).Scan(&p.PageID, &p.Slug, &p.HeadRev, &p.TextHash, &p.Body, &deleted, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return Page{}, wrapErr(ErrPageNotFound, pageID)
	}
	if err != nil {
		return Page{}, err
	}
	p.Deleted = deleted != 0
	p.UpdatedAt, err = time.Parse(time.RFC3339, ts)
	if err != nil {
		return Page{}, err
	}
	return p, nil
}

// Edit appends a new revision with body to the page identified by pageID.
// It returns ErrInvalidAuthor, ErrPageNotFound, ErrConflict, or ErrNoChange on
// failure.
func (r *Repo) Edit(pageID, parent, body, author string) (Revision, error) {
	// Validate input.
	err := validateAuthor(author)
	if err != nil {
		return Revision{}, err
	}
	// Begin transaction.
	tx, err := r.db.Begin()
	if err != nil {
		return Revision{}, err
	}
	defer tx.Rollback()
	// Load and check current page.
	var slug, headRev, curTextHash string
	var deleted int
	err = tx.QueryRow(
		`SELECT slug, head_rev, text_hash, deleted FROM pages WHERE page_id = ?`,
		pageID,
	).Scan(&slug, &headRev, &curTextHash, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return Revision{}, wrapErr(ErrPageNotFound, pageID)
	}
	if err != nil {
		return Revision{}, err
	}
	if deleted != 0 {
		return Revision{}, wrapErr(ErrPageNotFound, pageID)
	}
	if headRev != parent {
		return Revision{}, wrapErr(ErrConflict, pageID)
	}
	textHash := digestBytes([]byte(body)).String()
	if textHash == curTextHash {
		return Revision{}, ErrNoChange
	}
	// Build and store revision.
	now := time.Now().UTC().Truncate(time.Second)
	ts := now.Format(time.RFC3339)
	rev := Revision{
		PageID:     pageID,
		ParentHash: parent,
		Op:         "edit",
		Slug:       slug,
		TextHash:   textHash,
		Author:     author,
		Time:       now,
	}
	rev.RevHash = rev.Hash()
	_, err = tx.Exec(
		`INSERT OR IGNORE INTO texts (hash, body, size) VALUES (?, ?, ?)`,
		rev.TextHash, body, len(body),
	)
	if err != nil {
		return Revision{}, err
	}
	_, err = tx.Exec(
		`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rev.RevHash, rev.PageID, rev.ParentHash, rev.Op, rev.Slug, rev.TextHash, rev.Author, ts,
	)
	if err != nil {
		return Revision{}, err
	}
	// Update page.
	_, err = tx.Exec(
		`UPDATE pages SET head_rev = ?, text_hash = ?, updated_at = ? WHERE page_id = ?`,
		rev.RevHash, rev.TextHash, ts, pageID,
	)
	if err != nil {
		return Revision{}, err
	}
	// Commit transaction.
	err = tx.Commit()
	if err != nil {
		return Revision{}, err
	}
	return rev, nil
}

// Rename moves the page identified by pageID to newSlug.
// It records a redirect from the previous slug and clears any redirect at
// newSlug.
func (r *Repo) Rename(pageID, parent, newSlug, author string) (Revision, error) {
	// Validate input.
	err := validateSlug(newSlug)
	if err != nil {
		return Revision{}, err
	}
	err = validateAuthor(author)
	if err != nil {
		return Revision{}, err
	}
	// Begin transaction.
	tx, err := r.db.Begin()
	if err != nil {
		return Revision{}, err
	}
	defer tx.Rollback()
	// Load and check current page.
	var oldSlug, headRev, textHash string
	var deleted int
	err = tx.QueryRow(
		`SELECT slug, head_rev, text_hash, deleted FROM pages WHERE page_id = ?`,
		pageID,
	).Scan(&oldSlug, &headRev, &textHash, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return Revision{}, wrapErr(ErrPageNotFound, pageID)
	}
	if err != nil {
		return Revision{}, err
	}
	if deleted != 0 {
		return Revision{}, wrapErr(ErrPageNotFound, pageID)
	}
	if headRev != parent {
		return Revision{}, wrapErr(ErrConflict, pageID)
	}
	if oldSlug == newSlug {
		return Revision{}, ErrNoChange
	}
	// Check target slug conflict.
	var exists int
	err = tx.QueryRow(`SELECT 1 FROM pages WHERE slug = ? AND deleted = 0`, newSlug).Scan(&exists)
	if err == nil {
		return Revision{}, wrapErr(ErrPageExists, newSlug)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Revision{}, err
	}
	// Build and store revision.
	now := time.Now().UTC().Truncate(time.Second)
	ts := now.Format(time.RFC3339)
	rev := Revision{
		PageID:     pageID,
		ParentHash: parent,
		Op:         "rename",
		Slug:       newSlug,
		TextHash:   textHash,
		Author:     author,
		Time:       now,
	}
	rev.RevHash = rev.Hash()
	_, err = tx.Exec(
		`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rev.RevHash, rev.PageID, rev.ParentHash, rev.Op, rev.Slug, rev.TextHash, rev.Author, ts,
	)
	if err != nil {
		return Revision{}, err
	}
	// Update page and redirects.
	_, err = tx.Exec(
		`UPDATE pages SET slug = ?, head_rev = ?, updated_at = ? WHERE page_id = ?`,
		newSlug, rev.RevHash, ts, pageID,
	)
	if err != nil {
		return Revision{}, err
	}
	_, err = tx.Exec(
		`INSERT OR REPLACE INTO redirects (old_slug, page_id) VALUES (?, ?)`,
		oldSlug, pageID,
	)
	if err != nil {
		return Revision{}, err
	}
	_, err = tx.Exec(`DELETE FROM redirects WHERE old_slug = ?`, newSlug)
	if err != nil {
		return Revision{}, err
	}
	// Commit transaction.
	err = tx.Commit()
	if err != nil {
		return Revision{}, err
	}
	return rev, nil
}

// Delete marks the page identified by pageID as deleted.
// It returns ErrInvalidAuthor, ErrPageNotFound, or ErrConflict on failure.
func (r *Repo) Delete(pageID, parent, author string) (Revision, error) {
	// Validate input.
	err := validateAuthor(author)
	if err != nil {
		return Revision{}, err
	}
	// Begin transaction.
	tx, err := r.db.Begin()
	if err != nil {
		return Revision{}, err
	}
	defer tx.Rollback()
	// Load and check current page.
	var slug, headRev string
	var deleted int
	err = tx.QueryRow(
		`SELECT slug, head_rev, deleted FROM pages WHERE page_id = ?`,
		pageID,
	).Scan(&slug, &headRev, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return Revision{}, wrapErr(ErrPageNotFound, pageID)
	}
	if err != nil {
		return Revision{}, err
	}
	if deleted != 0 {
		return Revision{}, wrapErr(ErrPageNotFound, pageID)
	}
	if headRev != parent {
		return Revision{}, wrapErr(ErrConflict, pageID)
	}
	// Build and store revision.
	now := time.Now().UTC().Truncate(time.Second)
	ts := now.Format(time.RFC3339)
	rev := Revision{
		PageID:     pageID,
		ParentHash: parent,
		Op:         "delete",
		Slug:       slug,
		Author:     author,
		Time:       now,
	}
	rev.RevHash = rev.Hash()
	_, err = tx.Exec(
		`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rev.RevHash, rev.PageID, rev.ParentHash, rev.Op, rev.Slug, rev.TextHash, rev.Author, ts,
	)
	if err != nil {
		return Revision{}, err
	}
	// Update page.
	_, err = tx.Exec(
		`UPDATE pages SET head_rev = ?, text_hash = '', deleted = 1, updated_at = ? WHERE page_id = ?`,
		rev.RevHash, ts, pageID,
	)
	if err != nil {
		return Revision{}, err
	}
	// Commit transaction.
	err = tx.Commit()
	if err != nil {
		return Revision{}, err
	}
	return rev, nil
}

// Restore restores a deleted page identified by pageID.
// If slug is empty, it uses the page's last slug; otherwise it uses the given
// slug.
// It returns ErrInvalidSlug, ErrInvalidAuthor, ErrPageNotFound,
// ErrPageNotDeleted, ErrConflict, or ErrPageExists on failure.
func (r *Repo) Restore(pageID, parent, slug, author string) (Revision, error) {
	// Validate input.
	if slug != "" {
		err := validateSlug(slug)
		if err != nil {
			return Revision{}, err
		}
	}
	err := validateAuthor(author)
	if err != nil {
		return Revision{}, err
	}
	// Begin transaction.
	tx, err := r.db.Begin()
	if err != nil {
		return Revision{}, err
	}
	defer tx.Rollback()
	// Load and check current page.
	var lastSlug, headRev string
	var deleted int
	err = tx.QueryRow(
		`SELECT slug, head_rev, deleted FROM pages WHERE page_id = ?`,
		pageID,
	).Scan(&lastSlug, &headRev, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return Revision{}, wrapErr(ErrPageNotFound, pageID)
	}
	if err != nil {
		return Revision{}, err
	}
	if deleted == 0 {
		return Revision{}, wrapErr(ErrPageNotDeleted, pageID)
	}
	if headRev != parent {
		return Revision{}, wrapErr(ErrConflict, pageID)
	}
	if slug == "" {
		slug = lastSlug
	}
	// Check target slug conflict.
	var exists int
	err = tx.QueryRow(`SELECT 1 FROM pages WHERE slug = ? AND deleted = 0`, slug).Scan(&exists)
	if err == nil {
		return Revision{}, wrapErr(ErrPageExists, slug)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Revision{}, err
	}
	// Load last text hash before deletion.
	var textHash string
	err = tx.QueryRow(
		`SELECT text_hash FROM revisions WHERE page_id = ? AND text_hash != '' ORDER BY seq DESC LIMIT 1`,
		pageID,
	).Scan(&textHash)
	if err != nil {
		return Revision{}, err
	}
	// Build and store revision.
	now := time.Now().UTC().Truncate(time.Second)
	ts := now.Format(time.RFC3339)
	rev := Revision{
		PageID:     pageID,
		ParentHash: parent,
		Op:         "restore",
		Slug:       slug,
		TextHash:   textHash,
		Author:     author,
		Time:       now,
	}
	rev.RevHash = rev.Hash()
	_, err = tx.Exec(
		`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rev.RevHash, rev.PageID, rev.ParentHash, rev.Op, rev.Slug, rev.TextHash, rev.Author, ts,
	)
	if err != nil {
		return Revision{}, err
	}
	// Update page and redirects.
	_, err = tx.Exec(
		`UPDATE pages SET slug = ?, head_rev = ?, text_hash = ?, deleted = 0, updated_at = ? WHERE page_id = ?`,
		slug, rev.RevHash, textHash, ts, pageID,
	)
	if err != nil {
		return Revision{}, err
	}
	_, err = tx.Exec(`DELETE FROM redirects WHERE old_slug = ?`, slug)
	if err != nil {
		return Revision{}, err
	}
	// Commit transaction.
	err = tx.Commit()
	if err != nil {
		return Revision{}, err
	}
	return rev, nil
}

// Deleted returns deleted pages at slug, ordered from most recently deleted to
// oldest.
// Each returned Page holds the delete revision in HeadRev and the last content
// before deletion in TextHash and Body.
// It returns ErrInvalidSlug if slug is invalid.
func (r *Repo) Deleted(slug string) ([]Page, error) {
	// Validate slug.
	err := validateSlug(slug)
	if err != nil {
		return nil, err
	}
	// Query deleted pages and their last text before deletion.
	rows, err := r.db.Query(
		`SELECT p.page_id, p.slug, p.head_rev, t.hash, t.body, p.updated_at
		 FROM pages p
		 JOIN revisions hr ON hr.rev_hash = p.head_rev
		 JOIN texts t ON t.hash = (
		 	SELECT r.text_hash
		 	FROM revisions r
		 	WHERE r.page_id = p.page_id AND r.text_hash != ''
		 	ORDER BY r.seq DESC
		 	LIMIT 1
		 )
		 WHERE p.slug = ? AND p.deleted = 1
		 ORDER BY hr.seq DESC`,
		slug,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pages []Page
	for rows.Next() {
		var p Page
		var ts string
		err = rows.Scan(&p.PageID, &p.Slug, &p.HeadRev, &p.TextHash, &p.Body, &ts)
		if err != nil {
			return nil, err
		}
		p.Deleted = true
		p.UpdatedAt, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			return nil, err
		}
		pages = append(pages, p)
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return pages, nil
}

// List returns active pages ordered by slug.
// Negative limit returns all rows, and negative offset is treated as zero.
func (r *Repo) List(limit, offset int) ([]PageInfo, error) {
	rows, err := r.db.Query(
		`SELECT page_id, slug, head_rev, text_hash, updated_at
		 FROM pages
		 WHERE deleted = 0
		 ORDER BY slug ASC
		 LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pages []PageInfo
	for rows.Next() {
		var p PageInfo
		var ts string
		err = rows.Scan(&p.PageID, &p.Slug, &p.HeadRev, &p.TextHash, &ts)
		if err != nil {
			return nil, err
		}
		p.UpdatedAt, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			return nil, err
		}
		pages = append(pages, p)
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return pages, nil
}

// ListDeleted returns deleted pages ordered from most recently deleted to
// oldest.
// Negative limit returns all rows, and negative offset is treated as zero.
func (r *Repo) ListDeleted(limit, offset int) ([]PageInfo, error) {
	rows, err := r.db.Query(
		`SELECT p.page_id, p.slug, p.head_rev, p.text_hash, p.updated_at
		 FROM pages p
		 JOIN revisions hr ON hr.rev_hash = p.head_rev
		 WHERE p.deleted = 1
		 ORDER BY hr.seq DESC
		 LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pages []PageInfo
	for rows.Next() {
		var p PageInfo
		var ts string
		err = rows.Scan(&p.PageID, &p.Slug, &p.HeadRev, &p.TextHash, &ts)
		if err != nil {
			return nil, err
		}
		p.Deleted = true
		p.UpdatedAt, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			return nil, err
		}
		pages = append(pages, p)
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return pages, nil
}
