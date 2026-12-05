package wikied

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var ErrInvalidSlug = errors.New("invalid slug")

// NormalizeSlug normalizes raw into a canonical flat page slug.
// It applies Unicode NFC normalization, lowercases the name, merges spaces and
// underscores into a single "_", and trims leading or trailing "_".
// It returns ErrInvalidSlug if the name is empty, contains "/" or control
// characters, is "." or "..", or starts with "@".
func NormalizeSlug(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", fmt.Errorf("%w: invalid utf-8", ErrInvalidSlug)
	}
	s := strings.ToLower(norm.NFC.String(raw))
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: contains control character", ErrInvalidSlug)
		}
		if r == '/' {
			return "", fmt.Errorf("%w: contains slash", ErrInvalidSlug)
		}
	}
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == '_'
	})
	s = strings.Join(fields, "_")
	if s == "" {
		return "", fmt.Errorf("%w: empty", ErrInvalidSlug)
	}
	if s == "." || s == ".." {
		return "", fmt.Errorf("%w: . and .. are not allowed", ErrInvalidSlug)
	}
	if strings.HasPrefix(s, "@") {
		return "", fmt.Errorf("%w: cannot start with @", ErrInvalidSlug)
	}
	return s, nil
}

// validateSlug checks that slug is already in canonical normalized form.
// It returns ErrInvalidSlug if slug is invalid or not normalized.
func validateSlug(slug string) error {
	normalized, err := NormalizeSlug(slug)
	if err != nil {
		return err
	}
	if normalized != slug {
		return fmt.Errorf("%w: not normalized", ErrInvalidSlug)
	}
	return nil
}
