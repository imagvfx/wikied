package wikied

import (
	"errors"
	"testing"
)

// TestNormalizeSlug checks valid and invalid flat slug inputs.
func TestNormalizeSlug(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"Popular", "popular"},
		{"  Defying   Gravity ", "defying_gravity"},
		{"for _ _ good", "for_good"},
		{"_no_good_deed_", "no_good_deed"},
		{"act1.2", "act1.2"},
		{"중력을 벗어나", "중력을_벗어나"},
		{"\u110b\u1171\u110f\u1175\u1103\u1173", "위키드"},
	}
	for _, tc := range valid {
		got, err := NormalizeSlug(tc.in)
		if err != nil {
			t.Errorf("NormalizeSlug(%q): unexpected err %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeSlug(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	invalid := []string{
		"",                         // empty
		"   ",                      // whitespace only
		"___",                      // underscores only
		".",                        // dot not allowed
		"..",                       // dot-dot not allowed
		"_._",                      // normalizes to "."
		"act1/popular",             // contains slash
		"/popular",                 // leading slash
		"popular/",                 // trailing slash
		"///",                      // slashes only
		"@system",                  // starts with "@"
		"_@static",                 // starts with "@" after trimming "_"
		"a\nb",                     // newline control character
		"a\tb",                     // tab control character
		string([]byte{0xff, 0xfe}), // invalid UTF-8
	}
	for _, in := range invalid {
		got, err := NormalizeSlug(in)
		if !errors.Is(err, ErrInvalidSlug) {
			t.Errorf("NormalizeSlug(%q) = (%q, %v), want ErrInvalidSlug", in, got, err)
		}
	}
}
