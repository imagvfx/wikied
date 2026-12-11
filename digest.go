package wikied

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"path/filepath"
	"strings"
)

const defaultDigestAlgo = "sha256"

var ErrInvalidHash = fmt.Errorf("%w hash", ErrInvalid)

type digest struct {
	algo string
	hex  string
}

func (d digest) String() string {
	return d.algo + ":" + d.hex
}

func (d digest) relPath() string {
	return filepath.Join(d.algo, d.hex[:2], d.hex)
}

// parseDigest validates s as a sha256 digest and returns the parsed digest.
func parseDigest(s string) (digest, error) {
	hexPart, ok := strings.CutPrefix(s, defaultDigestAlgo+":")
	if !ok {
		return digest{}, wrapErr(ErrInvalidHash, s)
	}
	if len(hexPart) != 64 {
		return digest{}, wrapErr(ErrInvalidHash, s)
	}
	for i := 0; i < len(hexPart); i++ {
		c := hexPart[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return digest{}, wrapErr(ErrInvalidHash, s)
		}
	}
	return digest{algo: defaultDigestAlgo, hex: hexPart}, nil
}

// digestBytes computes the digest of data using the default algorithm.
func digestBytes(data []byte) digest {
	sum := sha256.Sum256(data)
	return digest{algo: defaultDigestAlgo, hex: hex.EncodeToString(sum[:])}
}

type digester struct {
	algo string
	h    hash.Hash
}

func newDigester() *digester {
	return &digester{algo: defaultDigestAlgo, h: sha256.New()}
}

func (d *digester) Write(p []byte) (int, error) {
	return d.h.Write(p)
}

func (d *digester) digest() digest {
	return digest{algo: d.algo, hex: hex.EncodeToString(d.h.Sum(nil))}
}
