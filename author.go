package wikied

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidAuthor = fmt.Errorf("%w author", ErrInvalid)

// NormalizeAuthor trims outer whitespace from raw and checks that it is valid
// UTF-8, non-empty, and contains no control characters.
// It returns ErrInvalidAuthor if raw is invalid.
func NormalizeAuthor(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", fmt.Errorf("%w: invalid utf-8", ErrInvalidAuthor)
	}
	for _, r := range raw {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: contains control character", ErrInvalidAuthor)
		}
	}
	author := strings.TrimSpace(raw)
	if author == "" {
		return "", fmt.Errorf("%w: empty", ErrInvalidAuthor)
	}
	return author, nil
}

// validateAuthor checks that author is already in normalized form.
// It returns ErrInvalidAuthor if author is invalid or not normalized.
func validateAuthor(author string) error {
	normalized, err := NormalizeAuthor(author)
	if err != nil {
		return err
	}
	if normalized != author {
		return fmt.Errorf("%w: leading or trailing whitespace", ErrInvalidAuthor)
	}
	return nil
}
