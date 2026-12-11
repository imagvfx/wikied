package wikied

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrRevisionNotFound = fmt.Errorf("revision %w", ErrNotFound)
	ErrTextNotFound     = fmt.Errorf("text %w", ErrNotFound)
)

type Revision struct {
	RevHash    string
	PageID     string
	ParentHash string
	Op         string
	Slug       string
	TextHash   string
	Author     string
	Time       time.Time
}

// format returns the fixed plain-text representation of r used for hashing.
func (r Revision) format() string {
	return fmt.Sprintf(
		"page %s\nparent %s\nop %s\nslug %s\ntext %s\nauthor %s\ntime %s\n",
		r.PageID,
		r.ParentHash,
		r.Op,
		r.Slug,
		r.TextHash,
		r.Author,
		r.Time.UTC().Format(time.RFC3339),
	)
}

// Hash computes the algorithm-prefixed SHA-256 hash of r.
func (r Revision) Hash() string {
	return digestBytes([]byte(r.format())).String()
}

// History returns revisions of a page ordered from newest to oldest.
// Negative limit returns all rows, and negative offset is treated as zero.
// It returns ErrPageNotFound if the page does not exist.
func (r *Repo) History(pageID string, limit, offset int) ([]Revision, error) {
	// Check that the page exists.
	var exists int
	err := r.db.QueryRow(`SELECT 1 FROM pages WHERE page_id = ?`, pageID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, wrapErr(ErrPageNotFound, pageID)
	}
	if err != nil {
		return nil, err
	}
	// Query page revisions.
	rows, err := r.db.Query(
		`SELECT rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at
		 FROM revisions
		 WHERE page_id = ?
		 ORDER BY seq DESC
		 LIMIT ? OFFSET ?`,
		pageID, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var revs []Revision
	for rows.Next() {
		var rev Revision
		var ts string
		err = rows.Scan(&rev.RevHash, &rev.PageID, &rev.ParentHash, &rev.Op, &rev.Slug, &rev.TextHash, &rev.Author, &ts)
		if err != nil {
			return nil, err
		}
		rev.Time, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			return nil, err
		}
		revs = append(revs, rev)
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return revs, nil
}

// Changes returns revisions across the repository ordered from newest to
// oldest.
// Negative limit returns all rows, and negative offset is treated as zero.
func (r *Repo) Changes(limit, offset int) ([]Revision, error) {
	rows, err := r.db.Query(
		`SELECT rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at
		 FROM revisions
		 ORDER BY seq DESC
		 LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var revs []Revision
	for rows.Next() {
		var rev Revision
		var ts string
		err = rows.Scan(&rev.RevHash, &rev.PageID, &rev.ParentHash, &rev.Op, &rev.Slug, &rev.TextHash, &rev.Author, &ts)
		if err != nil {
			return nil, err
		}
		rev.Time, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			return nil, err
		}
		revs = append(revs, rev)
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return revs, nil
}

// Revision returns the revision identified by revHash.
// It returns ErrRevisionNotFound if no matching revision exists.
func (r *Repo) Revision(revHash string) (Revision, error) {
	var rev Revision
	var ts string
	err := r.db.QueryRow(
		`SELECT rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at
		 FROM revisions
		 WHERE rev_hash = ?`,
		revHash,
	).Scan(&rev.RevHash, &rev.PageID, &rev.ParentHash, &rev.Op, &rev.Slug, &rev.TextHash, &rev.Author, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return Revision{}, wrapErr(ErrRevisionNotFound, revHash)
	}
	if err != nil {
		return Revision{}, err
	}
	rev.Time, err = time.Parse(time.RFC3339, ts)
	if err != nil {
		return Revision{}, err
	}
	return rev, nil
}

// Text returns the body stored under textHash.
// It returns ErrTextNotFound if no matching text exists.
func (r *Repo) Text(textHash string) (string, error) {
	var body string
	err := r.db.QueryRow(`SELECT body FROM texts WHERE hash = ?`, textHash).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", wrapErr(ErrTextNotFound, textHash)
	}
	if err != nil {
		return "", err
	}
	return body, nil
}
