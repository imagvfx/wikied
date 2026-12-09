package wikied

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

var ErrCorrupt = errors.New("corrupt repository")

// Verify checks repository integrity across SQLite, texts, revisions, derived tables, and blobs.
// It returns an error wrapping ErrCorrupt if any integrity issue is found.
func (r *Repo) Verify() error {
	// Helpers return (..., issues, err): issues are data integrity problems collected across the whole check,
	// while err is a DB or I/O failure that stops verification immediately.
	var issues []error
	// Check SQLite integrity.
	sqliteIssues, err := verifySQLite(r.db)
	if err != nil {
		return err
	}
	issues = append(issues, sqliteIssues...)
	// Open transaction for a consistent database snapshot.
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Verify texts table.
	textSet, textIssues, err := verifyTexts(tx)
	if err != nil {
		return err
	}
	issues = append(issues, textIssues...)
	// Verify revisions table and replay derived state.
	pages, redirects, replayOK, revIssues, err := verifyRevisions(tx, textSet)
	if err != nil {
		return err
	}
	issues = append(issues, revIssues...)
	// Verify derived tables when revision replay succeeded.
	if replayOK {
		pageIssues, err := verifyPages(tx, pages)
		if err != nil {
			return err
		}
		issues = append(issues, pageIssues...)
		redirectIssues, err := verifyRedirects(tx, redirects)
		if err != nil {
			return err
		}
		issues = append(issues, redirectIssues...)
	}
	// Verify blob metadata and on-disk files.
	blobIssues, err := r.verifyBlobs(tx)
	if err != nil {
		return err
	}
	issues = append(issues, blobIssues...)
	if len(issues) == 0 {
		return nil
	}
	return fmt.Errorf("%w:\n%w", ErrCorrupt, errors.Join(issues...))
}

