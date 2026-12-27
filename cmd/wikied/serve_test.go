package main

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/imagvfx/wikied"
)

// TestServe checks the cases where serve returns without serving.
func TestServe(t *testing.T) {
	c := newCLITest(t)
	// Outside a repository.
	_, err := c.run("serve", "-addr", "localhost:0")
	if !errors.Is(err, wikied.ErrRepoNotFound) {
		t.Fatalf("outside repo: got %v, want ErrRepoNotFound", err)
	}
	c.mustRun("init")
	// Address already in use.
	ln, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer ln.Close()
	out, err := c.run("serve", "-addr", ln.Addr().String())
	if err == nil {
		t.Error("used address: got nil error")
	}
	if out != "" {
		t.Errorf("used address out = %q, want empty", out)
	}
	for _, helpFlag := range []string{"-h", "--help"} {
		out = c.mustRun("serve", helpFlag)
		if out != serveUsage+"\n" {
			t.Errorf("serve %s out = %q, want %q", helpFlag, out, serveUsage+"\n")
		}
	}
	// Unexpected positional argument.
	_, err = c.run("serve", "extra")
	if err == nil || !strings.Contains(err.Error(), serveUsage) {
		t.Errorf("serve extra arg: got %v, want %q", err, serveUsage)
	}
	// Undefined flag.
	_, err = c.run("serve", "-unknown")
	if err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -unknown") {
		t.Errorf("serve -unknown: got %v", err)
	}
}
