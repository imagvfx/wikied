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
		{"Blender", "blender"},
		{"  Blender   Install ", "blender_install"},
		{"a _ _ b", "a_b"},
		{"_foo_bar_", "foo_bar"},
		{"v1.2", "v1.2"},
		{"블렌더 설치", "블렌더_설치"},
		{"\u1107\u1173\u11af\u1105\u1166\u11ab\u1103\u1165", "블렌더"},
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
		"",
		"   ",
		"___",
		".",
		"..",
		"_._",
		"guide/blender",
		"/blender",
		"blender/",
		"///",
		"@system",
		"_@static",
		"a\nb",
		"a\tb",
		string([]byte{0xff, 0xfe}),
	}
	for _, in := range invalid {
		got, err := NormalizeSlug(in)
		if !errors.Is(err, ErrInvalidSlug) {
			t.Errorf("NormalizeSlug(%q) = (%q, %v), want ErrInvalidSlug", in, got, err)
		}
	}
}