// verifySQLite runs PRAGMA integrity_check and returns any reported issues.
func verifySQLite(db *sql.DB) ([]error, error) {
	rows, err := db.Query(`PRAGMA integrity_check`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var issues []error
	for rows.Next() {
		var msg string
		err = rows.Scan(&msg)
		if err != nil {
			return nil, err
		}
		if msg != "ok" {
			issues = append(issues, fmt.Errorf("sqlite: %s", msg))
		}
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return issues, nil
}

// verifyTexts checks that every row in texts matches its content hash and byte size.
// It also returns the set of stored text hashes for revision reference checks.
func verifyTexts(tx *sql.Tx) (map[string]struct{}, []error, error) {
	rows, err := tx.Query(`SELECT hash, body, size FROM texts ORDER BY hash ASC`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	textSet := make(map[string]struct{})
	var issues []error
	for rows.Next() {
		var hash, body string
		var size int
		err = rows.Scan(&hash, &body, &size)
		if err != nil {
			return nil, nil, err
		}
		textSet[hash] = struct{}{}
		gotHash := digestBytes([]byte(body)).String()
		if gotHash != hash {
			issues = append(issues, fmt.Errorf("text %s: hash mismatch (got %s)", hash, gotHash))
		}
		if len(body) != size {
			issues = append(issues, fmt.Errorf("text %s: size mismatch (db %d, actual %d)", hash, size, len(body)))
		}
	}
	err = rows.Err()
	if err != nil {
		return nil, nil, err
	}
	return textSet, issues, nil
}

// verifyRevisions validates every revision row and replays state transitions in seq order.
// It returns the expected derived state and whether replay succeeded cleanly.
func verifyRevisions(tx *sql.Tx, textSet map[string]struct{}) (map[string]PageInfo, map[string]string, bool, []error, error) {
	// Load revisions in replay order.
	rows, err := tx.Query(
		`SELECT rev_hash, page_id, parent_hash, op, slug, text_hash, author, created_at
		 FROM revisions
		 ORDER BY seq ASC`,
	)
	if err != nil {
		return nil, nil, false, nil, err
	}
	defer rows.Close()
	pages := make(map[string]PageInfo)
	redirects := make(map[string]string)
	lastText := make(map[string]string)
	activeSlugs := make(map[string]string)
	replayOK := true
	var issues []error
	// Validate each revision and replay state transitions.
	for rows.Next() {
		var rev Revision
		var ts string
		err = rows.Scan(&rev.RevHash, &rev.PageID, &rev.ParentHash, &rev.Op, &rev.Slug, &rev.TextHash, &rev.Author, &ts)
		if err != nil {
			return nil, nil, false, nil, err
		}
		canApply := true
		if rev.PageID == "" {
			issues = append(issues, fmt.Errorf("revision %s: empty page_id", rev.RevHash))
			canApply = false
			replayOK = false
		}
		rev.Time, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			issues = append(issues, fmt.Errorf("revision %s: invalid timestamp %q: %v", rev.RevHash, ts, err))
			replayOK = false
			continue
		}
		canonicalTS := rev.Time.UTC().Format(time.RFC3339)
		if ts != canonicalTS {
			issues = append(issues, fmt.Errorf("revision %s: non-canonical timestamp %q (want %q)", rev.RevHash, ts, canonicalTS))
		}
		gotHash := rev.Hash()
		if rev.RevHash != gotHash {
			issues = append(issues, fmt.Errorf("revision %s: hash mismatch (computed %s)", rev.RevHash, gotHash))
		}
		err = validateSlug(rev.Slug)
		if err != nil {
			issues = append(issues, fmt.Errorf("revision %s: %v", rev.RevHash, err))
		}
		err = validateAuthor(rev.Author)
		if err != nil {
			issues = append(issues, fmt.Errorf("revision %s: %v", rev.RevHash, err))
		}
		// Check text hash presence and reference for known operations.
		switch rev.Op {
		case "delete":
			if rev.TextHash != "" {
				issues = append(issues, fmt.Errorf("revision %s: delete has non-empty text_hash %s", rev.RevHash, rev.TextHash))
			}
		case "create", "edit", "rename", "restore":
			if rev.TextHash == "" {
				issues = append(issues, fmt.Errorf("revision %s: %s has empty text_hash", rev.RevHash, rev.Op))
			} else {
				_, ok := textSet[rev.TextHash]
				if !ok {
					issues = append(issues, fmt.Errorf("revision %s: missing text %s", rev.RevHash, rev.TextHash))
				}
			}
		}
		if !canApply {
			continue
		}
		// Check state transition invariants before replaying.
		prev, hasPrev := pages[rev.PageID]
		switch rev.Op {
		case "create":
			if !hasPrev {
				owner, busy := activeSlugs[rev.Slug]
				if busy {
					issues = append(issues, fmt.Errorf("revision %s: create slug %q already active on %s", rev.RevHash, rev.Slug, owner))
					canApply = false
					replayOK = false
				}
			}
		case "edit":
			if hasPrev {
				if prev.Deleted {
					issues = append(issues, fmt.Errorf("revision %s: edit on deleted page %s", rev.RevHash, rev.PageID))
					canApply = false
					replayOK = false
				} else {
					if rev.Slug != prev.Slug {
						issues = append(issues, fmt.Errorf("revision %s: edit changed slug from %q to %q", rev.RevHash, prev.Slug, rev.Slug))
					}
					if rev.TextHash == prev.TextHash {
						issues = append(issues, fmt.Errorf("revision %s: edit did not change text_hash", rev.RevHash))
					}
				}
			}
		case "rename":
			if hasPrev {
				if prev.Deleted {
					issues = append(issues, fmt.Errorf("revision %s: rename on deleted page %s", rev.RevHash, rev.PageID))
					canApply = false
					replayOK = false
				} else {
					if rev.Slug == prev.Slug {
						issues = append(issues, fmt.Errorf("revision %s: rename kept same slug %q", rev.RevHash, rev.Slug))
					}
					if rev.TextHash != prev.TextHash {
						issues = append(issues, fmt.Errorf("revision %s: rename changed text_hash", rev.RevHash))
					}
					owner, busy := activeSlugs[rev.Slug]
					if busy && owner != rev.PageID {
						issues = append(issues, fmt.Errorf("revision %s: rename slug %q already active on %s", rev.RevHash, rev.Slug, owner))
						canApply = false
						replayOK = false
					}
				}
			}
		case "delete":
			if hasPrev {
				if prev.Deleted {
					issues = append(issues, fmt.Errorf("revision %s: delete on already deleted page %s", rev.RevHash, rev.PageID))
					canApply = false
					replayOK = false
				} else if rev.Slug != prev.Slug {
					issues = append(issues, fmt.Errorf("revision %s: delete changed slug from %q to %q", rev.RevHash, prev.Slug, rev.Slug))
				}
			}
		case "restore":
			if hasPrev {
				if !prev.Deleted {
					issues = append(issues, fmt.Errorf("revision %s: restore on active page %s", rev.RevHash, rev.PageID))
					canApply = false
					replayOK = false
				} else {
					prevText, ok := lastText[rev.PageID]
					if ok && rev.TextHash != prevText {
						issues = append(issues, fmt.Errorf("revision %s: restore text_hash %s != last text %s", rev.RevHash, rev.TextHash, prevText))
					}
					owner, busy := activeSlugs[rev.Slug]
					if busy {
						issues = append(issues, fmt.Errorf("revision %s: restore slug %q already active on %s", rev.RevHash, rev.Slug, owner))
						canApply = false
						replayOK = false
					}
				}
			}
		}
		if !canApply {
			continue
		}
		// Apply revision and update active slug and text tracking.
		err = applyRevision(pages, redirects, rev)
		if err != nil {
			if strings.Contains(err.Error(), rev.RevHash) {
				issues = append(issues, err)
			} else {
				issues = append(issues, fmt.Errorf("revision %s: %v", rev.RevHash, err))
			}
			replayOK = false
			continue
		}
		if hasPrev && !prev.Deleted {
			delete(activeSlugs, prev.Slug)
		}
		cur := pages[rev.PageID]
		if !cur.Deleted {
			activeSlugs[cur.Slug] = rev.PageID
		}
		if rev.TextHash != "" {
			lastText[rev.PageID] = rev.TextHash
		}
	}
	err = rows.Err()
	if err != nil {
		return nil, nil, false, nil, err
	}
	return pages, redirects, replayOK, issues, nil
}

func pageInfoFieldsEqual(a, b PageInfo) bool {
	return a.PageID == b.PageID &&
		a.Slug == b.Slug &&
		a.HeadRev == b.HeadRev &&
		a.TextHash == b.TextHash &&
		a.Deleted == b.Deleted
}

// verifyPages compares the pages table against the expected state replayed from revisions.
func verifyPages(tx *sql.Tx, wantPages map[string]PageInfo) ([]error, error) {
	// Load stored page rows.
	rows, err := tx.Query(
		`SELECT page_id, slug, head_rev, text_hash, deleted, updated_at
		 FROM pages
		 ORDER BY page_id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	gotPages := make(map[string]PageInfo)
	badTS := make(map[string]bool)
	var issues []error
	for rows.Next() {
		var p PageInfo
		var deleted int
		var ts string
		err = rows.Scan(&p.PageID, &p.Slug, &p.HeadRev, &p.TextHash, &deleted, &ts)
		if err != nil {
			return nil, err
		}
		if deleted != 0 && deleted != 1 {
			issues = append(issues, fmt.Errorf("page %s: invalid deleted value %d", p.PageID, deleted))
		}
		p.Deleted = deleted != 0
		p.UpdatedAt, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			issues = append(issues, fmt.Errorf("page %s: invalid updated_at %q: %v", p.PageID, ts, err))
			badTS[p.PageID] = true
		} else {
			canonicalTS := p.UpdatedAt.UTC().Format(time.RFC3339)
			if ts != canonicalTS {
				issues = append(issues, fmt.Errorf("page %s: non-canonical updated_at %q (want %q)", p.PageID, ts, canonicalTS))
			}
		}
		gotPages[p.PageID] = p
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	// Collect sorted union of page IDs.
	idSet := make(map[string]struct{}, len(wantPages)+len(gotPages))
	for id := range wantPages {
		idSet[id] = struct{}{}
	}
	for id := range gotPages {
		idSet[id] = struct{}{}
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	// Compare stored rows against expected pages.
	for _, id := range ids {
		want, hasWant := wantPages[id]
		got, hasGot := gotPages[id]
		if !hasGot {
			issues = append(issues, fmt.Errorf("page %s: missing from pages table", id))
			continue
		}
		if !hasWant {
			issues = append(issues, fmt.Errorf("page %s: unexpected row in pages table", id))
			continue
		}
		fieldsMatch := pageInfoFieldsEqual(got, want)
		timeMatch := badTS[id] || got.UpdatedAt.Equal(want.UpdatedAt)
		if !fieldsMatch || !timeMatch {
			issues = append(issues, fmt.Errorf("page %s: mismatch (db %+v, want %+v)", id, got, want))
		}
	}
	return issues, nil
}

// verifyRedirects compares the redirects table against the expected redirects replayed from revisions.
func verifyRedirects(tx *sql.Tx, wantRedirects map[string]string) ([]error, error) {
	// Load stored redirects.
	rows, err := tx.Query(`SELECT old_slug, page_id FROM redirects ORDER BY old_slug ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	gotRedirects := make(map[string]string)
	for rows.Next() {
		var oldSlug, pageID string
		err = rows.Scan(&oldSlug, &pageID)
		if err != nil {
			return nil, err
		}
		gotRedirects[oldSlug] = pageID
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	// Collect sorted union of redirect slugs.
	slugSet := make(map[string]struct{}, len(wantRedirects)+len(gotRedirects))
	for s := range wantRedirects {
		slugSet[s] = struct{}{}
	}
	for s := range gotRedirects {
		slugSet[s] = struct{}{}
	}
	slugs := make([]string, 0, len(slugSet))
	for s := range slugSet {
		slugs = append(slugs, s)
	}
	slices.Sort(slugs)
	// Compare stored redirects against expected redirects.
	var issues []error
	for _, s := range slugs {
		want, hasWant := wantRedirects[s]
		got, hasGot := gotRedirects[s]
		if !hasGot {
			issues = append(issues, fmt.Errorf("redirect %q: missing from redirects table", s))
			continue
		}
		if !hasWant {
			issues = append(issues, fmt.Errorf("redirect %q: unexpected row in redirects table", s))
			continue
		}
		if got != want {
			issues = append(issues, fmt.Errorf("redirect %q: page_id mismatch (db %s, want %s)", s, got, want))
		}
	}
	return issues, nil
}

type blobRecord struct {
	hash      string
	mimeType  string
	size      int64
	filename  string
	author    string
	createdAt string
}

// verifyBlobs validates blob metadata rows, on-disk blob contents, and untracked files under blobs/.
func (r *Repo) verifyBlobs(tx *sql.Tx) ([]error, error) {
	// Load blob metadata rows before doing filesystem I/O.
	rows, err := tx.Query(
		`SELECT hash, mime_type, size, filename, author, created_at
		 FROM blobs
		 ORDER BY hash ASC`,
	)
	if err != nil {
		return nil, err
	}
	var records []blobRecord
	for rows.Next() {
		var rec blobRecord
		err = rows.Scan(&rec.hash, &rec.mimeType, &rec.size, &rec.filename, &rec.author, &rec.createdAt)
		if err != nil {
			rows.Close()
			return nil, err
		}
		records = append(records, rec)
	}
	err = rows.Err()
	if err != nil {
		rows.Close()
		return nil, err
	}
	err = rows.Close()
	if err != nil {
		return nil, err
	}
	// Validate each blob record and its file on disk.
	expectedFiles := make(map[string]struct{}, len(records))
	var issues []error
	for _, rec := range records {
		err = validateFilename(rec.filename)
		if err != nil {
			issues = append(issues, fmt.Errorf("blob %s: %v", rec.hash, err))
		}
		err = validateAuthor(rec.author)
		if err != nil {
			issues = append(issues, fmt.Errorf("blob %s: %v", rec.hash, err))
		}
		if strings.TrimSpace(rec.mimeType) == "" {
			issues = append(issues, fmt.Errorf("blob %s: empty mime_type", rec.hash))
		}
		createdAt, err := time.Parse(time.RFC3339, rec.createdAt)
		if err != nil {
			issues = append(issues, fmt.Errorf("blob %s: invalid created_at %q: %v", rec.hash, rec.createdAt, err))
		} else {
			canonicalTS := createdAt.UTC().Format(time.RFC3339)
			if rec.createdAt != canonicalTS {
				issues = append(issues, fmt.Errorf("blob %s: non-canonical created_at %q (want %q)", rec.hash, rec.createdAt, canonicalTS))
			}
		}
		d, err := parseDigest(rec.hash)
		if err != nil {
			issues = append(issues, fmt.Errorf("blob %s: %v", rec.hash, err))
			continue
		}
		expectedFiles[d.relPath()] = struct{}{}
		blobIssues, err := verifyBlobFile(r.blobPath(d), rec.hash, rec.size)
		if err != nil {
			return nil, err
		}
		issues = append(issues, blobIssues...)
	}
	// Check for untracked files in blobs directory.
	blobsDir := filepath.Join(r.root, "blobs")
	info, err := os.Lstat(blobsDir)
	if errors.Is(err, os.ErrNotExist) {
		issues = append(issues, fmt.Errorf("blobs directory missing"))
		return issues, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		issues = append(issues, fmt.Errorf("blobs path is not a directory"))
		return issues, nil
	}
	err = filepath.WalkDir(blobsDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(blobsDir, path)
		if relErr != nil {
			return relErr
		}
		_, ok := expectedFiles[rel]
		if !ok {
			issues = append(issues, fmt.Errorf("untracked blob file %s", rel))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return issues, nil
}

// verifyBlobFile checks that path is a regular file matching wantSize and wantHash.
func verifyBlobFile(path, wantHash string, wantSize int64) ([]error, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return []error{fmt.Errorf("blob %s: file missing", wantHash)}, nil
	}
	if errors.Is(err, syscall.ENOTDIR) {
		return []error{fmt.Errorf("blob %s: file missing", wantHash)}, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return []error{fmt.Errorf("blob %s: not a regular file", wantHash)}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dig := newDigester()
	n, err := io.Copy(dig, f)
	if err != nil {
		return nil, err
	}
	var issues []error
	if n != wantSize {
		issues = append(issues, fmt.Errorf("blob %s: size mismatch (db %d, file %d)", wantHash, wantSize, n))
	}
	gotHash := dig.digest().String()
	if gotHash != wantHash {
		issues = append(issues, fmt.Errorf("blob %s: hash mismatch (file %s)", wantHash, gotHash))
	}
	return issues, nil
}
