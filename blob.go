package wikied

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrBlobNotFound    = fmt.Errorf("blob %w", ErrNotFound)
	ErrInvalidFilename = fmt.Errorf("%w filename", ErrInvalid)
	ErrInvalidHash     = fmt.Errorf("%w hash", ErrInvalid)
)

type Blob struct {
	Hash      string
	MimeType  string
	Size      int64
	Filename  string
	Author    string
	CreatedAt time.Time
}

// validateFilename checks that name is valid UTF-8, non-empty, has no leading
// or trailing whitespace, is not "." or "..", and contains no path separators
// or control characters.
func validateFilename(name string) error {
	if !utf8.ValidString(name) {
		return fmt.Errorf("%w: invalid utf-8", ErrInvalidFilename)
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: empty", ErrInvalidFilename)
	}
	if strings.TrimSpace(name) != name {
		return fmt.Errorf("%w: leading or trailing whitespace", ErrInvalidFilename)
	}
	if name == "." || name == ".." {
		return fmt.Errorf("%w: . and .. are not allowed", ErrInvalidFilename)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: contains control character", ErrInvalidFilename)
		}
		if r == '/' || r == '\\' {
			return fmt.Errorf("%w: contains path separator", ErrInvalidFilename)
		}
	}
	return nil
}

// PutBlob stores a binary blob from src with metadata and returns the stored Blob.
// If mimeType is empty, it detects the content type from the first 512 bytes.
// If a blob with the same hash already exists, it returns the existing Blob.
func (r *Repo) PutBlob(src io.Reader, filename, mimeType, author string) (Blob, error) {
	// Validate input.
	err := validateFilename(filename)
	if err != nil {
		return Blob{}, err
	}
	err = validateAuthor(author)
	if err != nil {
		return Blob{}, err
	}
	// Write to temp file while hashing and detecting MIME type.
	tmp, err := os.CreateTemp(filepath.Join(r.root, "tmp"), "blob-*")
	if err != nil {
		return Blob{}, err
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			os.Remove(tmpPath)
		}
	}()
	h := sha256.New()
	w := io.MultiWriter(tmp, h)
	var size int64
	if mimeType == "" {
		buf := make([]byte, 512)
		var n int
		n, err = io.ReadFull(src, buf)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			tmp.Close()
			return Blob{}, err
		}
		mimeType = http.DetectContentType(buf[:n])
		if n > 0 {
			var wn int
			wn, err = w.Write(buf[:n])
			size += int64(wn)
			if err != nil {
				tmp.Close()
				return Blob{}, err
			}
		}
	}
	copied, err := io.Copy(w, src)
	size += copied
	if err != nil {
		tmp.Close()
		return Blob{}, err
	}
	// Flush and close temp file.
	err = tmp.Sync()
	if err != nil {
		tmp.Close()
		return Blob{}, err
	}
	err = tmp.Close()
	if err != nil {
		return Blob{}, err
	}
	hexHash := hex.EncodeToString(h.Sum(nil))
	hash := "sha256:" + hexHash
	// Begin transaction and check for existing blob.
	tx, err := r.db.Begin()
	if err != nil {
		return Blob{}, err
	}
	defer tx.Rollback()
	var existing Blob
	var ts string
	err = tx.QueryRow(
		`SELECT hash, mime_type, size, filename, author, created_at FROM blobs WHERE hash = ?`,
		hash,
	).Scan(&existing.Hash, &existing.MimeType, &existing.Size, &existing.Filename, &existing.Author, &ts)
	if err == nil {
		existing.CreatedAt, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			return Blob{}, err
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Blob{}, err
	}
	// Move blob to final path.
	dst := filepath.Join(r.root, "blobs", "sha256", hexHash[:2], hexHash)
	err = os.MkdirAll(filepath.Dir(dst), 0755)
	if err != nil {
		return Blob{}, err
	}
	err = os.Rename(tmpPath, dst)
	if err != nil {
		return Blob{}, err
	}
	cleanupTmp = false
	committed := false
	defer func() {
		if !committed {
			os.Remove(dst)
		}
	}()
	// Record metadata and commit.
	now := time.Now().UTC().Truncate(time.Second)
	ts = now.Format(time.RFC3339)
	_, err = tx.Exec(
		`INSERT INTO blobs (hash, mime_type, size, filename, author, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		hash, mimeType, size, filename, author, ts,
	)
	if err != nil {
		return Blob{}, err
	}
	err = tx.Commit()
	if err != nil {
		return Blob{}, err
	}
	committed = true
	return Blob{
		Hash:      hash,
		MimeType:  mimeType,
		Size:      size,
		Filename:  filename,
		Author:    author,
		CreatedAt: now,
	}, nil
}

// Blob returns the metadata of the blob identified by hash.
// It returns ErrBlobNotFound if no matching blob exists.
func (r *Repo) Blob(hash string) (Blob, error) {
	var b Blob
	var ts string
	err := r.db.QueryRow(
		`SELECT hash, mime_type, size, filename, author, created_at FROM blobs WHERE hash = ?`,
		hash,
	).Scan(&b.Hash, &b.MimeType, &b.Size, &b.Filename, &b.Author, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return Blob{}, ErrBlobNotFound
	}
	if err != nil {
		return Blob{}, err
	}
	b.CreatedAt, err = time.Parse(time.RFC3339, ts)
	if err != nil {
		return Blob{}, err
	}
	return b, nil
}

// blobPath validates hash as a sha256 digest and returns its on-disk path.
func (r *Repo) blobPath(hash string) (string, error) {
	hexPart, ok := strings.CutPrefix(hash, "sha256:")
	if !ok || len(hexPart) != 64 {
		return "", ErrInvalidHash
	}
	for i := 0; i < len(hexPart); i++ {
		c := hexPart[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", ErrInvalidHash
		}
	}
	return filepath.Join(r.root, "blobs", "sha256", hexPart[:2], hexPart), nil
}

// OpenBlob opens the blob content identified by hash for streaming reads.
// It returns ErrInvalidHash or ErrBlobNotFound if hash is invalid or missing.
func (r *Repo) OpenBlob(hash string) (io.ReadCloser, error) {
	path, err := r.blobPath(hash)
	if err != nil {
		return nil, err
	}
	var exists int
	err = r.db.QueryRow(`SELECT 1 FROM blobs WHERE hash = ?`, hash).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBlobNotFound
	}
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

// ListBlobs returns blobs ordered from newest to oldest.
// Negative limit returns all rows, and negative offset is treated as zero.
func (r *Repo) ListBlobs(limit, offset int) ([]Blob, error) {
	rows, err := r.db.Query(
		`SELECT hash, mime_type, size, filename, author, created_at
		 FROM blobs
		 ORDER BY rowid DESC
		 LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var blobs []Blob
	for rows.Next() {
		var b Blob
		var ts string
		err = rows.Scan(&b.Hash, &b.MimeType, &b.Size, &b.Filename, &b.Author, &ts)
		if err != nil {
			return nil, err
		}
		b.CreatedAt, err = time.Parse(time.RFC3339, ts)
		if err != nil {
			return nil, err
		}
		blobs = append(blobs, b)
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	return blobs, nil
}
