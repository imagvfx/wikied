package wikied

import (
	"errors"
	"testing"
)

func TestNormalizeAuthor(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"elphaba", "elphaba"},
		{"  Glinda Upland  ", "Glinda Upland"},
		{"위키드", "위키드"},
	}
	for _, tc := range valid {
		got, err := NormalizeAuthor(tc.in)
		if err != nil {
			t.Errorf("NormalizeAuthor(%q): unexpected err %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeAuthor(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	invalid := []string{
		"",                         // empty
		"   ",                      // whitespace only
		"elphaba\nglinda",          // internal newline
		"elphaba\n",                // trailing newline
		"\telphaba",                // leading tab control character
		string([]byte{0xff, 0xfe}), // invalid UTF-8
	}
	for _, in := range invalid {
		got, err := NormalizeAuthor(in)
		if !errors.Is(err, ErrInvalidAuthor) {
			t.Errorf("NormalizeAuthor(%q) = (%q, %v), want ErrInvalidAuthor", in, got, err)
		}
	}
}

func TestValidateAuthor(t *testing.T) {
	err := validateAuthor("elphaba")
	if err != nil {
		t.Errorf("validateAuthor valid: %v", err)
	}
	// Reject unnormalized leading and trailing whitespace.
	err = validateAuthor(" elphaba ")
	if !errors.Is(err, ErrInvalidAuthor) {
		t.Errorf("validateAuthor whitespace: got %v, want ErrInvalidAuthor", err)
	}
}
