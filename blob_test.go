package wikied

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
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
		"",         // empty
		"   ",      // whitespace only
		" a.png",   // leading whitespace
		"a.png ",   // trailing whitespace
		".",        // dot not allowed
		"..",       // dot-dot not allowed
		"a/b.png",  // forward slash separator
		"a\\b.png", // backslash separator
		"a\nb.png", // newline control character
		"\xff",     // invalid UTF-8
	}
	for _, name := range invalidFilenames {
		_, err = r.PutBlob(strings.NewReader("shiz"), name, "", "fiyero")
		if !errors.Is(err, ErrInvalidFilename) {
			t.Errorf("PutBlob filename %q: got %v, want ErrInvalidFilename", name, err)
		}
	}
	// Empty author.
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

// TestBlob checks retrieving blob metadata by hash and missing blob errors.
func TestBlob(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	// Nonexistent hash.
	_, err = r.Blob("sha256:missing")
	if !errors.Is(err, ErrBlobNotFound) {
		t.Fatalf("Blob(missing): got %v, want ErrBlobNotFound", err)
	}
	if err.Error() != "blob not found: sha256:missing" {
		t.Errorf("Blob(missing) err = %q", err.Error())
	}
	// Empty hash.
	_, err = r.Blob("")
	if !errors.Is(err, ErrBlobNotFound) {
		t.Fatalf("Blob(empty): got %v, want ErrBlobNotFound", err)
	}
	if err.Error() != "blob not found" {
		t.Errorf("Blob(empty) err = %q", err.Error())
	}
	data := []byte("No one mourns the wicked.\n")
	want, err := r.PutBlob(bytes.NewReader(data), "no_one_mourns.txt", "text/plain", "glinda")
	if err != nil {
		t.Fatalf("PutBlob: %v", err)
	}
	got, err := r.Blob(want.Hash)
	if err != nil {
		t.Fatalf("Blob: %v", err)
	}
	if got.Hash != want.Hash ||
		got.MimeType != want.MimeType ||
		got.Size != want.Size ||
		got.Filename != want.Filename ||
		got.Author != want.Author ||
		!got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("Blob: got %+v, want %+v", got, want)
	}
}

// TestOpenBlob checks opening blobs, hash validation, missing errors, and reopening.
func TestOpenBlob(t *testing.T) {
	dir := t.TempDir()
	r, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	invalidHashes := []string{
		"",                                  // empty
		"missing",                           // missing algorithm prefix
		"md5:" + strings.Repeat("a", 32),    // unsupported algorithm
		"sha256:short",                      // wrong hex length
		"sha256:" + strings.Repeat("A", 64), // uppercase hex
		"sha256:../etc/passwd",              // path traversal / non-hex
	}
	for _, h := range invalidHashes {
		_, err = r.OpenBlob(h)
		if !errors.Is(err, ErrInvalidHash) {
			t.Errorf("OpenBlob(%q): got %v, want ErrInvalidHash", h, err)
		}
	}
	// Valid hash format not stored in repo.
	missingHash := "sha256:" + strings.Repeat("0", 64)
	_, err = r.OpenBlob(missingHash)
	if !errors.Is(err, ErrBlobNotFound) {
		t.Fatalf("OpenBlob(missing): got %v, want ErrBlobNotFound", err)
	}
	if err.Error() != "blob not found: "+missingHash {
		t.Errorf("OpenBlob(missing) err = %q", err.Error())
	}
	data := []byte("Something has changed within me.\n")
	b, err := r.PutBlob(bytes.NewReader(data), "elphaba_spell.txt", "", "elphaba")
	if err != nil {
		t.Fatalf("PutBlob: %v", err)
	}
	rc, err := r.OpenBlob(b.Hash)
	if err != nil {
		t.Fatalf("OpenBlob: %v", err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("OpenBlob data: got %q, want %q", got, data)
	}
	err = r.Close()
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	r2, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r2.Close()
	rc2, err := r2.OpenBlob(b.Hash)
	if err != nil {
		t.Fatalf("OpenBlob reopened: %v", err)
	}
	got2, err := io.ReadAll(rc2)
	rc2.Close()
	if err != nil {
		t.Fatalf("ReadAll reopened: %v", err)
	}
	if !bytes.Equal(got2, data) {
		t.Fatalf("OpenBlob reopened data: got %q, want %q", got2, data)
	}
}

// TestListBlobs checks blob listing order and pagination.
func TestListBlobs(t *testing.T) {
	r, err := Init(t.TempDir())
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer r.Close()
	got, err := r.ListBlobs(-1, -1)
	if err != nil {
		t.Fatalf("ListBlobs empty: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListBlobs empty: got %d blobs, want 0", len(got))
	}
	b1, err := r.PutBlob(strings.NewReader("popular"), "popular.txt", "text/plain", "glinda")
	if err != nil {
		t.Fatalf("PutBlob 1: %v", err)
	}
	b2, err := r.PutBlob(strings.NewReader("wizard and i"), "wizard_and_i.txt", "text/plain", "elphaba")
	if err != nil {
		t.Fatalf("PutBlob 2: %v", err)
	}
	b3, err := r.PutBlob(strings.NewReader("dancing through life"), "dancing.txt", "text/plain", "fiyero")
	if err != nil {
		t.Fatalf("PutBlob 3: %v", err)
	}
	got, err = r.ListBlobs(-1, -1)
	if err != nil {
		t.Fatalf("ListBlobs all: %v", err)
	}
	want := []Blob{b3, b2, b1}
	if len(got) != len(want) {
		t.Fatalf("ListBlobs all: got %d blobs, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Hash != want[i].Hash ||
			got[i].MimeType != want[i].MimeType ||
			got[i].Size != want[i].Size ||
			got[i].Filename != want[i].Filename ||
			got[i].Author != want[i].Author ||
			!got[i].CreatedAt.Equal(want[i].CreatedAt) {
			t.Fatalf("ListBlobs[%d]: got %+v, want %+v", i, got[i], want[i])
		}
	}
	got, err = r.ListBlobs(2, 1)
	if err != nil {
		t.Fatalf("ListBlobs(2, 1): %v", err)
	}
	if len(got) != 2 || got[0].Hash != b2.Hash || got[1].Hash != b1.Hash {
		t.Fatalf("ListBlobs(2, 1): unexpected blobs: %+v", got)
	}
	got, err = r.ListBlobs(0, 0)
	if err != nil {
		t.Fatalf("ListBlobs(0, 0): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListBlobs(0, 0): got %d blobs, want 0", len(got))
	}
	got, err = r.ListBlobs(10, 10)
	if err != nil {
		t.Fatalf("ListBlobs(10, 10): %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ListBlobs(10, 10): got %d blobs, want 0", len(got))
	}
}
