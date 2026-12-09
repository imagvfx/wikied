package wikied

import (
	"fmt"
	"time"
)

// applyRevision updates pages and redirects for a single revision.
func applyRevision(pages map[string]PageInfo, redirects map[string]string, rev Revision) error {
	if rev.Op == "create" {
		_, exists := pages[rev.PageID]
		if exists {
			return fmt.Errorf("duplicate create for page %s", rev.PageID)
		}
		if rev.ParentHash != "" {
			return fmt.Errorf("create revision %s has parent %s", rev.RevHash, rev.ParentHash)
		}
		pages[rev.PageID] = PageInfo{
			PageID:    rev.PageID,
			Slug:      rev.Slug,
			HeadRev:   rev.RevHash,
			TextHash:  rev.TextHash,
			Deleted:   false,
			UpdatedAt: rev.Time,
		}
		delete(redirects, rev.Slug)
		return nil
	}
	p, ok := pages[rev.PageID]
	if !ok {
		return fmt.Errorf("missing page %s for %s", rev.PageID, rev.Op)
	}
	if p.HeadRev != rev.ParentHash {
		return fmt.Errorf("parent mismatch on %s: got %s, want %s", rev.RevHash, rev.ParentHash, p.HeadRev)
	}
	switch rev.Op {
	case "edit":
		p.HeadRev = rev.RevHash
		p.TextHash = rev.TextHash
		p.UpdatedAt = rev.Time
		pages[rev.PageID] = p
		return nil
	case "rename":
		oldSlug := p.Slug
		p.Slug = rev.Slug
		p.HeadRev = rev.RevHash
		p.UpdatedAt = rev.Time
		pages[rev.PageID] = p
		redirects[oldSlug] = rev.PageID
		delete(redirects, rev.Slug)
		return nil
	case "delete":
		p.HeadRev = rev.RevHash
		p.TextHash = ""
		p.Deleted = true
		p.UpdatedAt = rev.Time
		pages[rev.PageID] = p
		return nil
	case "restore":
		p.Slug = rev.Slug
		p.HeadRev = rev.RevHash
		p.TextHash = rev.TextHash
		p.Deleted = false
		p.UpdatedAt = rev.Time
		pages[rev.PageID] = p
		delete(redirects, rev.Slug)
		return nil
	default:
		return fmt.Errorf("unknown revision op %q", rev.Op)
	}
}

// Rebuild reconstructs the derived tables (pages and redirects) from revisions.
func (r *Repo) Rebuild() error {
	// Begin transaction.
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Replay all revisions in order.
	rows, err := tx.Query(
		`SELECT rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at
		 FROM revisions
		 ORDER BY seq ASC`,
	)
	if err != nil {
		return err
	}
	pages := make(map[string]PageInfo)
	redirects := make(map[string]string)
	for rows.Next() {
		var rev Revision
		var ts string
		err = rows.Scan(&rev.RevHash, &rev.PageID, &rev.ParentHash, &rev.Op, &rev.Slug, &rev.TextHash, &rev.Author, &ts)
		if err != nil {
			rows.Close()
			return err
		}
		rev.Time, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			rows.Close()
			return err
		}
		err = applyRevision(pages, redirects, rev)
		if err != nil {
			rows.Close()
			return err
		}
	}
	err = rows.Err()
	if err != nil {
		rows.Close()
		return err
	}
	err = rows.Close()
	if err != nil {
		return err
	}
	// Replace derived table rows.
	_, err = tx.Exec(`DELETE FROM pages`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`DELETE FROM redirects`)
	if err != nil {
		return err
	}
	for pageID, p := range pages {
		deleted := 0
		if p.Deleted {
			deleted = 1
		}
		_, err = tx.Exec(
			`INSERT INTO pages (page_id, slug, head_rev, text_hash, deleted, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			pageID, p.Slug, p.HeadRev, p.TextHash, deleted, p.UpdatedAt.UTC().Format(time.RFC3339),
		)
		if err != nil {
			return err
		}
	}
	for oldSlug, pageID := range redirects {
		_, err = tx.Exec(
			`INSERT INTO redirects (old_slug, page_id) VALUES (?, ?)`,
			oldSlug, pageID,
		)
		if err != nil {
			return err
		}
	}
	// Commit transaction.
	return tx.Commit()
}
