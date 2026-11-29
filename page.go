package wikied

import (
	"database/sql"
	"errors"
	"time"
	"uuid"
)

var (
	ErrPageExists   = errors.New("wikied: page already exists")
	ErrPageNotFound = errors.New("wikied: page not found")
)

type Page struct {
	PageID    string
	Slug      string
	HeadRev   string
	TextHash  string
	Body      string
	UpdatedAt time.Time
}

// Create creates a new page at slug with the given body and metadata.
// It returns ErrInvalidSlug, ErrInvalidAuthor, or ErrPageExists on invalid
// input or slug conflict.
func (r *Repo) Create(slug, body, author, message string) (Revision, error) {
	slug, err := NormalizeSlug(slug)
	if err != nil {
		return Revision{}, err
	}
	err = validateAuthor(author)
	if err != nil {
		return Revision{}, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	ts := now.Format(time.RFC3339)
	rev := Revision{
		PageID:   uuid.NewV7().String(),
		Op:       "create",
		Slug:     slug,
		TextHash: hashBytes([]byte(body)),
		Author:   author,
		Time:     now,
		Message:  message,
	}
	rev.RevHash = rev.Hash()
	tx, err := r.db.Begin()
	if err != nil {
		return Revision{}, err
	}
	defer tx.Rollback()
	var exists int
	err = tx.QueryRow(`SELECT 1 FROM pages WHERE slug = ? AND deleted = 0`, slug).Scan(&exists)
	if err == nil {
		return Revision{}, ErrPageExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Revision{}, err
	}
	_, err = tx.Exec(
		`INSERT OR IGNORE INTO texts (hash, body, size) VALUES (?, ?, ?)`,
		rev.TextHash, body, len(body),
	)
	if err != nil {
		return Revision{}, err
	}
	_, err = tx.Exec(
		`INSERT INTO revisions (rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at, message) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rev.RevHash, rev.PageID, rev.ParentHash, rev.Op, rev.Slug, rev.TextHash, rev.Author, ts, rev.Message,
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
	err = tx.Commit()
	if err != nil {
		return Revision{}, err
	}
	return rev, nil
}

// Get returns the current page at slug.
// It returns ErrInvalidSlug or ErrPageNotFound if the slug is invalid or does
// not exist.
func (r *Repo) Get(slug string) (Page, error) {
	slug, err := NormalizeSlug(slug)
	if err != nil {
		return Page{}, err
	}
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
		return Page{}, ErrPageNotFound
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
