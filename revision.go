package wikied

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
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
	Message    string
}

// hashBytes returns the algorithm-prefixed SHA-256 hash of data.
func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// format returns the fixed plain-text representation of r used for hashing.
func (r Revision) format() string {
	return fmt.Sprintf(
		"page %s\nparent %s\nop %s\nslug %s\ntext %s\nauthor %s\ntime %s\n\n%s",
		r.PageID,
		r.ParentHash,
		r.Op,
		r.Slug,
		r.TextHash,
		r.Author,
		r.Time.UTC().Format(time.RFC3339),
		r.Message,
	)
}

// Hash computes the algorithm-prefixed SHA-256 hash of r.
func (r Revision) Hash() string {
	return hashBytes([]byte(r.format()))
}
