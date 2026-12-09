package wikied

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestDigestBytes(t *testing.T) {
	data := []byte("defying gravity")
	sum := sha256.Sum256(data)
	hexHash := hex.EncodeToString(sum[:])
	d := digestBytes(data)
	want := "sha256:" + hexHash
	if d.String() != want {
		t.Errorf("String: got %q, want %q", d.String(), want)
	}
	wantPath := filepath.Join("sha256", hexHash[:2], hexHash)
	if d.relPath() != wantPath {
		t.Errorf("relPath: got %q, want %q", d.relPath(), wantPath)
	}
}

func TestDigester(t *testing.T) {
	full := []byte("unlimited, my future is unlimited")
	d := newDigester()
	_, err := d.Write(full[:10])
	if err != nil {
		t.Fatalf("Write 1: %v", err)
	}
	_, err = d.Write(full[10:])
	if err != nil {
		t.Fatalf("Write 2: %v", err)
	}
	got := d.digest()
	want := digestBytes(full)
	if got != want {
		t.Errorf("digest: got %v, want %v", got, want)
	}
}

func TestParseDigest(t *testing.T) {
	want := digestBytes([]byte("emerald city"))
	got, err := parseDigest(want.String())
	if err != nil {
		t.Fatalf("parseDigest valid: %v", err)
	}
	if got != want {
		t.Errorf("parseDigest valid: got %v, want %v", got, want)
	}
	invalid := []string{
		"",
		"missing",
		"md5:" + strings.Repeat("a", 32),
		"sha256:short",
		"sha256:" + strings.Repeat("A", 64),
		"sha256:" + strings.Repeat("g", 64),
		"sha256:../etc/passwd",
	}
	for _, s := range invalid {
		_, err = parseDigest(s)
		if !errors.Is(err, ErrInvalidHash) {
			t.Errorf("parseDigest(%q): got %v, want ErrInvalidHash", s, err)
		}
	}
}
