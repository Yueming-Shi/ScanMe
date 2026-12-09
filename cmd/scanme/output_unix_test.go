//go:build unix

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodeExplicitSymlinks(t *testing.T) {
	dir := t.TempDir()
	dirLink := filepath.Join(t.TempDir(), "images")
	if err := os.Symlink(dir, dirLink); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"encode", "--out", dirLink, "--size", "256", "--text", "new"}, strings.NewReader(""), io.Discard, io.Discard); err != nil {
		t.Fatalf("encode through directory symlink: %v", err)
	}
	fileLink := filepath.Join(dir, "linked-image")
	if err := os.Symlink("part-001-of-001.png", fileLink); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing.png", filepath.Join(dir, "part-001-of-002.png")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dirLink, dirLink + "/", fileLink} {
		var stdout strings.Builder
		if err := run([]string{"decode", path}, strings.NewReader(""), &stdout, io.Discard); err != nil {
			t.Fatalf("decode %q: %v", path, err)
		}
		if got := stdout.String(); got != "new" {
			t.Errorf("decode %q = %q, want %q", path, got, "new")
		}
	}
}

func TestDecodeOutputSymlinkParent(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	target := filepath.Join(real, "target")
	exports := filepath.Join(real, "exports")
	for _, dir := range []string{target, exports} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	images := filepath.Join(root, "images")
	if err := run([]string{"encode", "--out", images, "--size", "256", "--text", "new"}, strings.NewReader(""), io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	// Pass .. through to the filesystem after it follows link.
	output := link + "/../exports/out.txt"
	if err := run([]string{"decode", "--out", output, images}, strings.NewReader(""), io.Discard, io.Discard); err != nil {
		t.Fatalf("decode through symlink parent: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(exports, "out.txt")); err != nil || string(got) != "new" {
		t.Fatalf("decoded output = %q, %v", got, err)
	}
}
