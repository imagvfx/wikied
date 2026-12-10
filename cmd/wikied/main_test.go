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

func TestRunDispatch(t *testing.T) {
	cases := []struct {
		args    []string
		wantOut string
		wantErr string
	}{
		{[]string{"help"}, usage + "\n", ""},
		{[]string{"-h"}, usage + "\n", ""},
		{[]string{"--help"}, usage + "\n", ""},
		{nil, "", usage},
		{[]string{"-unknown"}, "", "flag provided but not defined: -unknown"},
		{[]string{"bogus"}, "", `unknown command "bogus"`},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		err := run(tc.args, &out)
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
	_, err = findRepoRoot(filepath.Join(root, "missing"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing dir: got %v, want os.ErrNotExist", err)
	}
}
