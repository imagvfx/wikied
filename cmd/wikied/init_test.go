package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/imagvfx/wikied"
)

func TestInit(t *testing.T) {
	c := newCLITest(t)
	out := c.mustRun("init")
	want := fmt.Sprintf("initialized %s\n", filepath.Join(c.dir, ".wikied"))
	if out != want {
		t.Errorf("init cwd out = %q, want %q", out, want)
	}
	r, err := wikied.Open(c.dir)
	if err != nil {
		t.Fatalf("Open cwd: %v", err)
	}
	err = r.Close()
	if err != nil {
		t.Fatalf("Close cwd: %v", err)
	}
	_, err = c.run("init")
	if !errors.Is(err, wikied.ErrRepoExists) {
		t.Errorf("second init: got %v, want ErrRepoExists", err)
	}
	target := "emerald"
	out = c.mustRun("init", target)
	want = fmt.Sprintf("initialized %s\n", filepath.Join(c.dir, target, ".wikied"))
	if out != want {
		t.Errorf("init target out = %q, want %q", out, want)
	}
	r, err = wikied.Open(filepath.Join(c.dir, target))
	if err != nil {
		t.Fatalf("Open target: %v", err)
	}
	err = r.Close()
	if err != nil {
		t.Fatalf("Close target: %v", err)
	}
	_, err = c.run("init", filepath.Join("oz", "emerald"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("init missing parent: got %v, want os.ErrNotExist", err)
	}
	filePath := filepath.Join(c.dir, "plain-file")
	err = os.WriteFile(filePath, []byte("x"), 0644)
	if err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, err = c.run("init", filePath)
	if err == nil {
		t.Error("init on file: got nil error")
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("init", helpFlag)
		if out != initUsage+"\n" {
			t.Errorf("init %s out = %q, want %q", helpFlag, out, initUsage+"\n")
		}
	}
	_, err = c.run("init", "a", "b")
	if err == nil {
		t.Fatal("init extra args: got nil error")
	}
	if !strings.Contains(err.Error(), initUsage) {
		t.Errorf("init extra args err = %q, want %q", err.Error(), initUsage)
	}
	_, err = c.run("init", "-unknown")
	if err == nil {
		t.Fatal("init unknown flag: got nil error")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("init unknown flag err = %q", err.Error())
	}
}
