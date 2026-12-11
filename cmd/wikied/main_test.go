package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/imagvfx/wikied"
)

type cliTest struct {
	t   *testing.T
	dir string
}

func newCLITest(t *testing.T) *cliTest {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	return &cliTest{t: t, dir: dir}
}

func (c *cliTest) run(args ...string) (string, error) {
	c.t.Helper()
	return c.runWithInput("", args...)
}

func (c *cliTest) runWithInput(input string, args ...string) (string, error) {
	c.t.Helper()
	var out bytes.Buffer
	err := run(args, strings.NewReader(input), &out)
	return out.String(), err
}

func (c *cliTest) mustRun(args ...string) string {
	c.t.Helper()
	return c.mustRunWithInput("", args...)
}

func (c *cliTest) mustRunWithInput(input string, args ...string) string {
	c.t.Helper()
	out, err := c.runWithInput(input, args...)
	if err != nil {
		c.t.Fatalf("run(%v): %v", args, err)
	}
	return out
}

func TestRunDispatch(t *testing.T) {
	cases := []struct {
		args    []string
		wantOut string
		wantErr string
	}{
		{[]string{"help"}, helpText + "\n", ""},
		{[]string{"help", "help"}, helpText + "\n", ""},
		{[]string{"help", "create"}, createUsage + "\n", ""},
		{[]string{"help", "blob"}, blobHelp + "\n", ""},
		{[]string{"help", "blob", "put"}, blobPutUsage + "\n", ""},
		{[]string{"-h"}, helpText + "\n", ""},
		{[]string{"--help"}, helpText + "\n", ""},
		{nil, "", usage},                                                      // missing subcommand
		{[]string{"-unknown"}, "", "flag provided but not defined: -unknown"}, // undefined top-level flag
		{[]string{"bogus"}, "", `unknown command "bogus"`},                    // unknown subcommand
		{[]string{"help", "bogus"}, "", `unknown command "bogus"`},            // unknown subcommand via help
	}
	for _, tc := range cases {
		var out bytes.Buffer
		err := run(tc.args, strings.NewReader(""), &out)
		if out.String() != tc.wantOut {
			t.Errorf("run(%v) out = %q, want %q", tc.args, out.String(), tc.wantOut)
		}
		if tc.wantErr == "" {
			if err != nil {
				t.Errorf("run(%v): unexpected err %v", tc.args, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("run(%v): got nil error, want %q", tc.args, tc.wantErr)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("run(%v) err = %q, want %q", tc.args, err.Error(), tc.wantErr)
		}
	}
}

func TestFindRepoRoot(t *testing.T) {
	// Directory outside any repository.
	outside := t.TempDir()
	_, err := findRepoRoot(outside)
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	root := t.TempDir()
	r, err := wikied.Init(root)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	err = r.Close()
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	got, err := findRepoRoot(root)
	if err != nil {
		t.Fatalf("at root: %v", err)
	}
	if got != root {
		t.Errorf("at root: got %q, want %q", got, root)
	}
	nested := filepath.Join(root, "oz", "emerald")
	err = os.MkdirAll(nested, 0755)
	if err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	err = os.WriteFile(filepath.Join(nested, ".wikied"), []byte("file"), 0644)
	if err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, err = findRepoRoot(nested)
	if err != nil {
		t.Fatalf("nested: %v", err)
	}
	if got != root {
		t.Errorf("nested: got %q, want %q", got, root)
	}
	// Starting directory does not exist.
	_, err = findRepoRoot(filepath.Join(root, "missing"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing dir: got %v, want os.ErrNotExist", err)
	}
}

func TestResolveAuthor(t *testing.T) {
	t.Setenv("WIKIED_AUTHOR", "")
	t.Setenv("USER", "")
	t.Setenv("LOGNAME", "")
	got, err := resolveAuthor("")
	if err != nil {
		t.Fatalf("resolveAuthor current user: %v", err)
	}
	if got == "" {
		t.Fatal("resolveAuthor current user returned empty string")
	}
	envMap := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	osUser := func() (string, error) { return "oz", nil }
	noUser := func() (string, error) { return "", errors.New("no user") }
	cases := []struct {
		name   string
		flag   string
		env    map[string]string
		lookup func() (string, error)
		want   string
	}{
		{"flag precedence", "  glinda  ", map[string]string{"WIKIED_AUTHOR": "elphaba", "USER": "fiyero"}, osUser, "glinda"},
		{"wikied env", "", map[string]string{"WIKIED_AUTHOR": " elphaba ", "USER": "fiyero"}, osUser, "elphaba"},
		{"user env", "", map[string]string{"USER": "fiyero", "LOGNAME": "boq"}, osUser, "fiyero"},
		{"logname env", "", map[string]string{"LOGNAME": "boq"}, osUser, "boq"},
		{"os user fallback", "", nil, osUser, "oz"},
	}
	for _, tc := range cases {
		got, err = resolveAuthorWith(tc.flag, envMap(tc.env), tc.lookup)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	invalid := []struct {
		name   string
		flag   string
		env    map[string]string
		lookup func() (string, error)
	}{
		// Explicit blank flag fails instead of falling back to env.
		{"blank flag", "   ", map[string]string{"WIKIED_AUTHOR": "elphaba"}, osUser},
		{"control char", "elphaba\nglinda", nil, osUser},
		{"invalid utf8", "", map[string]string{"WIKIED_AUTHOR": "\xff"}, osUser},
		{"no author source", "", nil, noUser},
	}
	for _, tc := range invalid {
		_, err = resolveAuthorWith(tc.flag, envMap(tc.env), tc.lookup)
		if !errors.Is(err, wikied.ErrInvalidAuthor) {
			t.Errorf("%s: got %v, want ErrInvalidAuthor", tc.name, err)
		}
	}
}
