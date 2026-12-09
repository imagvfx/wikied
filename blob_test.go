package wikied

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPutBlob checks blob storage, MIME detection, deduplication, and input validation.
func TestPutBlob(t *testing.T) {
	dir := t.TempDir()
	r, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	pngData := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	b, err := r.PutBlob(bytes.NewReader(pngData), "elphaba_broom.png", "", "elphaba")
	if err != nil {
		t.Fatalf("PutBlob png: %v", err)
	}
	sum := sha256.Sum256(pngData)
	hexHash := hex.EncodeToString(sum[:])
	wantHash := "sha256:" + hexHash
	if b.Hash != wantHash {
		t.Errorf("Hash: got %q, want %q", b.Hash, wantHash)
	}
	if b.MimeType != "image/png" {
		t.Errorf("MimeType: got %q, want image/png", b.MimeType)
	}
	if b.Size != int64(len(pngData)) {
		t.Errorf("Size: got %d, want %d", b.Size, len(pngData))
	}
	if b.Filename != "elphaba_broom.png" {
		t.Errorf("Filename: got %q, want elphaba_broom.png", b.Filename)
	}
	if b.Author != "elphaba" {
		t.Errorf("Author: got %q, want elphaba", b.Author)
	}
	if b.CreatedAt.IsZero() {
		t.Error("CreatedAt should not be zero")
	}
	blobFile := filepath.Join(dir, ".wikied", "blobs", "sha256", hexHash[:2], hexHash)
	stored, err := os.ReadFile(blobFile)
	if err != nil {
		t.Fatalf("ReadFile %s: %v", blobFile, err)
	}
	if !bytes.Equal(stored, pngData) {
		t.Errorf("stored bytes: got %v, want %v", stored, pngData)
	}
	// Plain text with auto-detected MIME type.
	txtData := []byte("Unlimited, my future is unlimited.\n")
	bTxt, err := r.PutBlob(bytes.NewReader(txtData), "defying_gravity.txt", "", "glinda")
	if err != nil {
		t.Fatalf("PutBlob text: %v", err)
	}
	if bTxt.MimeType != "text/plain; charset=utf-8" {
		t.Errorf("MimeType text: got %q, want text/plain; charset=utf-8", bTxt.MimeType)
	}
	// Explicit MIME type is preserved.
	explicitData := []byte("emerald city map data")
	bExplicit, err := r.PutBlob(bytes.NewReader(explicitData), "emerald_city.bin", "application/octet-stream", "wizard")
	if err != nil {
		t.Fatalf("PutBlob explicit: %v", err)
	}
	if bExplicit.MimeType != "application/octet-stream" {
		t.Errorf("MimeType explicit: got %q, want application/octet-stream", bExplicit.MimeType)
	}
	// Empty 0-byte content.
	bEmpty, err := r.PutBlob(bytes.NewReader(nil), "empty_spell.txt", "", "nessarose")
	if err != nil {
		t.Fatalf("PutBlob empty: %v", err)
	}
	if bEmpty.Size != 0 {
		t.Errorf("empty Size: got %d, want 0", bEmpty.Size)
	}
	// Duplicate content returns original metadata without overwriting DB row.
	dup, err := r.PutBlob(bytes.NewReader(pngData), "wicked_witch.png", "application/octet-stream", "glinda")
	if err != nil {
		t.Fatalf("PutBlob duplicate: %v", err)
	}
	if dup.Hash != b.Hash || dup.Filename != b.Filename || dup.MimeType != b.MimeType || dup.Author != b.Author || !dup.CreatedAt.Equal(b.CreatedAt) {
		t.Errorf("duplicate PutBlob: got %+v, want %+v", dup, b)
	}
	// Invalid filenames.
	invalidFilenames := []string{
		"",
		"   ",
		" a.png",
		"a.png ",
		".",
		"..",
		"a/b.png",
		"a\\b.png",
		"a\nb.png",
		"\xff",
	}
	for _, name := range invalidFilenames {
		_, err = r.PutBlob(strings.NewReader("shiz"), name, "", "fiyero")
		if !errors.Is(err, ErrInvalidFilename) {
			t.Errorf("PutBlob filename %q: got %v, want ErrInvalidFilename", name, err)
		}
	}
	// Invalid author.
	_, err = r.PutBlob(strings.NewReader("shiz"), "grimmerie.pdf", "", "")
	if !errors.Is(err, ErrInvalidAuthor) {
		t.Errorf("PutBlob invalid author: got %v, want ErrInvalidAuthor", err)
	}
	// Read error leaves tmp directory clean.
	_, err = r.PutBlob(errReader{}, "oz.txt", "", "boq")
	if err == nil {
		t.Fatal("PutBlob errReader: expected error")
	}
	tmpEntries, err := os.ReadDir(filepath.Join(dir, ".wikied", "tmp"))
	if err != nil {
		t.Fatalf("ReadDir tmp: %v", err)
	}
	if len(tmpEntries) != 0 {
		t.Errorf("tmp directory not empty: %v", tmpEntries)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}
