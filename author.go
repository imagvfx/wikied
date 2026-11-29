package wikied

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidAuthor = errors.New("wikied: invalid author")

// validateAuthor checks that author is valid UTF-8, non-empty, has no
// leading or trailing whitespace, and contains no control characters.
func validateAuthor(author string) error {
	if !utf8.ValidString(author) {
		return fmt.Errorf("%w: invalid utf-8", ErrInvalidAuthor)
	}
	if strings.TrimSpace(author) == "" {
		return fmt.Errorf("%w: empty", ErrInvalidAuthor)
	}
	if strings.TrimSpace(author) != author {
		return fmt.Errorf("%w: leading or trailing whitespace", ErrInvalidAuthor)
	}
	for _, r := range author {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: contains control character", ErrInvalidAuthor)
		}
	}
	return nil
}
