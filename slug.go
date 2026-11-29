package wikied

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var ErrInvalidSlug = errors.New("wikied: invalid slug")

// NormalizeSlug normalizes raw into a canonical page slug.
// It applies Unicode NFC normalization, lowercases the path, trims extra
// slashes, and merges spaces and underscores into a single "_".
// It returns ErrInvalidSlug if the path is empty, contains control
// characters (such as \n), "." or "..", or starts with "@".
func NormalizeSlug(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", fmt.Errorf("%w: invalid utf-8", ErrInvalidSlug)
	}
	s := strings.ToLower(norm.NFC.String(raw))
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: contains control character", ErrInvalidSlug)
		}
	}
	var clean []string
	for _, p := range strings.Split(s, "/") {
		fields := strings.FieldsFunc(p, func(r rune) bool {
			return unicode.IsSpace(r) || r == '_'
		})
		p = strings.Join(fields, "_")
		if p == "" {
			continue
		}
		if p == "." || p == ".." {
			return "", fmt.Errorf("%w: . and .. are not allowed", ErrInvalidSlug)
		}
		clean = append(clean, p)
	}
	if len(clean) == 0 {
		return "", fmt.Errorf("%w: empty path", ErrInvalidSlug)
	}
	if strings.HasPrefix(clean[0], "@") {
		return "", fmt.Errorf("%w: cannot start with @", ErrInvalidSlug)
	}
	return strings.Join(clean, "/"), nil
}
